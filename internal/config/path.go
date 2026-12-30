package config

import (
	"os"
	"path/filepath"
	"sync"
)

// DefaultPath 返回配置文件路径：优先 exe 同目录的 config.json（便携目录、
// Windows 单文件、~/.local/opt 与构建目录都靠它）；exe 所在目录不可写时
// （deb / rpm 装进 /usr/bin）回落到用户配置目录，普通用户才存得下配置。
// 提权后的防火墙子进程 CWD 可能不同，用相对路径会读到另一份 config.json，
// runtime 段就对不上了，所以这里一律转成绝对路径。
func DefaultPath() string { return defaultPathCache() }

var defaultPathCache = sync.OnceValue(computeDefaultPath)

func computeDefaultPath() string {
	return defaultPathFor(executableDir(), dirWritable, userConfigDir)
}

// defaultPathFor 是默认路径的可测内核：三个外部条件都从参数进来。
func defaultPathFor(dir string, writable func(string) bool, userDir func() string) string {
	if dir != "" && writable(dir) {
		return filepath.Join(dir, "config.json")
	}
	if d := userDir(); d != "" {
		return filepath.Join(d, "config.json")
	}
	return "config.json"
}

// executableDir 返回可执行文件所在目录；取不到时返回空串。
func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// dirWritable 用「试建一个临时文件」判断目录能不能写：权限位、只读挂载、
// ACL 都算在里面，比只看权限位准。
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".pxeserver-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// userConfigDir 是回落的用户配置目录（Linux 为 ~/.config/pxeserver）。
func userConfigDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "pxeserver")
}
