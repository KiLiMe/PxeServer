package app

import (
	"os"
	"path/filepath"
	"strings"

	"pxeserv/internal/config"
	"pxeserv/internal/locales"
	"pxeserv/internal/netif"
)

var legacyRuntimeFiles = []string{"debug-port.txt", "firewall-ok.txt"}

// migrateLegacyRuntimeFiles 把旧文件的运行态并进 config.json，再删掉旧文件。
// firewall-ok.txt 里存的是上次放行成功的 exe 路径，丢了会让非管理员进程
// 把「已放行」误报成「未知」，所以先导入再删。
func migrateLegacyRuntimeFiles(cfgPath string) {
	dir := filepath.Dir(cfgPath)
	markPath := filepath.Join(dir, "firewall-ok.txt")
	if b, err := os.ReadFile(markPath); err == nil {
		if mark := strings.TrimSpace(string(b)); mark != "" {
			_ = config.SetRuntime(cfgPath, func(r *config.Runtime) {
				if r.FirewallExe == "" {
					r.FirewallExe = mark
				}
			})
		}
	}
	for _, name := range legacyRuntimeFiles {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// loadConfig 读磁盘配置；读不出来时返回默认配置与错误说明，但绝不写盘。
// 写盘会把用户手填的服务器 IP、网卡、地址池一次性覆盖掉：换个网卡后旧地址池
// 落在别的网段，整份配置被判非法，默认值直接被落了盘（历史 bug）。
// 配置坏到哪里由用户看完提示自己决定：改回去，或者手动保存一份新的。
func loadConfig(path string) (*config.Config, string) {
	cfg, err := config.Load(path)
	if err == nil {
		return cfg, ""
	}
	fallback := config.Default()
	_ = fallback.Normalize()
	return fallback, err.Error()
}

// refreshFromIface 让服务器 IP 跟着记住的那块网卡走，返回带旧地址的通知；空串表示不用动。
// 开机时 NetworkManager 常比本程序慢：配置里存的是上次的地址，网卡此刻可能还没地址、
// 也可能已经是新地址。有记忆就整套套用（用户在界面上确认过的值优先），没记过才跟实地址。
func refreshFromIface(cfg *config.Config) string {
	if cfg.Iface == "" || cfg.RecallIface(cfg.Iface) {
		return ""
	}
	for _, i := range netif.List() {
		if i.Name == cfg.Iface && i.IP != "" && i.IP != cfg.ServerIP {
			old := cfg.AdoptAddress(i.IP, i.Mask, i.Broadcast)
			return locales.NoteIfaceIPFollowed(cfg.Iface, old, i.IP)
		}
	}
	return ""
}

// ConfigLoadError 返回本次启动读配置失败的原因；空串表示配置读到了。
// 界面用它提醒用户：现在显示的是默认值，磁盘上的文件没动。
func (a *App) ConfigLoadError() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfgErr
}

func (a *App) GetConfig() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg == nil {
		return nil
	}
	return a.cfg.Clone()
}

// SaveConfig 校验并保存配置，返回空串表示成功。
func (a *App) SaveConfig(c config.Config) string {
	if err := c.Normalize(); err != nil {
		return err.Error()
	}
	// 自动纠偏（地址池/广播不在服务器子网）要留痕，否则用户看到的是
	// “保存成功但值被改了”，却不知道谁动的。
	for _, note := range c.Notes() {
		a.Warnf("配置：%s", note)
	}
	a.mu.Lock()
	wasRunning := a.services != nil
	old := a.cfg
	a.cfg = &c
	a.mu.Unlock()

	if wasRunning {
		// 先停旧服务再用新配置起；起不来就回滚到旧配置并恢复旧服务。
		// 此时还没落盘，磁盘上仍是旧配置，不会留下“配置已改、服务全停”的尴尬状态。
		a.StopServices()
		if err := a.StartServices(); err != "" {
			a.mu.Lock()
			a.cfg = old
			a.mu.Unlock()
			if restart := a.StartServices(); restart != "" {
				return locales.RollbackFailed(err, restart)
			}
			return locales.RollbackRestored(err)
		}
	}
	changed, err := c.Save(a.cfgPath)
	if err != nil {
		return err.Error()
	}
	if changed {
		a.Logf("配置：已保存到 %s", a.cfgPath)
	}
	return ""
}
