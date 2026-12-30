package ui

import (
	"github.com/vivaui/viva/ui"

	"pxeserv/internal/locales"
)

func (u *UI) aboutView() {
	section(locales.SectionAbout(), func() { ui.Wrap(u.app.About()) })
}
