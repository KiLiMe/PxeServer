// 拆分点：配置校验与回落（Normalize：缺项补齐、越界纠正、运行态覆盖）。
// 引用方向：Load / Default 调用它；本文件只读 Config，不读写盘。

package config

import (
	"errors"
	"net"

	"pxeserv/internal/locales"
	"pxeserv/internal/netaddr"
)

// Normalize 填充自动探测项并校验所有地址。
func (c *Config) Normalize() error {
	detected := DetectIP()
	if c.ServerIP == "" {
		c.ServerIP = detected
	}
	if c.NextServer == "" {
		c.NextServer = c.ServerIP
	}
	if c.BootFileByArch == nil {
		c.BootFileByArch = Default().BootFileByArch
	}
	if c.PoolSize <= 0 {
		c.PoolSize = 1
	}
	if c.PoolSize > 254 {
		return errors.New(locales.ErrPoolSize(c.PoolSize))
	}
	if c.LeaseTime == 0 {
		c.LeaseTime = 3600
	}
	if c.LeaseTime < 60 || c.LeaseTime > 604800 {
		return errors.New(locales.ErrLeaseRange(int(c.LeaseTime)))
	}
	if c.HTTPPort == 0 {
		c.HTTPPort = 80
	}
	if c.HTTPPort < 1 || c.HTTPPort > 65535 {
		return errors.New(locales.ErrHTTPPortRange(c.HTTPPort))
	}
	switch c.HTTPPort {
	case 67, 68, 69, 4011:
		return errors.New(locales.ErrHTTPPortReserved(c.HTTPPort))
	}
	// 单个 DHCP 选项值上限 255 字节，BOOTP 的 file 字段上限 128 字节，超了会被静默截断，
	// 与其让用户在客户端那边猜，不如直接报错。
	for _, f := range []struct{ name, val string }{
		{"option17", c.RootPath},
		{"option252", c.PrivateOption},
	} {
		if len(f.val) > 255 {
			return errors.New(locales.ErrOptionTooLong(f.name, len(f.val)))
		}
	}
	for _, f := range []struct{ name, val string }{
		{"boot_file", c.BootFile},
		{"menu_file", c.MenuFile},
		{"boot_file_option67", c.BootFileOption},
	} {
		if len(f.val) > 127 {
			return errors.New(locales.ErrBootFieldTooLong(f.name, len(f.val)))
		}
	}
	// 按界面从上到底的顺序固定校验次序，报错指向的字段才可预期。
	for _, f := range []struct{ name, val string }{
		{"server_ip", c.ServerIP},
		{"next_server", c.NextServer},
		{"pool_start", c.PoolStart},
		{"subnet_mask", c.SubnetMask},
		{"router", c.Router},
		{"dns", c.DNS},
		{"broadcast", c.Broadcast},
	} {
		if f.val == "" {
			continue
		}
		if net.ParseIP(f.val).To4() == nil {
			return errors.New(locales.ErrNotIPv4(f.name, f.val))
		}
	}
	if _, err := c.ParseExtraOptions(); err != nil {
		return err
	}
	if c.BootServerHost != "" && net.ParseIP(c.BootServerHost).To4() == nil {
		return errors.New(locales.ErrNotIPv4("boot_server_host", c.BootServerHost))
	}
	if c.ServerIP == "" {
		return errors.New(locales.ErrNoServerIP())
	}
	// 地址池必须落在服务器所在子网内，且不能把网络号、广播地址、服务器自己/网关分给客户端。
	if c.PoolStart != "" && c.SubnetMask != "" {
		maskIP := net.ParseIP(c.SubnetMask).To4()
		srv := net.ParseIP(c.ServerIP).To4()
		start := net.ParseIP(c.PoolStart).To4()
		if srv != nil && start != nil && maskIP != nil {
			maskU := netaddr.ToU32(maskIP)
			netU := netaddr.ToU32(srv) & maskU
			bcastU := netU | ^maskU
			// 广播地址也是跟着服务器网段走的：换网卡后旧值留在别的网段，
			// Option 28 就会给客户端一个用不上的地址。
			if b := net.ParseIP(c.Broadcast).To4(); b != nil && (netaddr.ToU32(b)&maskU) != netU {
				fixed := netaddr.FromU32(bcastU).String()
				c.note("%s", locales.NoteBroadcastMoved(c.Broadcast, c.ServerIP, c.SubnetMask, fixed))
				c.Broadcast = fixed
			}
			// next_server 同理，但后果更直接：客户端会拿着本网段的 IP 去这个地址取
			// 启动文件，而 PXE 阶段它还没有路由，跨网段就是死路（表现为取不到文件）。
			if ns := net.ParseIP(c.NextServer).To4(); ns != nil && (netaddr.ToU32(ns)&maskU) != netU {
				c.note("%s", locales.NoteNextServerMoved(c.NextServer, c.ServerIP, c.SubnetMask, c.ServerIP))
				c.NextServer = c.ServerIP
			}
			startU := netaddr.ToU32(start)
			if (startU & maskU) != netU {
				// 换了网卡、或静态 IP 还没生效时，旧地址池会落在别的网段。
				// 这里不能报错：一整份配置报错会让上层回落默认值，把用户手填的
				// 服务器 IP / 网卡一起丢掉（历史 bug）。地址池本来就是“跟着服务器走”
				// 的派生值，按 applyIface 的同一规则拉回本子网，并记下改了什么。
				next := netaddr.Add(netaddr.FromU32(netU), 2)
				if next.Equal(srv) {
					next = netaddr.Add(next, 1)
				}
				if r := net.ParseIP(c.Router).To4(); r != nil && next.Equal(r) {
					next = netaddr.Add(next, 1)
				}
				c.note("%s", locales.NotePoolMoved(c.PoolStart, c.ServerIP, c.SubnetMask, next.String()))
				c.PoolStart = next.String()
				start = next
				startU = netaddr.ToU32(start)
			}
			if startU <= netU {
				return errors.New(locales.ErrPoolStartZero(c.PoolStart))
			}
			endU := uint64(startU) + uint64(c.PoolSize) - 1
			if endU >= uint64(bcastU) {
				return errors.New(locales.ErrPoolOverflow(c.PoolStart, c.PoolSize))
			}
		}
		for _, reserved := range []string{c.ServerIP, c.Router} {
			if ip := net.ParseIP(reserved).To4(); ip != nil && netaddr.InRange(start, c.PoolSize, ip) {
				return errors.New(locales.ErrPoolReserved(reserved))
			}
		}
	}
	// 记忆表是按网卡名存的派生值，坏一套只丢那套：为它整份报错会连累用户
	// 手填的 IP 和网卡（历史 bug 就是这么把所有配置一起洗白的）。
	for name, p := range c.IfaceProfiles {
		if field := p.invalidField(); field != "" {
			delete(c.IfaceProfiles, name)
			c.note("%s", locales.NoteIfaceProfileDropped(name, field))
		}
	}
	if len(c.IfaceProfiles) == 0 {
		c.IfaceProfiles = nil // 空表不落盘，也别让界面看到空 map
	}
	return nil
}
