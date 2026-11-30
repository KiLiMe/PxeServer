// 拆分点：网卡下拉与 server_ip 的联动（探测、套用、地址推算）。
// 引用方向：home.go → 本文件 → internal/netif + internal/config 的导出方法。

package ui

import (
	"net"

	"pxeserv/internal/locales"
	"pxeserv/internal/netaddr"
	"pxeserv/internal/netif"
)

// ifaceLabel 是网卡在下拉里的显示名：没有链路的网卡照样列出、照样可选，
// 但在后面标注「未连接」，免得把没插网线的适配器当成能用的那个。
// 没配 IPv4 时不能拼成「名字 ·」（尾巴挂个空分隔符），改标注「无 IPv4」。
func ifaceLabel(i netif.Iface) string {
	label := i.Name
	if i.IP != "" {
		label += " · " + i.IP
	}
	switch {
	case !i.Up:
		label += "（" + locales.IfaceDown() + "）"
	case i.IP == "":
		label += "（" + locales.IfaceNoAddr() + "）"
	}
	return label
}

func (u *UI) findIface() *netif.Iface {
	for j := range u.ifaces {
		if ifaceLabel(u.ifaces[j]) == u.iface {
			return &u.ifaces[j]
		}
	}
	return nil
}

// alignIface 让下拉选中项、配置里的网卡名、服务器 IP 三者对齐，
// 装配、重扫、套用新配置之后都调它。
// 先按名字恢复选中：网线没插、静态地址还没生效时那块网卡的地址是空的，
// 只按 IP 反查会「掉」回手动填写——用户眼里就是「我选的网卡又没了」。
func (u *UI) alignIface() {
	u.iface = u.manualLabel()
	for _, i := range u.ifaces {
		if u.cfg.Iface != "" && i.Name == u.cfg.Iface {
			u.iface = ifaceLabel(i)
			return
		}
	}
	u.alignIfaceByIP()
}

// alignIfaceByIP 用服务器 IP 反查网卡：手动填写时也要认出来，
// 免得地址明明就是某块网卡的，下拉却假装是手填的。
func (u *UI) alignIfaceByIP() {
	if u.iface != "" && u.iface != u.manualLabel() {
		return
	}
	u.iface = u.manualLabel()
	for _, i := range u.ifaces {
		if i.IP != "" && i.IP == u.cfg.ServerIP {
			u.iface = ifaceLabel(i)
			return
		}
	}
}

func (u *UI) detectInterface() {
	u.async(func() result {
		ip := u.app.DetectIP()
		ifaces := u.app.ListInterfaces()
		return done(func() {
			selected := u.iface
			u.ifaces = ifaces
			for _, i := range u.ifaces {
				if i.IP == ip {
					u.applyIface(i)
					return
				}
			}
			u.iface = selected
			u.setMsg(msgError, locales.IfaceNotFound())
		})
	})
}

func (u *UI) applyIface(i netif.Iface) {
	u.cfg.Iface = i.Name
	u.iface = ifaceLabel(i)
	// 上次在这块网卡上填过就原样套用：不用重新敲一遍 IP 和地址池。
	// 网卡当前没地址也照套——记的是“这块口该用什么地址”，静态地址归系统管。
	if u.cfg.RecallIface(i.Name) {
		if i.IP == "" {
			u.setMsg(msgWarn, locales.IfaceProfileNoLink(i.Name))
		} else {
			u.setMsg(msgSuccess, locales.IfaceProfileApplied(i.Name))
		}
		return
	}
	ip := net.ParseIP(i.IP).To4()
	maskIP := net.ParseIP(i.Mask).To4()
	if ip == nil || maskIP == nil {
		// 网卡当前没地址（网线没插、静态 IP 还没生效）。照样记下选择：
		// 服务端常在客户端上电前就把 192.168.5.1 填好，等链路起来直接用。
		// 这里只提醒“地址得手填”，不能把下拉弹回去。
		u.setMsg(msgWarn, locales.IfaceNoIPv4(i.Name))
		return
	}
	u.cfg.AdoptAddress(i.IP, i.Mask, i.Broadcast)
	network := net.IPNet{IP: ip.Mask(net.IPMask(maskIP)), Mask: net.IPMask(maskIP)}
	if pool := net.ParseIP(u.cfg.PoolStart); pool == nil || !network.Contains(pool) {
		// 地址池默认从网关地址往后的第一个地址开始；撞上服务器自己就再挪一位。
		candidate := netaddr.Add(network.IP, 2)
		if candidate.Equal(ip) {
			candidate = netaddr.Add(network.IP, 3)
		}
		if network.Contains(candidate) && candidate.String() != i.Broadcast {
			u.cfg.PoolStart = candidate.String()
		}
	}
	u.setMsg(msgSuccess, locales.IfaceApplied(i.Name))
}

// manualLabel 是「手动填写」在界面语言里的写法：网卡下拉没有选中真实网卡时的取值。
func (u *UI) manualLabel() string { return locales.ManualEntry() }
