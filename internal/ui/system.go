package ui

import (
	_ "embed"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	fyne "fyne.io/fyne/v2"
)

//go:embed icon.png
var iconPNG []byte

// setIcon gives the window its icon; the Mac takes it from the app itself.
func setIcon(a fyne.App) {
	if !onMac {
		a.SetIcon(fyne.NewStaticResource("icon.png", iconPNG))
	}
}

// Only the Mac app can also cover just the apps that follow the proxy settings;
// on the other systems it is always the whole computer.
const onMac = runtime.GOOS == "darwin"

var words = func() *strings.Replacer {
	system := "Windows"
	switch runtime.GOOS {
	case "darwin":
		return strings.NewReplacer()
	case "linux":
		system = "Linux"
	}
	return strings.NewReplacer("macOS", system, "the Mac's", "the computer's", "your Mac", "your computer",
		"this Mac", "this computer", "the whole Mac", "the whole computer", "the Mac", "the computer")
}()

// say puts a text that was written for the Mac into this system's words.
func say(text string) string { return words.Replace(text) }

// askNote is shown while the system may ask for permission.
func askNote() string {
	if runtime.GOOS == "windows" {
		return "Windows asks if the app may make changes, to cover every app."
	}
	return say("macOS may ask for your password, to cover every app.")
}

// coverNote explains in About what is covered.
func coverNote() string {
	switch runtime.GOOS {
	case "darwin":
		return "Every app on this Mac is covered, which is why macOS asks for your password. You can turn that off in the menu; then only apps that follow the Mac's proxy settings are covered."
	case "windows":
		return "Every app on this computer is covered, which is why Windows asks for permission when you connect."
	}
	return "Every app on this computer is covered, which is why you are asked for your password when you connect."
}

// single makes sure the app runs once: a second start hands its files to the
// first and brings that window up. The Mac does this by itself.
func single(dir string, args []string, show func(args []string)) (first bool, stop func()) {
	stop = func() {}
	if onMac || os.MkdirAll(dir, 0o700) != nil {
		return true, stop
	}
	at := filepath.Join(dir, "window.sock")
	if c, err := net.DialTimeout("unix", at, time.Second); err == nil {
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_ = json.NewEncoder(c).Encode(args)
		_, _ = c.Read(make([]byte, 1))
		return false, stop
	}
	_ = os.Remove(at)
	l, err := net.Listen("unix", at)
	if err != nil {
		return true, stop // an odd folder; the app still works
	}
	_ = os.Chmod(at, 0o600)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			var args []string
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			if json.NewDecoder(io.LimitReader(c, 1<<16)).Decode(&args) == nil {
				show(args)
			}
			_, _ = c.Write([]byte{1})
			c.Close()
		}
	}()
	return true, func() { l.Close() }
}
