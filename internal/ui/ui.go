// Package ui is the NPVT Opener window: open a file and connect to its best server.
package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"npvtopener/internal/core"
	"npvtopener/internal/fulltunnel"
	"npvtopener/internal/model"
	"npvtopener/internal/npvt"
	"npvtopener/internal/sysproxy"
)

const (
	firstPort   = 42809
	testWorkers = 6
	testTimeout = 15 * time.Second
	savedName   = "last.npvt"
)

type row struct {
	npvt.Server
	ping    int64
	verdict model.Verdict
}

// App is the window and its state. Everything here is used on the UI goroutine
// only; background work reports back through fyne.Do.
type App struct {
	fyneApp fyne.App
	win     fyne.Window
	dir     string
	sys     *sysproxy.Manager
	mac     *fulltunnel.Tunnel

	rows      []row // in file order
	view      []int // indices into rows, best first
	selected  int   // index into rows, or -1
	connected int   // index into rows, or -1
	tunnel    *core.Tunnel
	on        bool      // same as tunnel != nil; read by the backdrop
	connName  string    // title of the connected server
	since     time.Time // when it connected
	stopClock chan struct{}
	retries   int                // how many more servers to try if this one is dead
	task      string             // what is running ("" = nothing), shown as the state
	cancel    context.CancelFunc // stops the running task, if it can be stopped

	// start brings a tunnel up and points macOS at it; replaced in tests.
	start func(config []byte) (*core.Tunnel, error)

	backdrop *canvas.Raster
	power    *dial
	state    *canvas.Text  // one or two words: what is going on
	status   *widget.Label // one sentence of detail
	clock    *canvas.Text  // connected server and time
	menuBtn  *pressable
	title    *widget.Label // file name
	testBtn  *pill
	head     *fyne.Container
	list     *widget.List
	empty    fyne.CanvasObject
}

// probe tests one server; replaced in tests.
var probe = core.ProbeFull

// New builds the app, keeping its files in dir.
func New(fa fyne.App, dir string) *App {
	a := &App{fyneApp: fa, dir: dir, sys: sysproxy.New(dir), mac: newMac(dir), selected: -1, connected: -1}
	a.start = func(config []byte) (*core.Tunnel, error) {
		mac := a.mac
		if !a.wholeMac() {
			mac = nil
		}
		return connect(config, a.sys, mac)
	}
	fa.Settings().SetTheme(newLook())
	setIcon(fa)
	a.win = fa.NewWindow("NPVT Opener")
	a.win.Resize(fyne.NewSize(440, roomFor(800)))
	a.win.SetContent(a.build())
	a.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		if len(uris) > 0 {
			a.openPath(uris[0].Path())
		}
	})
	a.refresh()
	return a
}

// Run starts the app and blocks until it quits.
func Run() {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "NPVT Opener")
	var a *App
	open := func(args []string) {
		for _, p := range args {
			if strings.EqualFold(filepath.Ext(p), ".npvt") {
				if p, err := filepath.Abs(p); err == nil {
					select {
					case opened <- p:
					default:
					}
				}
			}
		}
	}
	ready := make(chan struct{})
	first, stop := single(dir, os.Args[1:], func(args []string) {
		<-ready
		fyne.Do(func() { a.win.Show(); a.win.RequestFocus() })
		open(args)
	})
	if !first {
		return
	}
	defer stop()
	a = New(app.NewWithID("local.npvt-opener"), dir)
	if !onMac {
		open(os.Args[1:])
	}
	a.restoreProxy() // undo anything a crashed session left behind
	a.win.SetOnClosed(a.shutdown)
	a.fyneApp.Lifecycle().SetOnStopped(a.shutdown)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		_ = a.sys.Restore()
		a.mac.Close()
		os.Exit(0)
	}()

	if raw, err := os.ReadFile(filepath.Join(a.dir, savedName)); err == nil {
		a.load(raw, "Last opened file", false)
	}
	a.fyneApp.Lifecycle().SetOnStarted(func() {
		close(ready)
		go func() {
			for path := range opened {
				fyne.Do(func() { a.openPath(path) })
			}
		}()
	})
	a.win.ShowAndRun()
}

