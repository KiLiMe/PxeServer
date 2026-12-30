package ui

import (
	"sort"
	"strconv"
	"strings"

	"github.com/vivaui/viva/ui"

	"pxeserv/internal/locales"
)

// addArchMapping 校验输入并把「架构号 → 启动文件」记进草稿配置。
func (u *UI) addArchMapping() {
	key := strings.TrimSpace(u.archKey)
	val := strings.TrimSpace(u.archValue)
	n, err := strconv.Atoi(key)
	if key == "" || err != nil || n < 0 {
		u.setMsg(msgError, locales.ArchKeyInvalid())
		return
	}
	if val == "" {
		u.setMsg(msgError, locales.ArchFileEmpty())
		return
	}
	if u.cfg.BootFileByArch == nil {
		u.cfg.BootFileByArch = map[string]string{}
	}
	u.cfg.BootFileByArch[strconv.Itoa(n)] = val
	u.archKey = ""
	u.archValue = ""
}

func (u *UI) archView() {
	section(locales.SectionArch(), func() {
		keys := make([]string, 0, len(u.cfg.BootFileByArch))
		for k := range u.cfg.BootFileByArch {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { a, _ := strconv.Atoi(keys[i]); b, _ := strconv.Atoi(keys[j]); return a < b })
		for _, k := range keys {
			key := k
			v := u.cfg.BootFileByArch[key]
			ui.Key(key)
			ui.Row().Gap(10).Items(ui.Center).Children(func() {
				ui.Text(key + " · " + archName(key)).Grow(1).Basis(0).MinWidth(0)
				ui.Column().Grow(1).Basis(0).MinWidth(0).Children(func() {
					if ui.TextField(&v, locales.BootFileLabel(), "").Height(32).Changed() {
						u.cfg.BootFileByArch[key] = v
					}
				})
				if ui.Button(locales.Remove()).Clicked() {
					ui.After(func() { delete(u.cfg.BootFileByArch, key) })
				}
			})
		}
		formRow(sf(locales.CustomArch(), &u.archKey), sf(locales.BootFileLabel(), &u.archValue))
		if ui.Button(locales.AddMapping()).Clicked() {
			u.addArchMapping()
		}
		ui.Text(locales.ArchFallback(u.cfg.BootFile))
		if ui.Button(locales.SaveArch()).Clicked() {
			u.saveAndStart(false)
		}
	})
}

func archName(k string) string {
	switch k {
	case "0":
		return locales.ArchBiosX86()
	case "6":
		return locales.ArchUefiX86()
	case "7":
		return locales.ArchUefiX64()
	case "9":
		return locales.ArchUefiX64Bc()
	case "10":
		return locales.ArchArm64()
	case "11":
		return locales.ArchArm64Bc()
	}
	return locales.ArchCustom()
}
