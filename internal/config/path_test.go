package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestDefaultPath 确认配置路径落在 exe 同目录（可写时）且是绝对路径
// （用相对路径时提权子进程会读到另一份 config.json）。
func TestDefaultPath(t *testing.T) {
	got := DefaultPath()
	if !filepath.IsAbs(got) {
		t.Fatalf("DefaultPath = %q，期望绝对路径", got)
	}
	if !strings.HasSuffix(got, string(filepath.Separator)+"config.json") {
		t.Fatalf("DefaultPath = %q，期望以 config.json 结尾", got)
	}
}

// TestDefaultPathFor 覆盖「exe 同目录优先、不可写回落用户配置目录」这条取舍：
// deb / rpm 把程序装在 /usr/bin，普通用户写不进去。
func TestDefaultPathFor(t *testing.T) {
	userDir := filepath.Join("home", "u", ".config", "pxeserver")
	cases := []struct {
		name     string
		dir      string
		writable bool
		userDir  string
		want     string
	}{
		{"exe 同目录可写", filepath.Join("opt", "pxeserver"), true, userDir, filepath.Join("opt", "pxeserver", "config.json")},
		{"exe 同目录只读", "/usr/bin", false, userDir, filepath.Join(userDir, "config.json")},
		{"取不到 exe 目录", "", true, userDir, filepath.Join(userDir, "config.json")},
		{"两边都没有", "", false, "", "config.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := defaultPathFor(tc.dir, func(string) bool { return tc.writable }, func() string { return tc.userDir })
			if got != tc.want {
				t.Fatalf("defaultPathFor = %q，期望 %q", got, tc.want)
			}
		})
	}
}
