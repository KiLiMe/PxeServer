package app

import (
	"os"
	"path/filepath"
	"testing"

	"pxeserv/internal/config"
)

// TestLoadConfigKeepsDiskOnBrokenFile 验证读不出来时只回落默认值、不写盘：
// 老 bug 是默认值直接落了盘，把用户手填的 IP / 网卡 / 地址池一次洗白。
func TestLoadConfigKeepsDiskOnBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	broken := []byte(`{"server_ip": "192.168.5.1", "pool_start": "not-an-ip"}`)
	if err := os.WriteFile(path, broken, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, msg := loadConfig(path)
	if msg == "" {
		t.Fatal("坏配置应报出原因")
	}
	if cfg == nil || cfg.ServerIP == "" {
		t.Fatalf("应回落到可用的默认配置：%+v", cfg)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(broken) {
		t.Fatalf("磁盘上的配置不该被改写：%s", after)
	}
}

// TestRefreshFromIface 验证启动时按网卡对齐服务器 IP：
// 有记忆表就整套套用（用户确认过的值优先），没记过才用网卡当前实地址。
func TestRefreshFromIface(t *testing.T) {
	// 手动填写（没记网卡）：不动。
	cfg := config.Default()
	if msg := refreshFromIface(cfg); msg != "" {
		t.Fatalf("没选网卡时不该动配置：%q", msg)
	}

	// 有记忆：不管网卡在不在，都套用记忆里的那一套。
	cfg = config.Default()
	cfg.Iface = "enp3s0"
	cfg.ServerIP = "192.168.1.151"
	cfg.PoolStart = "192.168.1.2"
	cfg.IfaceProfiles = map[string]config.IfaceProfile{
		"enp3s0": {
			ServerIP:   "192.168.5.1",
			PoolStart:  "192.168.5.2",
			PoolSize:   10,
			SubnetMask: "255.255.255.0",
			Broadcast:  "192.168.5.255",
		},
	}
	if msg := refreshFromIface(cfg); msg != "" {
		t.Fatalf("套用记忆不该报「跟随」提示：%q", msg)
	}
	if cfg.ServerIP != "192.168.5.1" || cfg.PoolStart != "192.168.5.2" || cfg.Broadcast != "192.168.5.255" {
		t.Fatalf("记忆没套上：%+v", cfg)
	}

	// 网卡名不存在且没记忆：保持原样，也不能崩。
	cfg = config.Default()
	cfg.Iface = "no-such-iface"
	before := cfg.ServerIP
	if msg := refreshFromIface(cfg); msg != "" {
		t.Fatalf("找不到网卡时不该改配置：%q", msg)
	}
	if cfg.ServerIP != before {
		t.Fatalf("IP 被意外改动：%s → %s", before, cfg.ServerIP)
	}
}
