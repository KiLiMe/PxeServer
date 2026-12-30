package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopFileUsesManifestAndInstallPaths(t *testing.T) {
	dir := t.TempDir()
	manifest := "[app]\n" +
		"name = \"PxeServer\"\n" +
		"id = \"com.kilime.pxeserver\"\n" +
		"version = \"0.2.0\"\n" +
		"package = \".\"\n" +
		"executable = \"pxeserver\"\n" +
		"\n" +
		"[linux]\n" +
		"category = \"Network\"\n" +
		"comment = \"English comment\"\n" +
		"\n" +
		"[linux.locales.zh_CN]\n" +
		"comment = \"中文描述\"\n"
	if err := os.WriteFile(filepath.Join(dir, "viva.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := desktopFile(dir, "/opt/pxeserver/pxeserver", "", "/opt/pxeserver/pxeserver.png", "com.kilime.pxeserver", "/opt/pxeserver")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"Name=PxeServer\n",
		"Comment=English comment\n",
		"Comment[zh_CN]=中文描述\n",
		"Exec=/opt/pxeserver/pxeserver\n",
		"Icon=/opt/pxeserver/pxeserver.png\n",
		"Categories=Network;\n",
		"StartupWMClass=com.kilime.pxeserver\n",
		"Path=/opt/pxeserver\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("桌面条目缺少 %q：\n%s", want, text)
		}
	}
}

func TestDesktopFileNeedsManifest(t *testing.T) {
	if _, err := desktopFile(t.TempDir(), "/x/y", "", "", "", ""); err == nil {
		t.Fatal("没有 viva.toml 时应报错")
	}
}
