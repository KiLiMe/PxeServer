package main

import (
	"bytes"
	"context"
	_ "embed"
	"flag"
	"fmt"
	"image/png"
	"os"
	"sync"
	"time"

	vapp "github.com/vivaui/viva/app"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"pxeserv/internal/app"
	"pxeserv/internal/firewall"
	"pxeserv/internal/locales"
	"pxeserv/internal/single"
	"pxeserv/internal/ui"
)

//go:embed build/appicon.png
var appIcon []byte

// decodeIcon 把嵌入的图标 PNG 解成窗口图标要的 RGBA 像素。
func decodeIcon(data []byte) (vapp.WindowIcon, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return vapp.WindowIcon{}, err
	}
	b := img.Bounds()
	if b.Dx() != b.Dy() {
		return vapp.WindowIcon{}, fmt.Errorf("窗口图标必须是正方形，实际 %dx%d", b.Dx(), b.Dy())
	}
	rgba := make([]byte, b.Dx()*b.Dy()*4)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*b.Dx() + x) * 4
			rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = byte(r>>8), byte(g>>8), byte(bl>>8), byte(a>>8)
		}
	}
	return vapp.WindowIcon{Size: b.Dx(), RGBA: rgba}, nil
}

func main() {
	// 提权分支（-firewall-apply/-firewall-remove）要在界面初始化之前处理并直接退出。
	if firewall.HandleCLI() {
		return
	}
	// 单实例：已有窗口在跑时把它拉到前台就退出，避免两份都去抢 67/69/80 端口、
	// 互相覆盖同一个 config.json。名字由平台自己套命名空间：
	// Windows 用互斥体 Local\PXE Server，Linux 用 $XDG_RUNTIME_DIR/pxe-server.lock。
	release, already, err := single.Acquire("PXE Server")
	if err != nil {
		fmt.Fprintln(os.Stderr, "单实例检查：", err)
	} else {
		defer release()
		if already {
			if !single.Focus(locales.AppTitle()) {
				fmt.Fprintln(os.Stderr, "已有一个 PXE 启动服务器在运行。")
			}
			return
		}
	}
	debugPort := flag.Int("debug-port", 0, "本机调试接口端口（仅 127.0.0.1；0 或不传表示不开）")
	flag.Parse()
	a := app.NewApp()
	a.SetDebugPort(*debugPort)
	done := make(chan struct{})
	var startup sync.WaitGroup
	u := ui.New(a)
	err = vapp.RunApplication(func(application *vapp.Application) error {
		u.UseDelivery(application.Delivery())
		cfg := vapp.Config{
			Title:       locales.AppTitle(),
			Class:       "com.kilime.pxeserver",
			Width:       1000,
			Height:      800,
			MinWidth:    760,
			MinHeight:   600,
			Invalidator: u.Invalidator(),
			OnClosed: func() {
				close(done)
				application.Quit()
			},
		}
		if icon, iconErr := decodeIcon(appIcon); iconErr != nil {
			a.Logf("窗口图标：%v", iconErr)
		} else {
			cfg.Icon = icon
		}
		theme := ui.Theme()
		if _, err := desktop.OpenWindow(application, cfg, vui.PageConfig{View: u.Page, Theme: &theme}); err != nil {
			return err
		}
		// 读配置、起服务可能卡在磁盘或端口上，别占界面线程。
		startup.Add(1)
		go func() {
			defer startup.Done()
			a.Startup(context.Background())
			u.Post(func() { u.Load(); u.Refresh() })
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					u.Post(u.Refresh)
				}
			}
		}()
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	startup.Wait()
	u.Wait()
	a.Shutdown(context.Background())
}
