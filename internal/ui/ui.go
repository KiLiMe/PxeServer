// 拆分点：界面外壳（状态、选项卡顺序、异步调度入口、顶层视图装配）。
// 引用方向：本文件 → action.go（提交结果）与 widget.go（通用控件），单向；只调 app 的导出方法。
// 按需阅读：加一个页面就改这里的分发 + 新建一个页面文件。

package ui

import (
	"strconv"
	"sync"

	vapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"pxeserv/internal/app"
	"pxeserv/internal/config"
	"pxeserv/internal/locales"
	"pxeserv/internal/netif"
)

// 选项卡的一组取值（同时是页面分发的依据）；调整顺序时这里一起改。
var tabValues = []int{tabHome, tabLeases, tabMenu, tabArch, tabLogs, tabSettings, tabAbout}

const (
	tabHome = iota
	tabLeases
	tabMenu
	tabArch
	tabLogs
	tabSettings
	tabAbout
)

type UI struct {
	savedKey                  string
	tasks                     sync.WaitGroup
	app                       *app.App
	invalid                   *vapp.Invalidator
	delivery                  *vapp.Delivery
	cfg                       config.Config
	status                    app.Status
	ifaces                    []netif.Iface
	iface                     string
	tab                       int
	busy                      bool
	loaded                    bool
	firewall                  string
	firewallMoved             string // 程序移动前的旧路径；空串表示没移动过
	firewallQueried           bool
	firewallSupported         bool // 当前平台有没有「按程序放行」这件事（只有 Windows 有）
	privilegedOK              bool // 当前进程能不能绑定特权端口（只有 Linux 会为假）
	privilegedGranted         bool // 本次运行里刚授权过：文件已有能力，但进程 CapEff 要重启才变
	port, poolSize, leaseTime string
	menu, archKey, archValue  string
	lang                      string
	menuLoaded                bool
	menuPath, menuSaved       string
	filter                    int
	logs                      []app.LogLine
	logsText                  string
	logSeq                    uint64
	toaster                   ui.Toaster
	errText                   string // 操作失败的原因：留在页头直到用户关掉或下一条错误顶替
}

func New(a *app.App) *UI {
	u := &UI{app: a, logs: a.Logs(), invalid: new(vapp.Invalidator)}
	u.adoptConfig()
	return u
}

// Invalidator 是请求窗口重绘的入口，给窗口配置用。
func (u *UI) Invalidator() *vapp.Invalidator { return u.invalid }

// UseDelivery 挂上应用的投递通道：后台协程的结果经它回到窗口线程。
func (u *UI) UseDelivery(d *vapp.Delivery) { u.delivery = d }

// post 把 fn 交给窗口线程执行并请求重绘；没有窗口（测试）时直接执行。
func (u *UI) post(fn func()) {
	run := func() {
		fn()
		u.redraw()
	}
	if u.delivery != nil && u.delivery.Post(run) {
		return
	}
	run()
}

func (u *UI) redraw() {
	if u.invalid != nil {
		u.invalid.Invalidate()
	}
}

// adoptConfig 用 App 的配置副本刷新草稿，并把三个数字输入框对齐到配置值。
func (u *UI) adoptConfig() {
	cfg := u.app.GetConfig()
	if cfg == nil {
		cfg = config.Default()
	}
	u.cfg = *cfg
	u.port = strconv.Itoa(u.cfg.HTTPPort)
	u.poolSize = strconv.Itoa(u.cfg.PoolSize)
	u.leaseTime = strconv.FormatUint(uint64(u.cfg.LeaseTime), 10)
}

func (u *UI) Load() {
	u.adoptConfig()
	u.ifaces = u.app.ListInterfaces()
	u.alignIface()
	u.firewall = locales.FirewallPending()
	u.firewallSupported = u.app.FirewallSupported()
	u.privilegedOK = u.app.CanBindPrivilegedPorts()
	u.lang = langLabel(u.cfg.Language)
	u.savedKey = u.draftKey()
	u.loaded = true
}

