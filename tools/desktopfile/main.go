// Command desktopfile 按 viva.toml 写出装到本机后的 Linux 菜单项。
// 名称、描述与译文来自 Viva 的 manifest / desktopentry 包；
// 这里只补安装路径（Exec / Icon / Path）与窗口类。
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/vivaui/viva/tools/desktopentry"
	"github.com/vivaui/viva/tools/manifest"
)

func main() {
	dir := flag.String("C", ".", "directory holding viva.toml")
	program := flag.String("program", "", "installed program path")
	launcher := flag.String("launcher", "", "optional launcher command placed before the program")
	icon := flag.String("icon", "", "installed icon path")
	wmclass := flag.String("wmclass", "", "StartupWMClass value")
	workdir := flag.String("path", "", "working directory (Path=)")
	flag.Parse()
	if *program == "" {
		fatal("missing -program")
	}
	data, err := desktopFile(*dir, *program, *launcher, *icon, *wmclass, *workdir)
	if err != nil {
		fatal(err.Error())
	}
	if _, err := os.Stdout.Write(data); err != nil {
		fatal(err.Error())
	}
}

func desktopFile(dir, program, launcher, icon, wmclass, workdir string) ([]byte, error) {
	loaded, err := manifest.Load(dir)
	if err != nil {
		return nil, err
	}
	if !loaded.Found {
		return nil, fmt.Errorf("desktopfile: %s has no viva.toml", dir)
	}
	exec := desktopentry.QuoteExec(program)
	if launcher = strings.TrimSpace(launcher); launcher != "" {
		exec = launcher + " " + exec
	}
	entry := desktopentry.Entry{
		Name:           loaded.App.Name,
		Comment:        loaded.Linux.Comment,
		Exec:           exec,
		Icon:           icon,
		Categories:     []string{loaded.Linux.LinuxCategory()},
		Keywords:       loaded.Linux.Keywords,
		Locales:        loaded.Linux.Locales,
		StartupWMClass: wmclass,
	}
	data, err := entry.Bytes()
	if err != nil {
		return nil, err
	}
	// Path 钉住工作目录：启动器给的 cwd 不可控（通常是 $HOME），
	// 而 config.json 的 tftp_root 默认是相对路径 ./boot——
	// 不钉住就会在 $HOME 下新建一个空 boot/ 并静默用上，客户端要菜单时拿到 404。
	if wd := strings.TrimSpace(workdir); wd != "" {
		if strings.ContainsAny(wd, "\n\r") {
			return nil, fmt.Errorf("desktopfile: working directory contains a line break")
		}
		data = append(data, []byte("Path="+wd+"\n")...)
	}
	return data, nil
}

func fatal(message string) {
	fmt.Fprintln(os.Stderr, "desktopfile: "+message)
	os.Exit(1)
}
