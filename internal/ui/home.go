// 拆分点：主页布局（状态卡、启动/停止、特权提示条的装配）。
// 引用方向：本文件 → iface.go / privilege.go；页面逻辑只调 app 的导出方法。

package ui

import (
	"github.com/vivaui/viva/ui"

	"pxeserv/internal/locales"
)

// home 是「主页」：服务、网络与启动参数，日常调参都在这一页。
func (u *UI) home() {
	// 配置没读出来时先说在前面：界面里显示的是默认值，磁盘上的文件没动。
	// 不给按钮——改回去还是覆盖掉，得用户自己决定。
	if msg := u.app.ConfigLoadError(); msg != "" {
		hintBox(locales.ConfigLoadFailed(msg), msgError)
	}
	// 特权端口那条要放在最上面：普通用户在 Linux 上必然绑不上 67/69，
	// 与其让用户点完「启动」去日志里找 bind: permission denied，不如开机就说清楚。
	if !u.privilegedOK && !u.status.Running {
		switch {
		case u.privilegedGranted:
			// 授权只改了文件，能力要下一次 exec 才进 CapEff：这里直接给「立即重启」，
			// 免得用户看完「重启后生效」还得自己关窗口、再去菜单里重新打开。
			hintBox(locales.PrivilegedGrantedHint(), msgSuccess,
				hintAction{locales.PrivilegedRestart(), u.restartApp})
		default:
			// 提示条只留一句结论：三种解法的完整说明在「启动」被拦下的弹框里，
			// 命令给一个「复制命令」按钮，SSH / 没有 polkit 的用户拿去终端贴。
			hintBox(locales.PrivilegedPortHint(), msgWarn,
				hintAction{locales.PrivilegedGrant(), u.grantPrivileges},
				hintAction{locales.PrivilegedCopyCmd(), u.copySetcapHint})
		}
	}
	section(locales.SectionServices(), func() {
		ui.Checkbox(&u.cfg.ProxyDHCP, locales.ProxyDHCP())
		ui.Checkbox(&u.cfg.HTTPEnable, locales.EnableHTTP())
		formRow(sf(locales.BootRoot(), &u.cfg.TFTPRoot), sf(locales.HttpPort(), &u.port))
		ui.Row().Gap(8).Children(func() {
			if ui.Button(locales.ChooseFolder()).Clicked() {
				current := u.cfg.TFTPRoot
				u.async(func() result {
					path := u.app.PickFolder(current)
					if path == "" {
						return notice(locales.FolderUnchanged(), nil)
					}
					return done(func() { u.cfg.TFTPRoot = path })
				})
			}
			if ui.Button(locales.OpenBootFolder()).Clicked() {
				u.async(func() result { return notice(u.app.OpenBootFolder(), nil) })
			}
		})
	})
	section(locales.SectionNetwork(), func() {
		opts := []string{u.manualLabel()}
		for _, x := range u.ifaces {
			opts = append(opts, ifaceLabel(x))
		}
		if ui.Select(&u.iface, opts, nil).FillWidth().Changed() {
			// 切走之前先把当前这套参数记到旧网卡名下，插回那根线才拿得回来。
			u.cfg.RememberIface(u.cfg.Iface)
			if x := u.findIface(); x != nil {
				u.applyIface(*x)
			} else {
				// 选了「手动填写」：清掉网卡名，服务器 IP 若正好是某块网卡的，仍按 IP 认回来。
				u.cfg.Iface = ""
				u.alignIfaceByIP()
			}
		}
		ui.Row().Gap(8).Children(func() {
			if ui.Button(locales.Rescan()).Clicked() {
				u.async(func() result {
					ifaces := u.app.ListInterfaces()
					return done(func() {
						u.ifaces = ifaces
						// 按记下的网卡名重新对：插上/拔掉网线后 label 会变（多了「未连接」），
						// 拿旧字符串比会把用户选好的网卡弄丢。
						u.alignIface()
					})
				})
			}
			if ui.Button(locales.DetectIP()).Clicked() {
				u.detectInterface()
			}
			if x := u.findIface(); x != nil {
				iface := *x
				if ui.Button(locales.ApplyIface()).Clicked() {
					u.applyIface(iface)
				}
			}
		})
		if u.cfg.ProxyDHCP {
			hintBox(locales.ProxyPoolHint(), msgWarn)
		}
		formRow(sf(locales.ServerIP(), &u.cfg.ServerIP), sf(locales.SubnetMask(), &u.cfg.SubnetMask), sf(locales.NextServer(), &u.cfg.NextServer))
		ui.Column().FillWidth().Gap(10).Disabled(u.cfg.ProxyDHCP).Children(func() {
			formRow(sf(locales.PoolStart(), &u.cfg.PoolStart), sf(locales.PoolSize(), &u.poolSize), sf(locales.LeaseSeconds(), &u.leaseTime))
			formRow(sf(locales.Router(), &u.cfg.Router), sf(locales.Dns(), &u.cfg.DNS), sf(locales.Broadcast(), &u.cfg.Broadcast), sf(locales.DomainName(), &u.cfg.DomainName))
		})
	})
	section(locales.SectionBootOptions(), func() {
		formRow(sf(locales.BootFile(), &u.cfg.BootFile), sf(locales.MenuFile(), &u.cfg.MenuFile), sf(locales.RootPath(), &u.cfg.RootPath), sf(locales.ClassID(), &u.cfg.ClassID))
		ui.Checkbox(&u.cfg.FilterUserClass, locales.FilterUserClass())
		ui.Checkbox(&u.cfg.Opt43Subopt1, locales.Opt43Subopt1())
		ui.Checkbox(&u.cfg.NoOption43, locales.NoOption43())
		ui.Checkbox(&u.cfg.AutoStart, locales.AutoStart())
		addr := u.status.DebugAddr
		if addr == "" {
			addr = locales.NotRunning()
		}
		ui.Row().Gap(8).Items(ui.Center).Children(func() {
			ui.Text(locales.DebugAddr(addr)).Grow(1)
			if ui.Button(locales.CopyAddr()).Disabled(u.status.DebugAddr == "").Clicked() {
				u.app.CopyText(u.status.DebugAddr)
				u.setMsg(msgSuccess, locales.DebugAddrCopied())
			}
		})
		formRow(sf(locales.Option66(), &u.cfg.BootServerHost), sf(locales.Option67(), &u.cfg.BootFileOption), sf(locales.Option252(), &u.cfg.PrivateOption))
		formField(locales.ExtraOptions(), &u.cfg.ExtraOptions)
	})
}
