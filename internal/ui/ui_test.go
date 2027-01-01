package ui

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	xcore "github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"

	"npvtopener/internal/core"
	"npvtopener/internal/model"
	"npvtopener/internal/npvt"
)

func sample(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/sample.npvt")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// startServer runs a VLESS server matching the sample file. Traffic takes an
// extra local hop because xray refuses to send VLESS clients to private
// addresses directly, and the test's web server is one.
func startServer(t *testing.T) {
	t.Helper()
	hop, err := freePortPair(43800)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`{"log":{"loglevel":"none"},"inbounds":[
		{"tag":"v","listen":"127.0.0.1","port":28443,"protocol":"vless","settings":{"decryption":"none","clients":[{"id":"11111111-2222-4333-8444-555555555555"}]}},
		{"tag":"s","listen":"127.0.0.1","port":%d,"protocol":"socks","settings":{}}],
		"outbounds":[{"protocol":"freedom"},{"tag":"hop","protocol":"socks","settings":{"servers":[{"address":"127.0.0.1","port":%d}]}}],
		"routing":{"rules":[{"type":"field","inboundTag":["v"],"outboundTag":"hop"}]}}`, hop, hop)
	pb, err := serial.LoadJSONConfig(strings.NewReader(cfg))
	if err != nil {
		t.Fatal(err)
	}
	inst, err := xcore.New(pb)
	if err != nil {
		t.Fatal(err)
	}
	if err := inst.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { inst.Close() })
}

// Opens a file, starts its tunnel and loads a page through both local proxies.
// The system proxy is not touched.
func TestFileToWorkingTunnel(t *testing.T) {
	startServer(t)
	hits := 0
	body := bytes.Repeat([]byte("x"), 200<<10)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++; w.Write(body) }))
	defer web.Close()

	f, err := npvt.Open(sample(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, scheme := range []string{"socks5", "http"} {
		n, err := getVia(t, f.Servers[0].Config, scheme, web.Listener.Addr().String())
		if err != nil || n < len(body) {
			t.Errorf("%s: got %d bytes, %v", scheme, n, err)
		}
	}
	before := hits
	if _, err := getVia(t, f.Servers[1].Config, "http", web.Listener.Addr().String()); err == nil || hits != before {
		t.Error("the switched-off server must not connect, and nothing may bypass the tunnel")
	}
}

// getVia fetches addr through a tunnel built from config. ProxyURL is used
// directly, so loopback targets go through the proxy too.
func getVia(t *testing.T, config []byte, scheme, addr string) (int, error) {
	t.Helper()
	port, err := freePortPair(firstPort)
	if err != nil {
		t.Fatal(err)
	}
	tun, err := core.StartTunnelFull(config, port)
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	if scheme == "http" {
		port = tun.HTTPPort
	}
	proxy, _ := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, port))
	c := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	resp, err := c.Get("http://" + addr)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err == nil && resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("status %d", resp.StatusCode)
	}
	return len(b), err
}

func TestWindowHidesServerDetails(t *testing.T) {
	a := New(test.NewApp(), t.TempDir())
	defer a.win.Close()
	a.load(sample(t), "sample.npvt", true)
	if len(a.rows) != 2 || !a.head.Visible() {
		t.Fatalf("rows=%d, list header visible=%v", len(a.rows), a.head.Visible())
	}
	var seen []string
	collect(a.win.Canvas().Content(), &seen)
	all := strings.Join(seen, "|")
	if !strings.Contains(all, "Local test server") {
		t.Errorf("server name not shown: %s", all)
	}
	for _, secret := range []string{"127.0.0.1", "28443", "11111111"} {
		if strings.Contains(all, secret) {
			t.Errorf("window shows hidden detail %q", secret)
		}
	}
	saved, err := os.ReadFile(filepath.Join(a.dir, savedName))
	if err != nil || !bytes.Equal(saved, sample(t)) {
		t.Errorf("only the original encrypted file should be saved: %v", err)
	}
}

func TestBadFileKeepsCurrentList(t *testing.T) {
	a := New(test.NewApp(), t.TempDir())
	defer a.win.Close()
	a.load(sample(t), "sample.npvt", true)
	a.load([]byte("not a config"), "x.txt", true)
	if len(a.rows) != 2 || a.win.Canvas().Overlays().Top() == nil {
		t.Errorf("want the old list kept and an error shown; rows=%d", len(a.rows))
	}
}

func collect(o fyne.CanvasObject, out *[]string) {
	switch x := o.(type) {
	case *widget.Label:
		*out = append(*out, x.Text)
	case *canvas.Text:
		*out = append(*out, x.Text)
	case *fyne.Container:
		for _, c := range x.Objects {
			collect(c, out)
		}
	case fyne.Widget:
		for _, c := range test.WidgetRenderer(x).Objects() {
			collect(c, out)
		}
	}
}

// newStubbed opens the sample file in a window whose tunnels and probes are fake.
// pings holds the two servers' answers; a negative one means the server is dead.
func newStubbed(t *testing.T, pings ...int64) (*App, *[]int) {
	t.Helper()
	a := New(test.NewApp(), t.TempDir())
	a.load(sample(t), "friends.npvt", true)
	which := func(config []byte) int {
		for i, r := range a.rows {
			if bytes.Equal(r.Config, config) {
				return i
			}
		}
		return -1
	}
	started := &[]int{}
	a.start = func(c []byte) (*core.Tunnel, error) {
		*started = append(*started, which(c))
		return &core.Tunnel{}, nil
	}
	old := probe
	probe = func(_ context.Context, c []byte, _ time.Duration) model.ProbeResult {
		if ms := pings[which(c)]; ms >= 0 {
			return model.ProbeResult{Verdict: model.VerdictOK, PingMs: ms}
		}
		return model.ProbeResult{Verdict: model.VerdictTimeout, PingMs: model.PingFailed}
	}
	t.Cleanup(func() {
		fyne.DoAndWait(func() {
			if a.tunnel != nil {
				a.disconnect()
			}
		})
		a.win.Close()
		probe = old
	})
	return a, started
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		done := false
		fyne.DoAndWait(func() { done = ok() })
		if done {
			return
		}
	}
	t.Fatal("timed out waiting for " + what)
}

