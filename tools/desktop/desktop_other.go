//go:build gio && (!linux || yakker_portable)

package main

import "time"

type themeSource struct{}

func platformTheme() themeSource                { return themeSource{} }
func (themeSource) refresh(time.Time, *palette) {}
func (themeSource) name() string                { return "System" }
