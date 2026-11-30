package dhcp

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"pxeserv/internal/config"
)

func TestLinuxDHCPBroadcast(t *testing.T) {
	cfg := &config.Config{ServerIP: "127.0.0.1"}
	s := New(cfg, nil)
	if err := s.setupNetwork(); err != nil {
		t.Fatal(err)
	}
	listener, err := s.bindService("0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := bindUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	for _, tc := range []struct {
		name   string
		accept bool
	}{
		{"接收所选接口的广播", true},
		{"丢弃其他接口的报文", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			network := s.network
			if !tc.accept {
				network.ifIndex++
			}
			to := &net.UDPAddr{IP: net.IPv4(127, 255, 255, 255), Port: listener.LocalAddr().(*net.UDPAddr).Port}
			if _, err := client.WriteToUDP([]byte("broadcast"), to); err != nil {
				t.Fatal(err)
			}
			if err := listener.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			var buf [64]byte
			n, from, err := network.read(listener, buf[:])
			if !tc.accept {
				if !os.IsTimeout(err) {
					t.Fatalf("其他接口的报文未被过滤：%v", err)
				}
				return
			}
			if err != nil || string(buf[:n]) != "broadcast" {
				t.Fatalf("接收广播 = %q，错误 = %v", buf[:n], err)
			}
			if err := network.write(listener, []byte("reply"), from); err != nil {
				t.Fatal(err)
			}
			if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			n, from, err = client.ReadFromUDP(buf[:])
			if err != nil || string(buf[:n]) != "reply" || from.IP.String() != cfg.ServerIP {
				t.Fatalf("应答 = %q，来源 = %v，错误 = %v", buf[:n], from, err)
			}
		})
	}
}

func TestSetupNetworkByIfaceName(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cfg    config.Config
		noAddr bool
	}{
		{"网卡上有 server_ip", config.Config{Iface: "lo", ServerIP: "127.0.0.1"}, false},
		{"网卡上没有 server_ip", config.Config{Iface: "lo", ServerIP: "192.168.5.1", SubnetMask: "255.255.255.0"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(&tc.cfg, nil)
			if err := s.setupNetwork(); err != nil {
				t.Fatalf("选了网卡就该绑上，不该拒绝启动：%v", err)
			}
			if s.noAddr != tc.noAddr {
				t.Fatalf("noAddr = %v，想要 %v", s.noAddr, tc.noAddr)
			}
			if s.network.reply == nil {
				t.Fatal("没生成 pktinfo：广播应答会发不出去")
			}
			lo, err := net.InterfaceByName("lo")
			if err != nil {
				t.Fatal(err)
			}
			if s.network.ifIndex != uint32(lo.Index) {
				t.Fatalf("ifIndex = %d，想要 lo 的 %d", s.network.ifIndex, lo.Index)
			}
		})
	}
}

func TestSetupNetworkMissingIface(t *testing.T) {
	s := New(&config.Config{Iface: "nope0", ServerIP: "192.168.5.1"}, nil)
	err := s.setupNetwork()
	if err == nil {
		t.Fatal("网卡不存在时应当报错")
	}
	if !strings.Contains(err.Error(), "nope0") {
		t.Fatalf("错误里要带网卡名：%v", err)
	}
}

// 没地址时不能再用子网广播：本机到那个网段没有路由，发出去就是 ENETUNREACH。
func TestBroadcastDestWithoutAddr(t *testing.T) {
	s := New(&config.Config{Iface: "lo", ServerIP: "192.168.5.1", SubnetMask: "255.255.255.0"}, nil)
	if err := s.setupNetwork(); err != nil {
		t.Fatal(err)
	}
	dests := s.broadcastDests()
	if len(dests) != 1 || !dests[0].IP.Equal(net.IPv4(255, 255, 255, 255)) {
		t.Fatalf("无地址时广播目标 = %v，想要只有 255.255.255.255", dests)
	}
}

func TestIfaceAddress(t *testing.T) {
	lo, err := net.InterfaceByName("lo")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		ip   string
		want bool
	}{
		{"网卡上有的地址", "127.0.0.1", true},
		{"网卡上没有的地址", "192.168.5.1", false},
		{"空地址", "", false},
		{"IPv6 地址", "::1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ifaceAddress(lo, tc.ip) != nil
			if got != tc.want {
				t.Fatalf("ifaceAddress(lo, %q) = %v，想要 %v", tc.ip, got, tc.want)
			}
		})
	}
}
