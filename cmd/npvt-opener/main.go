// Command npvt-opener is a Mac app that opens NPV Tunnel .npvt files.
package main

import (
	"os"

	"npvtopener/internal/fulltunnel"
	"npvtopener/internal/ui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == fulltunnel.Arg {
		os.Exit(fulltunnel.Helper(os.Args[2:]))
	}
	ui.Run()
}