func (a *App) build() fyne.CanvasObject {
	// Top panel: the power dial and what is going on.
	a.backdrop = newBackdrop(&a.on)
	a.power = newDial(a.onPower)
	a.state, a.clock = mono("", 17, colText, true), mono("", 12, colMuted, false)
	a.state.Alignment, a.clock.Alignment = fyne.TextAlignCenter, fyne.TextAlignCenter
	a.status = widget.NewLabelWithStyle("Open an .npvt file to begin.", fyne.TextAlignCenter, fyne.TextStyle{})
	a.status.Wrapping = fyne.TextWrapWord
	controls := pad(dialTop, 0, 30, 30, container.New(layout.NewCustomPaddedVBoxLayout(0),
		container.NewCenter(a.power), pad(8, 0, 0, 0, a.state), a.status, a.clock))
	a.menuBtn = newIcon(theme.MoreVerticalIcon(), a.showMenu)
	hero := container.New(heroLayout{}, a.backdrop, controls, container.NewHBox(newIcon(theme.FolderOpenIcon(), a.pickFile), a.menuBtn))

	// List header: the open file, and the button that tests it.
	a.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.title.Truncation = fyne.TextTruncateEllipsis
	a.testBtn = newPill("Test all", fyne.NewSize(92, 32), colLine, colText, a.onTest)
	a.head = pad(4, 6, 8, 12, container.NewBorder(nil, nil, nil, container.NewCenter(a.testBtn), a.title))

	a.list = widget.NewList(func() int { return len(a.view) }, func() fyne.CanvasObject { return newServerCard() }, a.rowUpdate)
	a.list.HideSeparators = true
	a.list.OnSelected = func(id widget.ListItemID) {
		// The selection is ours (a.selected): the list tracks row numbers, which
		// change whenever results re-sort it.
		a.list.Unselect(id)
		if id >= 0 && id < len(a.view) {
			a.pick(a.view[id])
		}
	}

	frame := canvas.NewRectangle(colCard)
	frame.CornerRadius, frame.StrokeWidth, frame.StrokeColor = 14, 1, colLine
	icon := canvas.NewImageFromResource(theme.NewColoredResource(theme.FolderOpenIcon(), theme.ColorNamePrimary))
	icon.FillMode = canvas.ImageFillContain
	icon.SetMinSize(fyne.NewSquareSize(34))
	big, small := canvas.NewText("Drop an .npvt file here", colText), canvas.NewText("or click to choose one", colMuted)
	big.TextSize, big.TextStyle.Bold, big.Alignment = 16, true, fyne.TextAlignCenter
	small.TextSize, small.Alignment = 13, fyne.TextAlignCenter
	a.empty = container.NewVBox(pad(20, 0, 24, 24, newPressable(container.NewStack(frame,
		container.NewCenter(container.NewVBox(icon, big, small))), fyne.NewSize(200, 190), 14, a.pickFile)))

	c := a.win.Canvas()
	c.AddShortcut(&fyne.ShortcutPaste{}, func(fyne.Shortcut) { a.paste() })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyO, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) { a.pickFile() })
	return pad(-4, -4, -4, -4, container.NewBorder(container.New(layout.NewCustomPaddedVBoxLayout(0), hero, a.head),
		nil, nil, nil, container.NewStack(a.list, a.empty)))
}

// pickFile runs the system's file window: on the Mac it belongs to the main
// thread, elsewhere it would block the drawing there.
func (a *App) pickFile() {
	if onMac {
		if p, _ := chooseFile(); p != "" {
			a.openPath(p)
		}
		return
	}
	go func() {
		p, ok := chooseFile()
		fyne.Do(func() {
			if !ok { // this desktop has none
				d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
					if err == nil && r != nil {
						r.Close()
						a.openPath(r.URI().Path())
					}
				}, a.win)
				d.Resize(fyne.NewSize(430, 640))
				d.Show()
			} else if p != "" {
				a.openPath(p)
			}
		})
	}()
}

func (a *App) paste() { a.load([]byte(a.fyneApp.Clipboard().Content()), "Pasted config", true) }

