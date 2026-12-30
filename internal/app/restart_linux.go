//go:build linux

package app

import (
	"os"
	"syscall"
)

// Restart 用同一份可执行文件替换当前进程镜像。setcap 改的是文件上的 xattr，
// 能力要下一次 exec 才进 CapEff，所以「授权成功后重启」是生效的必要一步；
// 让界面一键完成，用户就不必自己关窗口、再去菜单里重新打开。
//
// 成功时不返回（进程已被替换成新镜像），失败时返回原因。
func (a *App) Restart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	a.Logf("重启程序以让授权生效：%s", exe)
	// syscall.Exec 替换的是当前进程：同一 PID、同一环境变量，标准输出与日志照旧。
	args := append([]string(nil), os.Args...)
	// argv[0] 换成绝对路径：程序可能是用 ./pxeserver 起的，
	// 而 exec 之后 ps 里显示的仍是 argv[0]。
	args[0] = exe
	return syscall.Exec(exe, args, os.Environ())
}
