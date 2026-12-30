package locales

import (
	"testing"
)

func TestFormatPlaceholders(t *testing.T) {
	if got, want := Catalog.Format("zh-Hans", "statusRunning", map[string]any{"ip": "192.168.5.1"}), "运行中 · 192.168.5.1"; got != want {
		t.Fatalf("Format = %q，期望 %q", got, want)
	}
	// 缺参数时原样保留占位符，界面上一眼能看出哪条文案没传参。
	if got, want := Catalog.Format("zh-Hans", "statusRunning", nil), "运行中 · {ip}"; got != want {
		t.Fatalf("Format = %q，期望 %q", got, want)
	}
	// 不存在的键原样返回键名。
	if got := Catalog.Format("zh-Hans", "noSuchKey", nil); got != "noSuchKey" {
		t.Fatalf("未知键应原样返回：%q", got)
	}
}

// TestFormatPlural 覆盖用到的 ICU 复数子集：=N、one、other 与 #。
func TestFormatPlural(t *testing.T) {
	cases := []struct {
		locale, key string
		args        map[string]any
		want        string
	}{
		{"zh-Hans", "seconds", map[string]any{"n": 5}, "5 秒"},
		{"zh-Hans", "leasesSummary", map[string]any{"status": "已停止", "count": 0}, "服务：已停止 · 0 条"},
		{"en", "seconds", map[string]any{"n": 1}, "1 second"},
		{"en", "seconds", map[string]any{"n": 2}, "2 seconds"},
		{"en", "leasesSummary", map[string]any{"status": "Stopped", "count": 0}, "Services: Stopped · no leases"},
		{"en", "leasesSummary", map[string]any{"status": "Stopped", "count": 1}, "Services: Stopped · 1 lease"},
		{"en", "leasesSummary", map[string]any{"status": "Stopped", "count": 3}, "Services: Stopped · 3 leases"},
	}
	for _, tc := range cases {
		if got := Catalog.Format(tc.locale, tc.key, tc.args); got != tc.want {
			t.Errorf("Format(%q, %q, %v) = %q，期望 %q", tc.locale, tc.key, tc.args, got, tc.want)
		}
	}
}

// TestMatchLanguage 确认地区标签归到有的语言，不认识的语言回落到源语言。
func TestMatchLanguage(t *testing.T) {
	cases := []struct {
		locale, want string
	}{
		{"zh-CN", "已停止"},
		{"zh-Hans", "已停止"},
		{"zh_TW.UTF-8", "已停止"},
		{"en-US", "Stopped"},
		{"en", "Stopped"},
		{"de", "已停止"},
		{"", "已停止"},
	}
	for _, tc := range cases {
		if got := Catalog.Format(tc.locale, "statusStopped", nil); got != tc.want {
			t.Errorf("Format(%q) = %q，期望 %q", tc.locale, got, tc.want)
		}
	}
}

// TestSetLocale 确认设置过的语言会改变 Locale()，空串回到跟随系统。
func TestSetLocale(t *testing.T) {
	before := Locale()
	t.Cleanup(func() { SetLocale(before) })

	SetLocale("en-US")
	if got := Locale(); got != "en-US" {
		t.Fatalf("Locale = %q，期望 en-US", got)
	}
	if got, want := In(Locale()).StatusStopped(), "Stopped"; got != want {
		t.Fatalf("StatusStopped = %q，期望 %q", got, want)
	}
	SetLocale("")
	t.Setenv("LANGUAGE", "zh_CN.UTF-8")
	if got := Locale(); got != "zh-CN" {
		t.Fatalf("跟随系统时 Locale = %q，期望 zh-CN", got)
	}
	if got, want := In(Locale()).StatusStopped(), "已停止"; got != want {
		t.Fatalf("StatusStopped = %q，期望 %q", got, want)
	}
}