func (a *App) showMenu() {
	item := func(text string, enabled bool, do func()) *fyne.MenuItem {
		i := fyne.NewMenuItem(text, do)
		i.Disabled = !enabled
		return i
	}
	idle := a.task == ""
	whole := item("Cover every app on this Mac", idle, a.toggleWholeMac)
	whole.Checked = a.wholeMac()
	items := []*fyne.MenuItem{
		item("Open .npvt file…", true, a.pickFile),
		item("Paste config from clipboard", true, a.paste),
		fyne.NewMenuItemSeparator(),
		item("Speed test", idle && (a.selected >= 0 || a.connected >= 0), a.onSpeedTest),
		item("Forget this file", idle && a.tunnel == nil && len(a.rows) > 0, a.forget),
	}
	if onMac {
		items = append(items, whole)
	}
	items = append(items, fyne.NewMenuItemSeparator(), item("About", true, a.showAbout))
	menu := widget.NewPopUpMenu(fyne.NewMenu("", items...), a.win.Canvas())
	pos := a.fyneApp.Driver().AbsolutePositionForObject(a.menuBtn)
	menu.ShowAtPosition(fyne.NewPos(a.win.Canvas().Size().Width-menu.MinSize().Width-8, pos.Y+a.menuBtn.Size().Height))
}

func (a *App) showAbout() {
	text := widget.NewLabel("Opens NPV Tunnel .npvt files. Unofficial, and not connected to NPV Tunnel's developers.\n\n" +
		"The person who made the file chose its servers, so only use files from people you trust. " + coverNote())
	text.Wrapping = fyne.TextWrapWord
	link := func(text, raw string) fyne.CanvasObject {
		u, _ := url.Parse(raw)
		return widget.NewHyperlink(text, u)
	}
	d := dialog.NewCustom("About NPVT Opener", "Close", container.NewVBox(text,
		link("Source code (AGPL-3.0)", "https://github.com/pariagh84/npvt-opener"),
		link("File reader: Pantegnos", "https://github.com/FrontierTM/Pantegnos")), a.win)
	d.Resize(fyne.NewSize(380, 340))
	d.Show()
}

func (a *App) pick(i int) {
	a.selected = i
	if a.tunnel == nil && a.task == "" {
		_, title, _ := describe(a.rows[i].Server)
		a.status.SetText("Press the power button to use " + shorten(title, 24) + ".")
	}
	a.list.Refresh()
}

func (a *App) rowUpdate(id widget.ListItemID, obj fyne.CanvasObject) {
	if id < 0 || id >= len(a.view) {
		return
	}
	i, c := a.view[id], obj.(*serverCard)
	r := a.rows[i]
	flag, title, sub := describe(r.Server)
	c.flag.Text = flag
	c.name.SetText(title)
	c.sub.SetText(sub)
	text, level, tone := quality(r.ping, r.verdict)
	c.ping.Text, c.level = text, level
	c.ink = []color.Color{colGreen, colAmber, colRed, colMuted}[tone]
	c.selected, c.connected = i == a.selected, i == a.connected
	if c.connected {
		c.ping.Text, c.ink = "Connected", colGreen
	}
	c.connect.text.Text = "Connect"
	if a.tunnel != nil {
		c.connect.text.Text = "Switch"
	}
	c.connect.onTap = func() { a.switchTo(i) }
	c.Refresh()
}

// sortView orders the list: working servers by speed, then untested, then failed.
func (a *App) sortView() {
	rank := func(r row) int {
		switch {
		case r.ping >= 0:
			return 0
		case r.verdict == model.VerdictUntested:
			return 1
		}
		return 2
	}
	a.view = a.view[:0]
	for i := range a.rows {
		a.view = append(a.view, i)
	}
	sort.SliceStable(a.view, func(i, j int) bool {
		x, y := a.rows[a.view[i]], a.rows[a.view[j]]
		if rank(x) != rank(y) {
			return rank(x) < rank(y)
		}
		return x.ping >= 0 && x.ping < y.ping
	})
	a.list.Refresh()
}

// refresh brings every control in line with the app's state.
func (a *App) refresh() {
	if on := a.tunnel != nil; on != a.on {
		a.on = on
		a.backdrop.Refresh()
	}
	switch {
	case a.task != "":
		a.state.Text, a.state.Color = a.task, colAmber
		a.power.set(dialBusy, true)
	case a.on:
		a.state.Text, a.state.Color = "CONNECTED", colGreen
		a.power.set(dialOn, true)
	default:
		a.state.Text, a.state.Color = "NOT CONNECTED", colText
		a.power.set(dialOff, len(a.rows) > 0)
	}
	a.state.Refresh()
	a.updateClock()
	a.testBtn.text.Text = "Test all"
	if a.cancel != nil {
		a.testBtn.text.Text = "Stop"
	}
	a.testBtn.Refresh()
	a.empty.(*fyne.Container).Hidden = len(a.rows) > 0
	a.head.Hidden = len(a.rows) == 0
	a.empty.Refresh()
	a.head.Refresh()
	a.sortView()
}