func (u *UI) Refresh() {
	if u.busy {
		return
	}
	u.status = u.app.Status()
	if logs, seq, changed := u.app.LogsSince(u.logSeq); changed {
		u.logs = logs
		u.logSeq = seq
	}
}

// appTheme 是界面统一主题：浅灰底、白色卡片、Windows 蓝强调色。
func appTheme() ui.Theme {
	t := ui.LightTheme()
	t.Background = ui.RGB(0xf3, 0xf5, 0xf7)
	t.Card = ui.RGB(0xff, 0xff, 0xff)
	t.Hover = ui.RGB(0xf0, 0xf4, 0xf8)
	t.Border = ui.RGB(0xdf, 0xe3, 0xe8)
	t.Primary = ui.RGB(0x00, 0x67, 0xc0)
	t.Metrics.FontSizeM = 13
	t.Metrics.RadiusControl = 8
	t.Metrics.RadiusSurface = 8
	return t
}

// page 是窗口的页面函数：每次重绘从状态重新声明整个界面。
func (u *UI) page() {
	ui.Column().Fill().Pad(18).Gap(12).Disabled(!u.loaded || u.busy).Children(func() {
		ui.Row().Gap(10).Items(ui.Center).Children(func() {
			ui.Text(locales.AppTitle()).FontSize(20).Bold().Grow(1)
			ui.Text(statusText(u.status))
			if u.loaded && u.dirty() {
				ui.Text("● " + locales.UnsavedBadge()).FontSize(12).Color(ui.RGB(0xb5, 0x47, 0x08))
			}
			if ui.Button(locales.Start()).Disabled(u.busy || u.status.Running).Clicked() {
				u.saveAndStart(true)
			}
			if ui.Button(locales.Stop()).Disabled(u.busy || !u.status.Running).Clicked() {
				u.async(func() result {
					u.app.StopServices()
					return ok(locales.ServicesStopped(), nil)
				})
			}
			if ui.Button(locales.SaveConfig()).Disabled(u.busy).Clicked() {
				u.saveAndStart(false)
			}
		})
		if u.errText != "" {
			hintBox(u.errText, msgError, hintAction{locales.CloseToast(), func() { u.errText = "" }})
		}
		if ui.Tabs(&u.tab, tabValues, tabTitle).FillWidth().Changed() {
			u.tabChanged()
		}
		ui.Scroll().Grow(1).Children(func() {
			ui.Column().FillWidth().Gap(12).Pad(4).Children(func() {
				switch u.tab {
				case tabHome:
					u.home()
				case tabLeases:
					u.leases()
				case tabMenu:
					u.menuView()
				case tabArch:
					u.archView()
				case tabLogs:
					u.logView()
				case tabSettings:
					u.appSettings()
				case tabAbout:
					u.aboutView()
				}
			})
		})
	})
	ui.Toasts(&u.toaster)
}

// tabTitle 返回选项卡在界面语言里的标题。
func tabTitle(tab int) string {
	switch tab {
	case tabHome:
		return locales.TabHome()
	case tabLeases:
		return locales.TabLeases()
	case tabMenu:
		return locales.TabBootMenu()
	case tabArch:
		return locales.TabArch()
	case tabLogs:
		return locales.TabLogs()
	case tabSettings:
		return locales.TabSettings()
	case tabAbout:
		return locales.TabAbout()
	}
	return ""
}

// tabChanged 在用户切到「设置」页时静默刷新一次防火墙状态（只有 Windows 有可查的状态）。
func (u *UI) tabChanged() {
	if u.tab == tabSettings && !u.firewallQueried && !u.busy && u.firewallSupported {
		u.firewallTask(false, nil)
	}
}

// Page 是窗口的页面函数（PageConfig.View）。
func (u *UI) Page() { u.page() }

// Post 把后台协程的结果交给窗口线程执行并请求重绘。
func (u *UI) Post(fn func()) { u.post(fn) }

// Theme 返回界面统一主题（PageConfig.Theme 用）。
func Theme() ui.Theme { return appTheme() }

// Wait 等界面线程排队的异步任务收尾，避免退出时丢日志。
func (u *UI) Wait() { u.tasks.Wait() }
