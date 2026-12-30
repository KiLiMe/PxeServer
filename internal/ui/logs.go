package ui

import (
	"strings"

	"github.com/vivaui/viva/ui"

	"pxeserv/internal/app"
	"pxeserv/internal/locales"
	"pxeserv/internal/logbook"
)

// logText 把日志行拼成可直接复制的文本。
func logText(lines []app.LogLine) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Text
	}
	return strings.Join(out, "\n")
}

// troubleLines 只挑出需要人看的行（警告与错误）。
// 级别由写日志的一方标注，不靠中文关键词猜。
func troubleLines(lines []app.LogLine) []string {
	var out []string
	for _, l := range lines {
		if l.Level >= logbook.Warn {
			out = append(out, l.Text)
		}
	}
	return out
}

// filteredLogText 按当前筛选把日志拼成可直接复制的文本。
func (u *UI) filteredLogText(troubles []string) string {
	if u.filter == 1 {
		return strings.Join(troubles, "\n")
	}
	return logText(u.logs)
}

func (u *UI) logView() {
	section(locales.SectionLogs(), func() {
		troubles := troubleLines(u.logs)
		ui.Choice(&u.filter, []int{0, 1}, func(i int) string {
			if i == 0 {
				return locales.FilterAllCount(len(u.logs))
			}
			return locales.FilterErrorsCount(len(troubles))
		})
		ui.Row().Gap(8).Children(func() {
			if ui.Button(locales.CopyLog()).Clicked() {
				u.app.CopyText(u.filteredLogText(troubles))
				u.setMsg(msgSuccess, locales.LogCopied())
			}
			if ui.Button(locales.ClearLog()).Clicked() {
				u.async(func() result {
					u.app.ClearLogs()
					return ok(locales.LogCleared(), nil)
				})
			}
			if ui.Button(locales.ExportLog()).Clicked() {
				u.async(func() result {
					if msg := u.app.SaveLogFile(); msg != "" {
						return failed(msg)
					}
					return ok(locales.LogExported(), nil)
				})
			}
		})
		u.logsText = u.filteredLogText(troubles)
		ui.TextArea(&u.logsText, locales.SectionLogs(), "").Height(440).ReadOnly(true)
	})
}