// updateClock shows the connected server and for how long it has been up.
func (a *App) updateClock() {
	a.clock.Text = "" // keeps its space, so the dial does not move
	if a.tunnel != nil {
		s := int(time.Since(a.since).Seconds())
		a.clock.Text = fmt.Sprintf("%s · %d:%02d", a.connName, s/60, s%60)
		if s >= 3600 {
			a.clock.Text = fmt.Sprintf("%s · %d:%02d:%02d", a.connName, s/3600, s/60%60, s%60)
		}
	}
	a.clock.Refresh()
}

// begin marks a task as running. cancel may be nil if it cannot be stopped.
func (a *App) begin(task string, cancel context.CancelFunc) {
	a.task, a.cancel = task, cancel
	a.refresh()
}

func (a *App) end() {
	a.task, a.cancel = "", nil
	a.refresh()
}

// --- opening ----------------------------------------------------------------

func (a *App) openPath(path string) {
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
		var raw []byte
		if raw, err = io.ReadAll(io.LimitReader(f, npvt.MaxSize+1)); err == nil {
			a.load(raw, filepath.Base(path), true)
			return
		}
	}
	a.fail(err)
}

func (a *App) load(raw []byte, name string, save bool) {
	if a.tunnel != nil || a.task != "" {
		a.fail(errors.New("disconnect first, then open the other file"))
		return
	}
	f, err := npvt.Open(raw, time.Now())
	if err != nil {
		if save { // not for the file restored at launch, which may have expired
			a.fail(err)
		}
		return
	}
	a.rows = a.rows[:0]
	for _, s := range f.Servers {
		a.rows = append(a.rows, row{Server: s, ping: model.PingUntested})
	}
	a.selected, a.connected = -1, -1
	a.title.SetText(name)
	msg := fmt.Sprintf("%d servers. Press the button to connect.", len(a.rows))
	if len(a.rows) == 1 {
		msg = "1 server. Press the button to connect."
	}
	if f.Unsupported > 0 {
		msg += fmt.Sprintf(" %d more can't be used here (such as SSH).", f.Unsupported)
	}
	a.status.SetText(msg)
	if save {
		// The original encrypted file is kept, never the decoded servers.
		if os.MkdirAll(a.dir, 0o700) == nil {
			_ = os.WriteFile(filepath.Join(a.dir, savedName), raw, 0o600)
		}
	}
	a.refresh()
}

// forget clears the list and deletes the saved copy of the file.
func (a *App) forget() {
	if err := os.Remove(filepath.Join(a.dir, savedName)); err != nil && !os.IsNotExist(err) {
		a.fail(err)
		return
	}
	a.rows, a.selected = nil, -1
	a.status.SetText("Open an .npvt file to begin.")
	a.refresh()
}

func (a *App) fail(err error) {
	msg := []rune(say(err.Error()))
	msg[0] = unicode.ToUpper(msg[0])
	dialog.ShowInformation("Couldn't do that", string(msg)+".", a.win)
}

// --- testing ----------------------------------------------------------------

// onTest is the Test all button, which doubles as Stop.
func (a *App) onTest() {
	if a.cancel != nil {
		a.cancel()
		return
	}
	if a.task != "" {
		return
	}
	a.runTest(0, func(int) {
		working := 0
		for _, r := range a.rows {
			if r.ping >= 0 {
				working++
			}
		}
		a.status.SetText(fmt.Sprintf("%d of %s working.", working, plural(len(a.rows), "server")))
	})
}

