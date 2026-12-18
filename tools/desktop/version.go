//go:build gio

package main

import (
	"flag"
	"fmt"
	"os"
)

var desktopVersion = "2.0.0-rc.5+phase5h"

func init() {
	flag.BoolFunc("version", "print the desktop release and exit", func(string) error {
		fmt.Println("Yakker", desktopVersion)
		os.Exit(0)
		return nil
	})
}
