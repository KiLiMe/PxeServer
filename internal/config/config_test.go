package config

import (
	"net"
	"testing"
)

// TestBootHost 逐级验证「回给客户端的服务器地址」：专用覆盖值优先，
// 其次是 NextServer（Normalize 已把它落成实际值），最后才是 ServerIP。
func TestBootHost(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want string
	}{
		{"专用覆盖值优先", Config{BootServerHost: "10.0.0.9", NextServer: "10.0.0.2", ServerIP: "10.0.0.1"}, "10.0.0.9"},
		{"其次 NextServer", Config{NextServer: "10.0.0.2", ServerIP: "10.0.0.1"}, "10.0.0.2"},
		{"最后 ServerIP", Config{ServerIP: "10.0.0.1"}, "10.0.0.1"},
		{"全空给空串", Config{}, ""},
	}
	for _, c := range cases {
		if got := c.cfg.BootHost(); got != c.want {
			t.Errorf("%s：BootHost() = %q，期望 %q", c.name, got, c.want)
		}
	}
}

// TestIsReserved 验证地址池不会把服务器自己与网关分出去。
func TestIsReserved(t *testing.T) {
	cfg := &Config{ServerIP: "192.168.5.1", Router: "192.168.5.254"}
	cases := []struct {
		ip   string
		want bool
	}{
		{"192.168.5.1", true},   // 服务器自己
		{"192.168.5.254", true}, // 网关
		{"192.168.5.2", false},
		{"192.168.5.255", false}, // 广播地址不在本判定里，由调用方另判
	}
	for _, c := range cases {
		if got := cfg.IsReserved(net.ParseIP(c.ip)); got != c.want {
			t.Errorf("IsReserved(%s) = %v，期望 %v", c.ip, got, c.want)
		}
	}

	// 没配网关时只挡服务器自己，空串不能被当成 0.0.0.0 误判。
	only := &Config{ServerIP: "192.168.5.1"}
	if only.IsReserved(net.ParseIP("0.0.0.0")) {
		t.Error("空网关不应把 0.0.0.0 判成保留地址")
	}
	if !only.IsReserved(net.ParseIP("192.168.5.1")) {
		t.Error("服务器自己的地址必须判成保留地址")
	}
}

// TestIfaceProfileRoundTrip 覆盖「按网卡记忆」的三件事：存进去、套出来、空字段不覆盖。
func TestIfaceProfileRoundTrip(t *testing.T) {
	c := Default()
	c.RememberIface("")
	if c.IfaceProfiles != nil {
		t.Fatal("手动填写（空网卡名）不该写记忆表")
	}

	c.ServerIP, c.SubnetMask, c.Broadcast = "192.168.5.1", "255.255.255.0", "192.168.5.255"
	c.PoolStart, c.PoolSize = "192.168.5.2", 10
	c.RememberIface("enp3s0")

	// 套用：从别的网段切回来，五项都该回到 enp3s0 那一套。
	c.ServerIP, c.PoolStart = "192.168.1.151", "192.168.1.2"
	if !c.RecallIface("enp3s0") {
		t.Fatal("记忆应被套用")
	}
	if c.ServerIP != "192.168.5.1" || c.PoolStart != "192.168.5.2" || c.PoolSize != 10 ||
		c.SubnetMask != "255.255.255.0" || c.Broadcast != "192.168.5.255" {
		t.Fatalf("套用后配置不对：%+v", c)
	}

	// 只存了一部分时，没存的字段必须保持原值，不能被清空。
	c.IfaceProfiles["enp2s0"] = IfaceProfile{ServerIP: "192.168.1.151"}
	c.PoolStart = "192.168.1.2"
	if !c.RecallIface("enp2s0") {
		t.Fatal("记忆应被套用")
	}
	if c.ServerIP != "192.168.1.151" || c.PoolStart != "192.168.1.2" {
		t.Fatalf("空字段覆盖了现值：%s / %s", c.ServerIP, c.PoolStart)
	}

	if c.RecallIface("") || c.RecallIface("no-such-iface") {
		t.Fatal("没记过的网卡不应套用任何东西")
	}
}

// 切网卡时 next_server 必须跟着新的 server_ip 走，否则客户端拿到本网段的 IP、
// 却被指向上一块网卡的地址（跨网段，连都连不上）。
func TestRecallIfaceFollowsServer(t *testing.T) {
	tests := []struct {
		name                          string
		nextServer, router, dns       string
		wantNext, wantRouter, wantDNS string
	}{
		{"还指着旧服务器", "192.168.1.151", "192.168.1.151", "192.168.1.151", "192.168.5.1", "192.168.5.1", "192.168.5.1"},
		{"空着", "", "", "", "192.168.5.1", "", ""},
		{"用户单独指定", "10.0.0.9", "10.0.0.1", "10.0.0.2", "10.0.0.9", "10.0.0.1", "10.0.0.2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Default()
			c.ServerIP, c.NextServer, c.Router, c.DNS = "192.168.1.151", tt.nextServer, tt.router, tt.dns
			c.IfaceProfiles = map[string]IfaceProfile{"enp3s0": {ServerIP: "192.168.5.1"}}
			c.RecallIface("enp3s0")
			if c.ServerIP != "192.168.5.1" {
				t.Fatalf("server_ip 未套用：%s", c.ServerIP)
			}
			if c.NextServer != tt.wantNext || c.Router != tt.wantRouter || c.DNS != tt.wantDNS {
				t.Fatalf("next/router/dns = %s/%s/%s，期望 %s/%s/%s",
					c.NextServer, c.Router, c.DNS, tt.wantNext, tt.wantRouter, tt.wantDNS)
			}
		})
	}
}