// runTest probes the servers, stopping early once want of them work (0 = test
// them all), then calls next with the fastest that passed, or -1. next is not
// called if the user stopped the test.
func (a *App) runTest(want int, next func(best int)) {
	ctx, cancel := context.WithCancel(context.Background())
	a.begin("TESTING", cancel)
	a.status.SetText("Looking for the fastest server…")
	order := append([]int(nil), a.view...) // best known first
	configs := make([][]byte, len(a.rows))
	for i, r := range a.rows {
		configs[i] = r.Config
	}
	done, good, best, enough := 0, 0, -1, false
	go func() {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for range min(testWorkers, len(order)) {
			wg.Go(func() {
				for i := range jobs {
					res := probe(ctx, configs[i], testTimeout)
					cut := ctx.Err() != nil
					fyne.Do(func() {
						if cut && res.Verdict != model.VerdictOK {
							return // interrupted, which says nothing about the server
						}
						a.rows[i].ping, a.rows[i].verdict = res.PingMs, res.Verdict
						done++
						if res.Verdict == model.VerdictOK {
							good++
							if best < 0 || res.PingMs < a.rows[best].ping {
								best = i
							}
							if good == want {
								enough = true
								cancel() // don't wait for dead servers to time out
							}
						}
						part := float32(done) / float32(len(order))
						if want > 0 {
							part = max(part, float32(good)/float32(want))
						}
						a.power.progress(part)
						a.status.SetText(fmt.Sprintf("%d working, %d of %d tested", good, done, len(order)))
						a.sortView()
					})
				}
			})
		}
	feed:
		for _, i := range order {
			select {
			case jobs <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(jobs)
		wg.Wait()
		stopped := ctx.Err() != nil
		cancel()
		fyne.Do(func() {
			a.end()
			if stopped && !enough {
				a.status.SetText("Stopped.")
				return
			}
			next(best)
		})
	}()
}

func (a *App) onSpeedTest() {
	target := a.selected
	if target < 0 {
		target = a.connected
	}
	if a.task != "" || target < 0 {
		return
	}
	srv := a.rows[target].Server
	_, title, _ := describe(srv)
	title = shorten(title, 24)
	a.begin("TESTING SPEED", nil)
	a.status.SetText("Downloading through " + title + "…")
	go func() {
		mbps, _, err := core.MeasureSpeedFull(context.Background(), srv.Config, 10*time.Second)
		fyne.Do(func() {
			a.end()
			if err != nil { // the detail can quote server settings
				a.status.SetText("The speed test failed. " + title + " may be down.")
				return
			}
			a.status.SetText(fmt.Sprintf("%s: %.1f Mbps download", title, mbps))
		})
	}()
}

// --- connecting -------------------------------------------------------------

// onPower disconnects, stops the running task, opens a file, connects to the
// selected server, or finds the best one, whichever applies.
func (a *App) onPower() {
	switch {
	case a.tunnel != nil:
		a.disconnect()
		a.status.SetText("Press the power button to connect.")
	case a.task != "":
		if a.cancel != nil {
			a.cancel()
		}
	case len(a.rows) == 0:
		a.pickFile()
	case len(a.rows) == 1:
		a.retries = 0
		a.connectTo(0)
	case a.selected >= 0:
		a.retries = 0
		a.connectTo(a.selected)
	default:
		a.retries = 4
		a.runTest(3, func(best int) {
			if best < 0 {
				a.status.SetText("No server answered. They may be down, or blocked on this network.")
				return
			}
			a.connectTo(best)
		})
	}
}

// switchTo connects to a server from its button in the list, leaving the current
// one first.
func (a *App) switchTo(target int) {
	if a.task != "" {
		return
	}
	if a.tunnel != nil {
		a.disconnect()
	}
	a.retries = 0 // the user chose this one
	a.connectTo(target)
}

func (a *App) disconnect() {
	a.restoreProxy()
	_ = a.mac.Down()
	core.SetOutside(nil)
	a.tunnel.Close()
	a.tunnel, a.connected = nil, -1
	close(a.stopClock)
	a.refresh()
}

func (a *App) connectTo(target int) {
	srv := a.rows[target].Server
	_, title, _ := describe(srv)
	a.begin("CONNECTING", nil)
	a.status.SetText(shorten(title, 30))
	if a.wholeMac() {
		a.status.SetText(askNote())
	}
	go func() {
		t, err := a.start(srv.Config)
		fyne.Do(func() {
			if err != nil {
				a.end()
				a.status.SetText("Couldn't connect.")
				a.fail(err)
				return
			}
			a.tunnel, a.connected, a.selected = t, target, -1
			a.connName, a.since = shorten(title, 24), time.Now()
			a.runClock()
			a.watchMac(t)
			a.end()
			a.verify(target, t)
		})
	}()
}

func (a *App) runClock() {
	stop := make(chan struct{})
	a.stopClock = stop
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				fyne.Do(a.updateClock)
			}
		}
	}()
}

