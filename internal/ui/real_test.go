package ui

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"npvtopener/internal/fulltunnel"
	"npvtopener/internal/npvt"
	"npvtopener/internal/sysproxy"

	xcore "github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"
)

// TestRealWholeMac opens the sample file and sends the whole Mac through its
// server, which runs here, for a few seconds. REAL is the path of the built
// app's program; macOS asks for the password.
func TestRealWholeMac(t *testing.T) {
	program := os.Getenv("REAL")
	if program == "" {
		t.Skip("needs the administrator password")
	}
	dir, err := os.MkdirTemp(map[bool]string{true: "", false: "/tmp"}[runtime.GOOS == "windows"], "np")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	mac := &fulltunnel.Tunnel{Program: program, Dir: dir,
		Prompt: "This tests NPVT Opener: the whole Mac goes through a test server for a few seconds, then everything is put back."}
	defer mac.Close()
	way, err := mac.Route()
	if err != nil {
		t.Fatal(err)
	}
	// The server's own way out must not go back into the tunnel either.
	var cfg map[string]any
	_ = json.Unmarshal([]byte(`{"log":{"loglevel":"none"},"inbounds":[{"listen":"127.0.0.1","port":28443,"protocol":"vless",
		"settings":{"decryption":"none","clients":[{"id":"11111111-2222-4333-8444-555555555555"}]}}],"outbounds":[{"protocol":"freedom"}]}`), &cfg)
	way.Bind(context.Background(), cfg)
	b, _ := json.Marshal(cfg)
	pb, err := serial.LoadJSONConfig(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	server, err := xcore.New(pb)
	if err == nil {
		err = server.Start()
	}
	if err != nil {
		t.Fatal(err)
	}

	f, err := npvt.Open(sample(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tun, err := connect(f.Servers[0].Config, sysproxy.New(t.TempDir()), mac)
	if err != nil {
		t.Fatal(err)
	}
	get := func(url string) (string, error) {
		c := http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}} // no proxy
		res, err := c.Get(url)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		return string(b), err
	}
	if s, err := get("https://www.cloudflare.com/cdn-cgi/trace"); err != nil || !strings.Contains(s, "loc=") {
		t.Errorf("an ordinary program: %q, %v", s, err)
	}
	if out, err := exec.Command("curl", "-sS", "--noproxy", "*", "-m", "8", "-o", os.DevNull, "-w", "%{http_code}", "https://www.youtube.com/").CombinedOutput(); err != nil || string(out) != "200" {
		t.Errorf("curl: %s, %v", out, err)
	}
	if ips, err := net.LookupHost("www.wikipedia.org"); err != nil || strings.HasPrefix(ips[0], "198.18.") {
		t.Errorf("names are not looked up in the tunnel: %v, %v", ips, err)
	}
	// Without the server nothing may find another way out.
	_ = server.Close()
	if s, err := get("https://1.0.0.1/cdn-cgi/trace"); err == nil {
		t.Errorf("traffic went around the tunnel: %q", s)
	}
	if err := mac.Down(); err != nil {
		t.Error(err)
	}
	tun.Close()
	if r, err := mac.Route(); err != nil || r != way {
		t.Errorf("the route is %+v now, was %+v", r, way)
	}
	if s, err := get("https://www.cloudflare.com/cdn-cgi/trace"); err != nil || !strings.Contains(s, "loc=") {
		t.Errorf("afterwards: %q, %v", s, err)
	}
}
