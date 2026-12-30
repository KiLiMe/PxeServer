package ui

import (
	"github.com/vivaui/viva/ui"
)

// toastType 把内部消息级别映射成提示条类型，供配色表（toastColors）使用。
func toastType(kind int) string {
	switch kind {
	case msgSuccess:
		return "success"
	case msgWarn:
		return "warning"
	case msgError:
		return "error"
	}
	return "info"
}

// toastKind 把内部消息级别映射成 Viva 的 Toast 类型。
func toastKind(kind int) ui.ToastKind {
	switch kind {
	case msgSuccess:
		return ui.ToastSuccess
	case msgWarn:
		return ui.ToastWarning
	case msgError:
		return ui.ToastError
	}
	return ui.ToastInfo
}

// setMsg 记下一条操作结果：错误留在页头的提示条上，直到用户关掉或下一条错误顶替；
// 其它消息交给 Toast，到点自己消失。
func (u *UI) setMsg(kind int, text string) {
	if text == "" {
		return
	}
	if kind == msgError {
		u.errText = text
		return
	}
	u.toaster.Show(text, "", toastKind(kind))
}

// toastColors 按类型返回底色与边框色：页头的错误提示条与 Toast 共用一张表。
func toastColors(kind string) (bg, border ui.Color) {
	switch kind {
	case "success":
		return ui.RGB(0xf0, 0xf9, 0xf4), ui.RGB(0xba, 0xdb, 0xcc)
	case "warning":
		return ui.RGB(0xff, 0xf8, 0xe6), ui.RGB(0xff, 0xe5, 0x8f)
	case "error":
		return ui.RGB(0xfd, 0xf2, 0xf2), ui.RGB(0xf5, 0xc2, 0xc7)
	}
	return ui.RGB(0xf0, 0xf6, 0xfc), ui.RGB(0xcf, 0xe2, 0xff)
}