// verify checks the server answers: a local proxy starts fine even when the
// server behind it is dead. If the app chose the server, it moves on to the next
// one by itself.
func (a *App) verify(target int, t *core.Tunnel) {
	a.status.SetText("Checking the connection…")
	config, auto := a.rows[target].Config, a.retries > 0
	go func() {
		r := probe(context.Background(), config, testTimeout)
		if r.Verdict != model.VerdictOK && !auto {
			r = probe(context.Background(), config, testTimeout) // be sure before warning
		}
		fyne.Do(func() {
			if a.tunnel != t {
				return // already disconnected or switched
			}
			if a.task == "" {
				a.rows[target].ping, a.rows[target].verdict = r.PingMs, r.Verdict
				a.sortView()
			}
			if r.Verdict == model.VerdictOK {
				a.retries = 0
				a.status.SetText(fmt.Sprintf("Working, %d ms", r.PingMs) + a.coverage())
				return
			}
			if next := a.view[0]; a.retries > 0 && a.task == "" && a.rows[next].ping >= 0 {
				a.retries--
				a.disconnect()
				a.connectTo(next)
				return
			}
			a.status.SetText("This server isn't answering. Try another one.")
		})
	}()
}

// newMac covers the whole Mac, for apps that ignore the proxy settings.
func newMac(dir string) *fulltunnel.Tunnel {
	return &fulltunnel.Tunnel{Dir: dir,
		Prompt: "NPVT Opener needs your Mac's password to cover every app. It is asked once, until you quit."}
}

const wholeMacKey = "wholeMac"

func (a *App) wholeMac() bool {
	return !onMac || a.fyneApp.Preferences().BoolWithFallback(wholeMacKey, true)
}

func (a *App) coverage() string {
	if a.wholeMac() {
		return ". Every app is covered."
	}
	return ". Some apps may not be covered."
}

// toggleWholeMac switches between covering every app and only setting the proxy.
func (a *App) toggleWholeMac() {
	a.fyneApp.Preferences().SetBool(wholeMacKey, !a.wholeMac())
	if a.tunnel != nil {
		a.switchTo(a.connected)
	}
}

// watchMac ends the connection if the helper is stopped from outside, so that
// the window never claims protection that is gone.
func (a *App) watchMac(t *core.Tunnel) {
	gone := a.mac.Gone()
	if gone == nil || !a.wholeMac() {
		return
	}
	stop := a.stopClock
	go func() {
		select {
		case <-stop:
		case <-gone:
			fyne.Do(func() {
				if a.tunnel == t {
					a.disconnect()
					a.status.SetText("The helper that covers every app stopped. Connect again.")
				}
			})
		}
	}()
}

// connect starts the local proxy and then sends the Mac's traffic to it: all of
// it through mac, or only that of apps which follow the proxy settings when mac
// is nil.
func connect(config []byte, sys *sysproxy.Manager, mac *fulltunnel.Tunnel) (*core.Tunnel, error) {
	port, err := freePortPair(firstPort)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute) // time to type a password
	defer cancel()
	var way fulltunnel.Route
	if mac != nil {
		if way, err = mac.Route(); err != nil {
			return nil, err
		}
		core.SetOutside(func(cfg map[string]any) { way.Bind(context.Background(), cfg) })
	}
	t, err := core.StartTunnelFull(config, port)
	if err != nil {
		core.SetOutside(nil)
		// The detail can quote server settings, which must stay hidden.
		return nil, errors.New("this server uses settings this app does not support")
	}
	if mac == nil {
		err = sys.Enable(t.SocksPort, t.HTTPPort)
	} else if err = mac.Up(ctx, t.SocksPort, way, nil); err == nil {
		if err = mac.Covers(); err != nil {
			_ = mac.Down()
		}
	}
	if err != nil {
		core.SetOutside(nil)
		t.Close()
		return nil, err
	}
	return t, nil
}

// freePortPair returns the first port p from start upwards where p (SOCKS) and
// p+1 (HTTP) are both free.
func freePortPair(start int) (int, error) {
	free := func(p int) bool {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			return false
		}
		l.Close()
		return true
	}
	for p := start; p < start+200; p += 2 {
		if free(p) && free(p+1) {
			return p, nil
		}
	}
	return 0, fmt.Errorf("no free local ports near %d", start)
}

func (a *App) restoreProxy() {
	if err := a.sys.Restore(); err != nil {
		dialog.ShowInformation("Proxy settings not restored",
			"Turn them off in System Settings > Network > Details > Proxies.", a.win)
	}
}

func (a *App) shutdown() {
	if a.cancel != nil {
		a.cancel()
	}
	_ = a.sys.Restore()
	a.mac.Close()
	if a.tunnel != nil {
		a.tunnel.Close()
		a.tunnel = nil
	}
}
