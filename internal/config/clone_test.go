package config

import "testing"

func TestClone(t *testing.T) {
	cfg := Default()
	cfg.BootFileByArch = map[string]string{"7": "ipxe.efi"}
	cp := cfg.Clone()
	if cp == cfg {
		t.Fatal("Clone 应返回新对象")
	}
	cp.BootFileByArch["7"] = "other.efi"
	cp.BootFileByArch["10"] = "arm64.efi"
	if cfg.BootFileByArch["7"] != "ipxe.efi" || len(cfg.BootFileByArch) != 1 {
		t.Fatalf("修改副本影响了原配置：%v", cfg.BootFileByArch)
	}

	if got := (*Config)(nil).Clone(); got == nil || got.HTTPPort != Default().HTTPPort {
		t.Fatalf("nil 配置应回落到默认配置，实际 %+v", got)
	}
}

func TestCloneCopiesIfaceProfiles(t *testing.T) {
	cfg := Default()
	cfg.ServerIP, cfg.PoolSize = "192.168.5.1", 10
	cfg.RememberIface("enp3s0")
	cp := cfg.Clone()
	cp.ServerIP = "10.0.0.1"
	cp.RememberIface("enp3s0")
	cp.ServerIP = "192.168.1.151"
	cp.RememberIface("enp2s0")
	if p := cfg.IfaceProfiles["enp3s0"]; p.ServerIP != "192.168.5.1" || len(cfg.IfaceProfiles) != 1 {
		t.Fatalf("修改副本影响了原配置：%+v", cfg.IfaceProfiles)
	}
}
