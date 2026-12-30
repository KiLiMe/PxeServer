package app

import (
	vapp "github.com/vivaui/viva/app"

	"pxeserv/internal/locales"
)

// PickFolder 让用户选启动目录；取消或出错时返回空串，由界面保持原值。
// Linux 上优先用桌面原生的外部选择器（KDE→kdialog，GTK 桌面→zenity），
// 装不上或桌面不认识才回落到 Viva 的目录选择器（系统原生对话框）。
func (a *App) PickFolder(current string) string {
	if a.ctx == nil {
		return ""
	}
	title := locales.PickBootRootTitle()
	if path, handled := pickFolderExternal(title, current); handled {
		return path
	}
	path, err := vapp.OpenDirectory(vapp.OpenDirectoryOptions{Title: title, InitialDirectory: current})
	if err != nil {
		return ""
	}
	return path
}

// CopyText 把一段文本放进系统剪贴板；失败不报错（界面的复制按钮没有别的失败出口）。
func (a *App) CopyText(text string) { _ = vapp.SetClipboardText(text) }

func (a *App) OpenBootFolder() string {
	root := a.GetConfig().TFTPRoot
	if err := vapp.OpenPath(root); err != nil {
		return err.Error()
	}
	return root
}
