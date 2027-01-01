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
	"strings"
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
	state   *canvas.Text
	status  *widget.Label
	empty   fyne.CanvasObject
	addBtn  *pressable
	testBtn *textLink
	connBtn *dial
}

// New builds the app, keeping its files in dir.
func New(fa fyne.App, dir string) *App {
	a := &App{fyneApp: fa, dir: dir, sys: sysproxy.New(dir), selected: -1, connected: -1}
	fa.Settings().SetTheme(newLook())
	a.win = fa.NewWindow("NPVT Opener")
	a.win.Resize(fyne.NewSize(430, 760))
	a.win.SetContent(a.build())
	a.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		if len(uris) > 0 {
			a.openPath(uris[0].Path())
		}
	})
	a.status.SetText("Open an .npvt file to begin.")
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
	head := container.NewVBox(
		container.NewCenter(mono("N P V T   O P E N E R", 17, colGreen, true)),
		container.NewCenter(mono("unofficial", 11, colMuted, false)))
	a.addBtn = newIcon(theme.ContentAddIcon(), a.showAdd)
	header := container.NewStack(head, container.NewHBox(layout.NewSpacer(), a.addBtn))

	a.connBtn = newDial(a.onConnect)
	a.state = mono("", 15, colGreen, true)
	a.status = widget.NewLabel("")
	a.status.Wrapping = fyne.TextWrapWord
	statusCard := container.NewStack(newCard(), container.New(layout.NewCustomPaddedLayout(12, 4, 8, 8),
		container.New(layout.NewCustomPaddedVBoxLayout(0),
			container.New(layout.NewCustomPaddedLayout(0, 0, theme.InnerPadding(), 0), a.state), a.status)))

	a.title = widget.NewLabelWithStyle("No file open", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.title.Truncation = fyne.TextTruncateEllipsis
	a.testBtn = newTextLink("Ping all", a.onTest)
	listHead := container.NewBorder(nil, nil, nil, a.testBtn, a.title)

	a.list = widget.NewList(func() int { return len(a.rows) }, func() fyne.CanvasObject { return newServerCard() }, a.rowUpdate)
	a.list.HideSeparators = true
	a.list.OnSelected = func(id widget.ListItemID) { a.selected = id; a.refresh() }
	drop := newPressable(container.NewStack(newCard(), container.NewCenter(container.NewVBox(
		container.NewCenter(mono("Drop an .npvt file here", 14, colText, false)),
		container.NewCenter(mono("or click to choose one", 12, colMuted, false))))), fyne.NewSize(200, 110), a.pickFile)
	a.empty = container.NewVBox(drop)

	top := container.NewVBox(header, container.NewCenter(a.connBtn), statusCard, listHead)
	return container.New(layout.NewCustomPaddedLayout(10, 10, 12, 12),
		container.NewBorder(top, nil, nil, nil, container.NewStack(a.list, a.empty)))
}

func (a *App) pickFile() {
	if p := chooseFile(); p != "" {
		a.openPath(p)
	}
}

func (a *App) paste() { a.load([]byte(a.fyneApp.Clipboard().Content()), "Pasted config", true) }

func (a *App) showAdd() {
	menu := widget.NewPopUpMenu(fyne.NewMenu("",
		fyne.NewMenuItem("Open .npvt file…", a.pickFile),
		fyne.NewMenuItem("Paste from clipboard", a.paste)), a.win.Canvas())
	pos := a.fyneApp.Driver().AbsolutePositionForObject(a.addBtn)
	menu.ShowAtPosition(fyne.NewPos(pos.X+a.addBtn.Size().Width-menu.MinSize().Width, pos.Y+a.addBtn.Size().Height))
}

func (a *App) rowUpdate(id widget.ListItemID, obj fyne.CanvasObject) {
	if id < 0 || id >= len(a.rows) {
		return
	}
	r, c := a.rows[id], obj.(*serverCard)
	c.name.SetText(r.Name)
	c.proto.Text = strings.ToLower(r.Protocol)
	c.ping.Text, c.ping.Color = pingText(r)
	c.card.FillColor, c.card.StrokeColor, c.card.StrokeWidth = colCard, colLine, 1
	if id == a.selected {
		c.card.StrokeColor, c.card.StrokeWidth = colGreen, 2
	}
	if id == a.connected {
		c.card.FillColor = colActive
	}
	c.Refresh()
}

func pingText(r row) (string, color.Color) {
	switch {
	case r.verdict == model.VerdictUntested:
		return "", colMuted
	case r.ping >= 0:
		return fmt.Sprintf("Ping %dms", r.ping), colAmber
	case r.verdict == model.VerdictProxyError:
		return "not supported", colRed
	default:
		return "no reply", colRed
	}
}

// refresh syncs the buttons and placeholders with the state.
func (a *App) refresh() {
	if len(a.rows) == 0 {
		a.empty.Show()
	} else {
		a.empty.Hide()
	}
	a.testBtn.setEnabled(len(a.rows) > 0 && !a.busy && a.tunnel == nil)
	switch {
	case a.tunnel != nil:
		a.state.Text, a.state.Color = "CONNECTED", colGreen
		a.connBtn.set(dialOn, true)
	case a.busy:
		a.state.Text, a.state.Color = "WORKING", colAmber
		a.connBtn.set(dialBusy, false)
	default:
		a.state.Text, a.state.Color = "NOT CONNECTED", colMuted
		a.connBtn.set(dialOff, a.selected >= 0)
	}
	a.state.Refresh()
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
	if len(a.rows) == 1 {
		a.list.Select(0)
	}
	msg := fmt.Sprintf("%d servers. Click Ping all, then press the power button.", len(a.rows))
	if len(a.rows) == 1 {
		msg = "1 server. Press the power button to connect."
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
	a.status.SetText("Testing servers…")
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
				a.status.SetText("Your internet goes through " + srv.Name + ".")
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
