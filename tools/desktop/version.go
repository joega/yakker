//go:build gio

package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"strings"
)

//go:embed VERSION
var versionText string

var desktopVersion = strings.TrimSpace(versionText)

func init() {
	flag.BoolFunc("version", "print the desktop release and exit", func(string) error {
		fmt.Println("Yakker", desktopVersion)
		os.Exit(0)
		return nil
	})
}
