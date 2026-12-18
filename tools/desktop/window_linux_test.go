//go:build gio && !yakker_portable

package main

import "testing"

func TestLinuxGUITransport(t *testing.T) { testGUITransport(t) }
