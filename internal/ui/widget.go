// 拆分点：跨页面复用的控件词汇（提示条、分节、表单行、状态文字）。
// 引用方向：各页面文件 → 本文件。本文件不持有状态、不调 app。

package ui

import (
	"github.com/vivaui/viva/ui"

	"pxeserv/internal/app"
	"pxeserv/internal/locales"
)

// hintAction 是提示条右侧的补救按钮：把文案里的一步做成可点的。
type hintAction struct {
	label string
	on    func()
}

// hintBox 是页面里的内联提示条（不是浮动通知），配色与 Toast 共用一张表。
// 右侧可带补救按钮，最多两个，多了挤不下；不需要按钮时就不传。
// 文案要短：长解释留给弹框与文档，提示条只留一句结论。
func hintBox(text string, kind int, actions ...hintAction) {
	bg, border := toastColors(toastType(kind))
	ui.Row().FillWidth().Pad(8).Radius(6).Gap(10).Items(ui.Center).Background(bg).Border(1, border).Children(func() {
		ui.Wrap(text).Grow(1)
		for _, a := range actions {
			act := a
			if ui.Button(act.label).Clicked() {
				act.on()
			}
		}
	})
}

func statusText(s app.Status) string {
	if s.Running {
		return locales.StatusRunning(s.ServerIP)
	}
	return locales.StatusStopped()
}

func section(title string, body func()) {
	t := ui.PageTheme()
	ui.Column().FillWidth().Pad(14).Gap(10).Radius(8).Background(t.Card).Border(1, t.Border).Children(func() {
		ui.Text(title).FontSize(15).Bold()
		body()
	})
}

// formField 在表单行里放一列「标签 + 输入框」，列与列等分宽度。
func formField(label string, v *string) {
	ui.Column().Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
		ui.Text(label).FontSize(12)
		ui.TextField(v, label, "").Height(32)
	})
}

// formRow 把若干 formField 并排在一行。
func formRow(fs ...func()) {
	ui.Row().Gap(10).Children(func() {
		for _, f := range fs {
			f()
		}
	})
}

func sf(label string, v *string) func() { return func() { formField(label, v) } }
