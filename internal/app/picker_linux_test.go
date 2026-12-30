//go:build linux

package app

import (
	"os/exec"
	"testing"
)

func TestDesktopPicker(t *testing.T) {
	tests := []struct {
		name    string
		desktop string
		want    string
	}{
		{"KDE", "KDE", "kdialog"},
		{"LXQt", "LXQt", "kdialog"},
		{"DDE", "Deepin", "kdialog"},
		{"GNOME 带发行版前缀", "ubuntu:GNOME", "zenity"},
		{"XFCE", "XFCE", "zenity"},
		{"Cinnamon", "X-Cinnamon", "zenity"},
		{"大小写与空格", " kde ", "kdialog"},
		{"不认识的桌面", "sway", ""},
		{"空值", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := desktopPicker(tt.desktop); got != tt.want {
				t.Fatalf("desktopPicker(%q) = %q，想要 %q", tt.desktop, got, tt.want)
			}
		})
	}
}

// TestPickerBin 覆盖「桌面认不出时谁装了就用谁」这条兜底：都能避开 xdg-desktop-portal。
func TestPickerBin(t *testing.T) {
	has := func(bins ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, b := range bins {
				if b == name {
					return "/usr/bin/" + name, nil
				}
			}
			return "", exec.ErrNotFound
		}
	}
	tests := []struct {
		name       string
		desktop    string
		kdeSession string
		bins       []string
		want       string
	}{
		{"KDE 有 kdialog", "KDE", "", []string{"kdialog"}, "kdialog"},
		{"KDE 没装 kdialog 不换别的", "KDE", "", []string{"zenity"}, ""},
		{"KDE_FULL_SESSION 兜底", "", "true", []string{"kdialog"}, "kdialog"},
		{"认不出的桌面用 zenity", "sway", "", []string{"zenity"}, "zenity"},
		{"认不出的桌面优先 zenity", "Hyprland", "", []string{"kdialog", "zenity"}, "zenity"},
		{"认不出的桌面只有 kdialog", "Hyprland", "", []string{"kdialog"}, "kdialog"},
		{"一个都没有", "sway", "", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pickerBin(tt.desktop, tt.kdeSession, has(tt.bins...)); got != tt.want {
				t.Fatalf("pickerBin = %q，想要 %q", got, tt.want)
			}
		})
	}
}

func TestPickerArgs(t *testing.T) {
	tests := []struct {
		name  string
		bin   string
		title string
		start string
		want  []string
	}{
		{"kdialog 带起点", "kdialog", "选目录", "/srv/pxe", []string{"--title", "选目录", "--getexistingdirectory", "/srv/pxe"}},
		{"kdialog 无起点", "kdialog", "选目录", "", []string{"--title", "选目录", "--getexistingdirectory"}},
		{"zenity 带起点", "zenity", "选目录", "/srv/pxe", []string{"--file-selection", "--directory", "--title=选目录", "--filename=/srv/pxe"}},
		{"zenity 无起点", "zenity", "选目录", "", []string{"--file-selection", "--directory", "--title=选目录"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pickerArgs(tt.bin, tt.title, tt.start)
			if len(got) != len(tt.want) {
				t.Fatalf("pickerArgs(%q) = %q，想要 %q", tt.bin, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("pickerArgs(%q) = %q，想要 %q", tt.bin, got, tt.want)
				}
			}
		})
	}
}
