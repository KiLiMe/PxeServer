package ui

import (
	"github.com/vivaui/viva/ui"

	"pxeserv/internal/locales"
)

func (u *UI) leases() {
	section(locales.SectionLeases(), func() {
		ui.Text(locales.LeasesSummary(statusText(u.status), len(u.status.Leases)))
		for i := range u.status.Leases {
			l := u.status.Leases[i]
			ui.Key(l.MAC)
			ui.Row().Gap(14).Pad(5).Items(ui.Center).Children(func() {
				ui.Text(l.MAC + " · " + l.IP + " · " + l.ExpiresAt).Grow(1)
				ui.Text(locales.Seconds(l.Remaining))
				if ui.Button(locales.Release()).Clicked() {
					mac := l.MAC
					u.async(func() result {
						if msg := u.app.ReleaseLease(mac); msg != "" {
							return failed(msg)
						}
						return done(nil)
					})
				}
			})
		}
	})
}
