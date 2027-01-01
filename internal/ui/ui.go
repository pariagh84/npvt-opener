// Package ui is the NPVT Opener window: open a file, test its servers, connect.
package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"npvtopener/internal/core"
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

	rows      []row
	selected  int
	connected int
	tunnel    *core.Tunnel
	busy      bool
	cancel    context.CancelFunc

	list    *widget.List
	title   *widget.Label
	status  *widget.Label
	empty   fyne.CanvasObject
	testBtn *widget.Button
	connBtn *widget.Button
}

// New builds the app, keeping its files in dir.
func New(fa fyne.App, dir string) *App {
	a := &App{fyneApp: fa, dir: dir, sys: sysproxy.New(dir), selected: -1, connected: -1}
	a.win = fa.NewWindow("NPVT Opener")
	a.win.Resize(fyne.NewSize(480, 600))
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
	a := New(app.NewWithID("local.npvt-opener"), filepath.Join(base, "NPVT Opener"))
	a.restoreProxy() // undo anything a crashed session left behind
	a.win.SetOnClosed(a.shutdown)
	a.fyneApp.Lifecycle().SetOnStopped(a.shutdown)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		_ = a.sys.Restore()
		os.Exit(0)
	}()

	if raw, err := os.ReadFile(filepath.Join(a.dir, savedName)); err == nil {
		a.load(raw, "Last opened file", false)
	}
	a.fyneApp.Lifecycle().SetOnStarted(func() {
		go func() {
			for path := range opened {
				fyne.Do(func() { a.openPath(path) })
			}
		}()
	})
	a.win.ShowAndRun()
}

func (a *App) build() fyne.CanvasObject {
	a.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.title.Truncation = fyne.TextTruncateEllipsis
	openBtn := widget.NewButtonWithIcon("Open file…", theme.FolderOpenIcon(), func() {
		if p := chooseFile(); p != "" {
			a.openPath(p)
		}
	})
	pasteBtn := widget.NewButtonWithIcon("Paste", theme.ContentPasteIcon(), func() {
		a.load([]byte(a.fyneApp.Clipboard().Content()), "Pasted config", true)
	})
	top := container.NewBorder(nil, nil, nil, container.NewHBox(pasteBtn, openBtn), a.title)

	a.list = widget.NewList(func() int { return len(a.rows) }, rowTemplate, a.rowUpdate)
	a.list.OnSelected = func(id widget.ListItemID) { a.selected = id; a.refresh() }
	a.empty = container.NewCenter(widget.NewLabelWithStyle("Drop an .npvt file here\nor click Open file…",
		fyne.TextAlignCenter, fyne.TextStyle{}))

	a.testBtn = widget.NewButton("Test servers", a.onTest)
	a.connBtn = widget.NewButton("Connect", a.onConnect)
	a.connBtn.Importance = widget.HighImportance
	a.status = widget.NewLabel("")
	a.status.Wrapping = fyne.TextWrapWord
	bottom := container.NewVBox(container.NewGridWithColumns(2, a.testBtn, a.connBtn), a.status)
	return container.NewPadded(container.NewBorder(top, bottom, nil, nil, container.NewStack(a.list, a.empty)))
}

func rowTemplate() fyne.CanvasObject {
	name := widget.NewLabel("")
	name.Truncation = fyne.TextTruncateEllipsis
	proto := canvas.NewText("", color.NRGBA{R: 0x8a, G: 0x8a, B: 0x8f, A: 0xff})
	proto.TextSize = 12
	ping := canvas.NewText("", color.Black)
	ping.TextStyle = fyne.TextStyle{Bold: true}
	return container.NewBorder(nil, nil, nil, container.NewHBox(proto, layout.NewSpacer(), ping), name)
}

var (
	green = color.NRGBA{R: 0x1f, G: 0x9d, B: 0x55, A: 0xff}
	red   = color.NRGBA{R: 0xd6, G: 0x45, B: 0x45, A: 0xff}
)

func (a *App) rowUpdate(id widget.ListItemID, obj fyne.CanvasObject) {
	if id < 0 || id >= len(a.rows) {
		return
	}
	r := a.rows[id]
	c := obj.(*fyne.Container)
	name := c.Objects[0].(*widget.Label)
	right := c.Objects[1].(*fyne.Container)
	proto, ping := right.Objects[0].(*canvas.Text), right.Objects[2].(*canvas.Text)

	label := r.Name
	if id == a.connected {
		label = "● " + label
	}
	name.SetText(label)
	proto.Text = r.Protocol
	ping.Text, ping.Color = pingText(r)
	proto.Refresh()
	ping.Refresh()
}

