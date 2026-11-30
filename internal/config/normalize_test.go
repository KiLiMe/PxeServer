package config

import (
	"strings"
	"testing"
)

func baseCfg() Config {
	c := *Default()
	c.ServerIP = "192.168.5.1"
	c.NextServer = "192.168.5.1"
	c.PoolStart = "192.168.5.2"
	c.PoolSize = 10
	c.SubnetMask = "255.255.255.0"
	c.Router = "192.168.5.1"
	c.Broadcast = "192.168.5.255"
	c.ProxyDHCP = false
	c.HTTPPort = 18080
	c.LeaseTime = 3600
	return c
}

// 这些校验都是为了拦住“配置保存成功、但客户端就是启不来”的隐性错误。
func TestNormalizeRejectsBadPool(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Config)
		want string
	}{
		{"池越过 254", func(c *Config) { c.PoolStart = "192.168.5.250"; c.PoolSize = 10 }, "越过"},
		{"/25 池越过广播地址", func(c *Config) {
			c.SubnetMask = "255.255.255.128"
			c.Broadcast = "192.168.5.127"
			c.PoolStart = "192.168.5.120"
			c.PoolSize = 10
		}, "越过"},
		{"池包含本机", func(c *Config) { c.PoolStart = "192.168.5.1" }, "包含了"},
		{"池大小超限", func(c *Config) { c.PoolSize = 300 }, "超过一个 C 段"},
		{"起始为 0", func(c *Config) { c.PoolStart = "192.168.5.0" }, "必须 >= 1"},
		{"HTTP 端口占 TFTP", func(c *Config) { c.HTTPPort = 69 }, "不能占用"},
		{"端口越界", func(c *Config) { c.HTTPPort = 99999 }, "超出范围"},
		{"租约太短", func(c *Config) { c.LeaseTime = 10 }, "租约时间"},
	}
	for _, tc := range cases {
		c := baseCfg()
		tc.mut(&c)
		err := c.Normalize()
		if err == nil {
			t.Fatalf("%s：期望报错，实际通过", tc.name)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s：错误信息 %q 不含 %q", tc.name, err.Error(), tc.want)
		}
	}
}

func TestNormalizeMovesPoolIntoSubnet(t *testing.T) {
	// 换了网卡、或静态 IP 还没生效时，旧地址池会落在别的网段。
	// 这种情况不能报错：上层会回落默认值，把用户手填的网卡和 IP 一起丢掉。
	c := baseCfg()
	c.PoolStart = "192.168.6.2"
	if err := c.Normalize(); err != nil {
		t.Fatalf("跨网段地址池不应报错: %v", err)
	}
	if c.PoolStart != "192.168.5.2" {
		t.Fatalf("地址池应被拉回本子网 .2，实际 %q", c.PoolStart)
	}
	notes := c.Notes()
	if len(notes) != 1 || !strings.Contains(notes[0], "192.168.6.2") {
		t.Fatalf("纠偏说明缺失或不对: %#v", notes)
	}
	if len(c.Notes()) != 0 {
		t.Fatal("Notes 应一次取完就清空")
	}

	// 网关占了 .2 时要跳到 .3，不能把地址池落在网关身上。
	c = baseCfg()
	c.Router = "192.168.5.2"
	c.PoolStart = "192.168.6.2"
	if err := c.Normalize(); err != nil {
		t.Fatalf("跨网段地址池不应报错: %v", err)
	}
	if c.PoolStart != "192.168.5.3" {
		t.Fatalf("网关占 .2 时地址池应为 .3，实际 %q", c.PoolStart)
	}
}

func TestNormalizeAcceptsSanePool(t *testing.T) {
	c := baseCfg()
	if err := c.Normalize(); err != nil {
		t.Fatalf("正常配置被拒: %v", err)
	}
	// /25 合法地址池（192.168.5.2 ~ 192.168.5.126）应通过
	c.SubnetMask = "255.255.255.128"
	c.Broadcast = "192.168.5.127"
	c.PoolStart = "192.168.5.120"
	c.PoolSize = 7
	if err := c.Normalize(); err != nil {
		t.Fatalf("合法 /25 配置被拒: %v", err)
	}
}

// TestNormalizeDropsBadIfaceProfile 验证记忆表坏一套只丢那套：
// 这块网卡现在可能没插线，地址在它自己那套里自洽就行，不与本站比。
func TestNormalizeDropsBadIfaceProfile(t *testing.T) {
	c := baseCfg()
	c.IfaceProfiles = map[string]IfaceProfile{
		"enp3s0": {
			ServerIP:   "192.168.5.1",
			SubnetMask: "255.255.255.0",
			Broadcast:  "192.168.5.255",
			PoolStart:  "192.168.5.2",
			PoolSize:   10,
		},
		"bad-mask": {SubnetMask: "255.255.255"},
		"bad-size": {PoolSize: 999},
	}

	if err := c.Normalize(); err != nil {
		t.Fatalf("坏记忆表不应让整份配置报错: %v", err)
	}
	if _, ok := c.IfaceProfiles["enp3s0"]; !ok {
		t.Fatal("正常的记忆被误删")
	}
	if _, ok := c.IfaceProfiles["bad-mask"]; ok {
		t.Fatal("掩码非法的记忆应被丢弃")
	}
	if _, ok := c.IfaceProfiles["bad-size"]; ok {
		t.Fatal("地址池大小越界的记忆应被丢弃")
	}
	notes := c.Notes()
	if len(notes) != 2 {
		t.Fatalf("丢两套应留两条说明，实际 %#v", notes)
	}

	// 空表归一成 nil：既不落盘，界面也不会看到空 map。
	c = baseCfg()
	c.IfaceProfiles = map[string]IfaceProfile{"x": {ServerIP: "nope"}}
	if err := c.Normalize(); err != nil {
		t.Fatalf("坏记忆表不应报错: %v", err)
	}
	if c.IfaceProfiles != nil {
		t.Fatalf("空表应归为 nil，实际 %#v", c.IfaceProfiles)
	}
}

// TestNormalizeMovesNextServerIntoSubnet 覆盖“选了网卡但 next_server 留在上一块网卡”
// 这种错位：DHCP 会把客户端指向一个跨网段的地址，PXE 阶段客户端没有路由，取不到文件。
func TestNormalizeMovesNextServerIntoSubnet(t *testing.T) {
	c := baseCfg()
	c.NextServer = "192.168.1.151"
	if err := c.Normalize(); err != nil {
		t.Fatalf("跨网段 next_server 不应报错: %v", err)
	}
	if c.NextServer != "192.168.5.1" {
		t.Fatalf("next_server 应回到服务器 IP，实际 %q", c.NextServer)
	}
	if notes := c.Notes(); len(notes) != 1 || !strings.Contains(notes[0], "192.168.1.151") {
		t.Fatalf("纠偏说明缺失或不对: %#v", notes)
	}

	// 同子网内的显式值（比如另一台机器兼 TFTP）必须原样保留。
	c = baseCfg()
	c.NextServer = "192.168.5.9"
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	if c.NextServer != "192.168.5.9" {
		t.Fatalf("同子网的 next_server 不该动，实际 %q", c.NextServer)
	}
}
