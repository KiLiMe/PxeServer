package dhcp

import (
	"encoding/binary"
	"fmt"
	"net"

	"golang.org/x/sys/unix"

	"pxeserv/internal/logbook"
)

type dhcpNetwork struct {
	ifIndex uint32
	reply   []byte
}

func (s *Server) setupNetwork() error {
	// 按网卡而不是按地址绑：网卡上暂时没有 server_ip 也照绑，
	// 这样网线没插就能先起服务，插上线、地址生效后自动开始应答。
	iface, err := s.serverInterface()
	if err != nil {
		return err
	}
	s.network.ifIndex = uint32(iface.Index)
	info := unix.Inet4Pktinfo{Ifindex: int32(iface.Index)}
	if addr := ifaceAddress(iface, s.cfg.ServerIP); addr != nil {
		copy(info.Spec_dst[:], addr)
	} else {
		// 没有地址时源地址留 0.0.0.0：内核按 ipi_ifindex 选出口与源地址，
		// 广播照样发得出去（实测只有不带 pktinfo 时才 ENETUNREACH）。
		s.noAddr = true
		s.logger(logbook.Warn, "DHCPd：网卡 %s 上还没有地址 %s，先按网卡监听；插上网线后自动应答", iface.Name, s.cfg.ServerIP)
	}
	s.network.reply = unix.PktInfo4(&info)
	return nil
}

// serverInterface 找出这次监听哪块网卡：配置里选了网卡就认名字（不为它有没有地址所动），
// 没选（旧配置、命令行只给了 IP）才退回去找带 server_ip 的那块。
func (s *Server) serverInterface() (*net.Interface, error) {
	if name := s.cfg.Iface; name != "" {
		iface, err := net.InterfaceByName(name)
		if err != nil {
			return nil, fmt.Errorf("网卡 %s 不存在（已拔出或被改名？）：%w", name, err)
		}
		return iface, nil
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for i := range ifaces {
		if ifaceAddress(&ifaces[i], s.cfg.ServerIP) != nil {
			return &ifaces[i], nil
		}
	}
	return nil, fmt.Errorf("没找到带地址 %s 的网卡：在主页「网卡」里选一块，或改「服务器 IP」", s.cfg.ServerIP)
}

// ifaceAddress 返回网卡上的 serverIP（4 字节形式），没有就是 nil。
func ifaceAddress(iface *net.Interface, serverIP string) net.IP {
	want := net.ParseIP(serverIP).To4()
	if want == nil {
		return nil
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return nil
	}
	for _, addr := range addrs {
		if subnet, ok := addr.(*net.IPNet); ok && want.Equal(subnet.IP) {
			return want
		}
	}
	return nil
}

func (s *Server) bindService(port string) (*net.UDPConn, error) {
	// Linux 把目的地址为广播的报文交给通配监听，由 IP_PKTINFO 提供实际入口网卡。
	conn, err := bindUDP(":" + port)
	if err != nil {
		return nil, err
	}
	raw, err := conn.SyscallConn()
	if err == nil {
		var sockErr error
		if err = raw.Control(func(fd uintptr) {
			sockErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_PKTINFO, 1)
		}); err == nil {
			err = sockErr
		}
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func (n *dhcpNetwork) read(conn *net.UDPConn, buf []byte) (int, *net.UDPAddr, error) {
	var control [64]byte
	for {
		count, controlLen, flags, from, err := conn.ReadMsgUDP(buf, control[:])
		if err != nil {
			return 0, nil, err
		}
		if flags&(unix.MSG_CTRUNC|unix.MSG_TRUNC) != 0 {
			continue
		}
		if packetInterface(control[:controlLen]) == n.ifIndex {
			return count, from, nil
		}
	}
}

// packetInterface 读取 struct in_pktinfo 的首字段 ipi_ifindex。
func packetInterface(control []byte) uint32 {
	for len(control) != 0 {
		header, data, rest, err := unix.ParseOneSocketControlMessage(control)
		if err != nil {
			return 0
		}
		if header.Level == unix.IPPROTO_IP && header.Type == unix.IP_PKTINFO && len(data) >= unix.SizeofInet4Pktinfo {
			return binary.NativeEndian.Uint32(data)
		}
		control = rest
	}
	return 0
}

func (n *dhcpNetwork) write(conn *net.UDPConn, payload []byte, to *net.UDPAddr) error {
	if n.reply == nil {
		_, err := conn.WriteToUDP(payload, to)
		return err
	}
	_, _, err := conn.WriteMsgUDP(payload, n.reply, to)
	return err
}
