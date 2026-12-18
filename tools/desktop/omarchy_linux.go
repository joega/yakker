//go:build gio && linux && !yakker_portable

package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type themeSource struct {
	paths  []string
	next   time.Time
	loaded os.FileInfo
}

func (themeSource) name() string { return "Omarchy" }
func readPalette(path string) (palette, bool) {
	var t struct{ Background, Foreground, Accent, Red string }
	if _, err := toml.DecodeFile(path, &t); err != nil {
		return palette{}, false
	}
	v := palette{hex(t.Background), hex(t.Foreground), hex(t.Accent), hex(t.Red)}
	if v.red.A == 0 {
		v.red = v.accent
	}
	return v, v.bg.A != 0 && v.fg.A != 0 && v.accent.A != 0 && v.bg != v.fg
}
func platformTheme() themeSource {
	home, _ := os.UserHomeDir()
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		state = filepath.Join(home, ".local", "state")
	}
	config, _ := os.UserConfigDir()
	return themeSource{paths: []string{filepath.Join(state, "omarchy/current/theme/colors.toml"), filepath.Join(config, "omarchy/current/theme/colors.toml")}}
}

func (t *themeSource) refresh(now time.Time, automatic *palette) {
	if !now.Before(t.next) {
		t.next = now.Add(time.Second)
		for _, path := range t.paths {
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			if t.loaded != nil && os.SameFile(t.loaded, info) && info.Size() == t.loaded.Size() && info.ModTime() == t.loaded.ModTime() {
				break
			}
			if v, ok := readPalette(path); ok {
				t.loaded = info
				*automatic = v
				break
			}
		}
	}
}
