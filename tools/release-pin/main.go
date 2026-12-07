// release-pin verifies both release bundles before producing the updater pin.
package main

import (
	"flag"
	"fmt"
	"github.com/joega/yakker/internal/tool"
	"os"
)

func main() {
	source := flag.String("source", ".", "source checkout")
	archives := flag.String("archives", "dist", "release archive directory")
	commit := flag.String("commit", "", "full source commit used for both archives")
	flag.Parse()
	raw, err := tool.GenerateReleasePin(*source, *archives, *commit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "release-pin:", err)
		os.Exit(1)
	}
	if _, err = os.Stdout.Write(raw); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