// One press of the power button must end on the fastest server, checked.
func TestPowerConnectsToFastest(t *testing.T) {
	a, started := newStubbed(t, 900, 120)
	fyne.DoAndWait(a.onPower)
	waitFor(t, "a checked connection", func() bool { return a.status.Text == "Working, 120 ms"+a.coverage() })
	if len(*started) != 1 || (*started)[0] != 1 || a.connected != 1 || a.view[0] != 1 || a.state.Text != "CONNECTED" {
		t.Errorf("started %v, connected %d, view %v, state %q", *started, a.connected, a.view, a.state.Text)
	}
	fyne.DoAndWait(a.onPower)
	if a.tunnel != nil || a.connected != -1 || a.state.Text != "NOT CONNECTED" {
		t.Errorf("after disconnecting: %v %d %q", a.tunnel, a.connected, a.state.Text)
	}
}

func TestPowerUsesSelection(t *testing.T) {
	a, started := newStubbed(t, 900, 120)
	fyne.DoAndWait(func() { a.list.Select(0); a.onPower() })
	waitFor(t, "a checked connection", func() bool { return a.status.Text == "Working, 900 ms"+a.coverage() })
	if (*started)[0] != 0 {
		t.Errorf("started %v, want the selected server 0", *started)
	}
}

// If the server the app chose dies right after connecting, it moves on by itself.
// One the user chose is left alone, with a warning.
func TestDeadServer(t *testing.T) {
	a, started := newStubbed(t, -1, 150)
	fyne.DoAndWait(func() {
		a.rows[0].ping, a.rows[1].ping = 50, 100
		a.retries = 4
		a.connectTo(0)
	})
	waitFor(t, "the next server", func() bool { return a.status.Text == "Working, 150 ms"+a.coverage() })
	if len(*started) != 2 || a.connected != 1 {
		t.Errorf("started %v, connected %d", *started, a.connected)
	}
	fyne.DoAndWait(func() { a.switchTo(0) })
	waitFor(t, "the warning", func() bool { return strings.Contains(a.status.Text, "isn't answering") })
	if a.connected != 0 {
		t.Errorf("connected %d, want the user's choice 0", a.connected)
	}
}

// Stopping a test must not connect, nor mark unfinished servers as failed.
func TestStop(t *testing.T) {
	a, started := newStubbed(t, 1, 1)
	probe = func(ctx context.Context, _ []byte, _ time.Duration) model.ProbeResult {
		<-ctx.Done()
		return model.ProbeResult{Verdict: model.VerdictTimeout, PingMs: model.PingFailed}
	}
	fyne.DoAndWait(a.onPower)
	if a.testBtn.text.Text != "Stop" {
		t.Errorf("button says %q", a.testBtn.text.Text)
	}
	fyne.DoAndWait(a.onPower)
	waitFor(t, "the stop", func() bool { return a.task == "" })
	if len(*started) != 0 || a.rows[0].verdict != model.VerdictUntested || a.status.Text != "Stopped." {
		t.Errorf("started %v, verdict %v, status %q", *started, a.rows[0].verdict, a.status.Text)
	}
}

func TestForgetDeletesFile(t *testing.T) {
	a, _ := newStubbed(t, 1, 1)
	a.forget()
	if _, err := os.Stat(filepath.Join(a.dir, savedName)); !os.IsNotExist(err) || len(a.rows) != 0 || !a.empty.Visible() {
		t.Errorf("saved file: %v, rows %d", err, len(a.rows))
	}
}

func TestDescribe(t *testing.T) {
	for _, c := range [][4]string{
		{"🇩🇪 Frankfurt 1", "🇩🇪", "Germany", "VLESS · Frankfurt 1"},
		{"سرور من", "🌐", "سرور من", "VLESS"},
		{"\u3164 ⚡", "🌐", "Unnamed server", "VLESS"},
	} {
		if flag, title, sub := describe(npvt.Server{Name: c[0], Protocol: "VLESS"}); flag != c[1] || title != c[2] || sub != c[3] {
			t.Errorf("describe(%q) = %q, %q, %q", c[0], flag, title, sub)
		}
	}
}

// TestLook draws the main states; NPVT_SHOT names a file prefix to save pictures.
func TestLook(t *testing.T) {
	a := New(test.NewApp(), t.TempDir())
	defer a.win.Close()
	shot := func(name string) {
		out := os.Getenv("NPVT_SHOT")
		if out == "" {
			return
		}
		f, err := os.Create(out + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, a.win.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
	}
	shot("empty")
	a.load(sample(t), "friends.npvt", true)
	a.rows[0].ping, a.rows[0].verdict = 42, model.VerdictOK
	a.rows[1].ping, a.rows[1].verdict = model.PingFailed, model.VerdictTimeout
	a.list.Select(0)
	a.refresh()
	shot("list")
	a.showMenu()
	a.showAbout()
}
