//go:build gio && !yakker_portable

package main

import "testing"

func TestWindowsGUITransport(t *testing.T) { testGUITransport(t) }