func pingText(r row) (string, color.Color) {
	switch {
	case r.verdict == model.VerdictUntested:
		return "", green
	case r.ping >= 0:
		return fmt.Sprintf("%d ms", r.ping), green
	case r.verdict == model.VerdictProxyError:
		return "not supported", red
	default:
		return "no reply", red
	}
}

// refresh syncs the buttons and placeholders with the state.
func (a *App) refresh() {
	if len(a.rows) == 0 {
		a.empty.Show()
	} else {
		a.empty.Hide()
	}
	enable := func(b *widget.Button, on bool) {
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	enable(a.testBtn, len(a.rows) > 0 && !a.busy && a.tunnel == nil)
	enable(a.connBtn, a.tunnel != nil || (a.selected >= 0 && !a.busy))
	if a.tunnel != nil {
		a.connBtn.SetText("Disconnect")
	} else {
		a.connBtn.SetText("Connect")
	}
	a.list.Refresh()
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
	if a.tunnel != nil || a.busy {
		a.fail(errors.New("disconnect or wait for the test to finish before opening another file"))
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
	a.list.UnselectAll()
	a.title.SetText(name)
	msg := fmt.Sprintf("%d servers. Click Test servers, then pick one and Connect.", len(a.rows))
	if len(a.rows) == 1 {
		msg = "1 server. Select it and click Connect."
	}
	if f.Unsupported > 0 {
		msg += fmt.Sprintf(" %d other entries (such as SSH) are not supported.", f.Unsupported)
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

func (a *App) fail(err error) { dialog.ShowError(err, a.win) }

// --- testing ----------------------------------------------------------------

func (a *App) onTest() {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel, a.busy = cancel, true
	for i := range a.rows {
		a.rows[i].ping, a.rows[i].verdict = model.PingUntested, model.VerdictUntested
	}
	a.refresh()
	a.status.SetText("Testing…")
	configs := make([][]byte, len(a.rows))
	for i, r := range a.rows {
		configs[i] = r.Config
	}
	go func() {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for range min(testWorkers, len(configs)) {
			wg.Go(func() {
				for i := range jobs {
					res := core.ProbeFull(ctx, configs[i], testTimeout)
					fyne.Do(func() {
						a.rows[i].ping, a.rows[i].verdict = res.PingMs, res.Verdict
						a.list.RefreshItem(i)
					})
				}
			})
		}
		for i := range configs {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		cancel()
		fyne.Do(a.testDone)
	}()
}

func (a *App) testDone() {
	a.busy = false
	working, best := 0, -1
	for i, r := range a.rows {
		if r.ping >= 0 {
			working++
			if best < 0 || r.ping < a.rows[best].ping {
				best = i
			}
		}
	}
	if best < 0 {
		a.status.SetText("None of the servers replied. They may be down or blocked on this network.")
	} else {
		a.list.Select(best)
		a.status.SetText(fmt.Sprintf("%d of %d servers work. The fastest is selected.", working, len(a.rows)))
	}
	a.refresh()
}

// --- connecting -------------------------------------------------------------

func (a *App) onConnect() {
	if a.tunnel != nil {
		a.status.SetText("Disconnected.")
		a.restoreProxy() // replaces the status if it fails
		a.tunnel.Close()
		a.tunnel, a.connected = nil, -1
		a.refresh()
		return
	}
	if a.busy || a.selected < 0 {
		return
	}
	target := a.selected
	srv := a.rows[target].Server
	a.busy = true
	a.refresh()
	a.status.SetText("Connecting…")
	go func() {
		t, err := connect(srv.Config, a.sys)
		fyne.Do(func() {
			a.busy = false
			if err != nil {
				a.status.SetText("Could not connect: " + err.Error())
			} else {
				a.tunnel, a.connected = t, target
				a.status.SetText("Connected through " + srv.Name + ".")
			}
			a.refresh()
		})
	}()
}

// connect starts the local proxy and then points macOS at it.
func connect(config []byte, sys *sysproxy.Manager) (*core.Tunnel, error) {
	port, err := freePortPair(firstPort)
	if err != nil {
		return nil, err
	}
	t, err := core.StartTunnelFull(config, port)
	if err != nil {
		// The detail can quote server settings, which must stay hidden.
		return nil, errors.New("this server uses settings this app does not support")
	}
	if err := sys.Enable(t.SocksPort, t.HTTPPort); err != nil {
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
		a.status.SetText("Could not restore your proxy settings. Turn them off in System Settings > Network > Details > Proxies.")
	}
}

func (a *App) shutdown() {
	if a.cancel != nil {
		a.cancel()
	}
	_ = a.sys.Restore()
	if a.tunnel != nil {
		a.tunnel.Close()
		a.tunnel = nil
	}
}
