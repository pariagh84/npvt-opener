package ui

import (
	"bytes"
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
	if len(a.rows) != 2 || a.testBtn.Disabled() || !a.connBtn.Disabled() {
		t.Fatalf("rows=%d test disabled=%v connect disabled=%v", len(a.rows), a.testBtn.Disabled(), a.connBtn.Disabled())
	}
	a.list.Select(0)
	if a.connBtn.Disabled() {
		t.Error("Connect should be enabled once a server is selected")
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

// TestLook draws every state; NPVT_SHOT names a file prefix to save pictures.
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
	a.win.Resize(fyne.NewSize(430, 760))
	shot("empty")
	a.load(sample(t), "friends.npvt", true)
	a.rows[0].ping, a.rows[0].verdict = 42, 1
	a.rows[1].ping, a.rows[1].verdict = -1, 3
	a.list.Select(0)
	a.busy = true
	a.refresh()
	if !a.connBtn.Disabled() || !a.testBtn.Disabled() {
		t.Error("both buttons must be off while busy")
	}
	a.busy = false
	a.tunnel, a.connected = &core.Tunnel{}, 0
	a.status.SetText("Your internet goes through Local test server.")
	a.refresh()
	shot("on")
	if a.connBtn.Disabled() || a.state.Text != "CONNECTED" {
		t.Errorf("state %q, button disabled=%v", a.state.Text, a.connBtn.Disabled())
	}
	a.tunnel = nil
	a.showAdd()
}
