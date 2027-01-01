package ui

import (
	"os/exec"
	"strings"
)

// opened receives files that the app is asked to open.
var opened = make(chan string, 8)

// chooseFile shows the desktop's file window; "" means cancelled and false that
// there is none.
func chooseFile() (string, bool) {
	for _, c := range [][]string{
		{"zenity", "--file-selection", "--title=Choose an .npvt file", "--file-filter=NPV Tunnel files | *.npvt", "--file-filter=All files | *"},
		{"kdialog", "--getopenfilename", ".", "*.npvt|NPV Tunnel files"},
	} {
		if p, err := exec.LookPath(c[0]); err == nil {
			out, _ := exec.Command(p, c[1:]...).Output()
			return strings.TrimRight(string(out), "\n"), true
		}
	}
	return "", false
}
