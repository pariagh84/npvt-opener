package npvt

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// build makes an .npvt file from our own data. The container uses a counter
// mode cipher, so the same operation writes and reads it.
func build(t *testing.T, version, servers, settings string) []byte {
	t.Helper()
	var parts []string
	for i, s := range []string{version, servers, settings} {
		nonce := [16]byte{1, 2, 3, byte(i), 15: 250} // also exercises counter carry
		data := append(nonce[:], ctrCrypt(nonce, []byte(s))...)
		parts = append(parts, base64.StdEncoding.EncodeToString(data))
	}
	return []byte("NPVT1\n" + strings.Join(parts, ",") + "\n")
}

const vless = `{"remarks":"Inner","inbounds":[{"port":1}],"dns":{"servers":["1.1.1.1"]},"routing":{"rules":[{"domain":["geosite:ir"]}]},
"outbounds":[{"tag":"direct","protocol":"freedom"},{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"127.0.0.1","port":28443,"users":[{"id":"11111111-2222-4333-8444-555555555555","encryption":"none"}]}]},"streamSettings":{"network":"tcp"}},{"tag":"fragment","protocol":"freedom"}]}`

func asText(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestOpen(t *testing.T) {
	servers := `[{"name":"Home","v2rayJson":` + asText(vless) + `},
		{"remarks":"Object form","v2rayJson":` + vless + `},
		{"name":"Only SSH","sshConfig":{"host":"x","password":"pw"}}]`
	f, err := Open(build(t, "1", servers, `{"expireDate":0,"hwid":"","locked":true}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Servers) != 2 || f.Unsupported != 1 {
		t.Fatalf("servers=%d unsupported=%d", len(f.Servers), f.Unsupported)
	}
	s := f.Servers[0]
	if s.Name != "Home" || f.Servers[1].Name != "Object form" {
		t.Errorf("names = %q, %q", s.Name, f.Servers[1].Name)
	}
	if s.Protocol != "VLESS" {
		t.Errorf("protocol = %q", s.Protocol)
	}
	var cfg map[string]any
	if err := json.Unmarshal(s.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"inbounds", "dns", "routing"} {
		if _, ok := cfg[k]; ok {
			t.Errorf("%s should be dropped", k)
		}
	}
	obs := cfg["outbounds"].([]any)
	if len(obs) != 3 || obs[0].(map[string]any)["tag"] != "proxy" {
		t.Errorf("proxy must come first and the rest be kept: %v", len(obs))
	}
}

func TestUnicodeNameAndFallback(t *testing.T) {
	noName := strings.Replace(vless, `"remarks":"Inner",`, "", 1)
	f, err := Open(build(t, "1", `[{"remarks":"سرور آلمان 🇩🇪","v2rayJson":`+noName+`},{"v2rayJson":`+noName+`}]`, `{}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if f.Servers[0].Name != "سرور آلمان 🇩🇪" || f.Servers[1].Name != "Server 2" {
		t.Errorf("names = %q, %q", f.Servers[0].Name, f.Servers[1].Name)
	}
}

func TestRestrictions(t *testing.T) {
	ok := `[{"v2rayJson":` + vless + `}]`
	tests := []struct {
		name, servers, settings string
		want                    error
	}{
		{"no limits", ok, `{}`, nil},
		{"expired ms", ok, `{"expireDate":1700000000000}`, ErrExpired},
		{"expired seconds as text", ok, `{"expiry":"1700000000"}`, ErrExpired},
		{"expired date", ok, `{"expiresAt":"2026-12-30"}`, ErrExpired},
		{"valid until later", ok, `{"expiresAt":"2027-03-01"}`, nil},
		{"unreadable expiry fails closed", ok, `{"expireDate":"1405/10/11"}`, ErrExpiry},
		{"expiry switch off", ok, `{"hasExpiry":false}`, nil},
		{"nested device lock", ok, `{"security":{"hwid":"abc"}}`, ErrDevice},
		{"password", ok, `{"configPassword":"abc"}`, ErrPassword},
		{"limit on the entry", `[{"expireDate":1700000000000,"v2rayJson":` + vless + `}]`, `{}`, ErrExpired},
	}
	for _, tt := range tests {
		_, err := Open(build(t, "1", tt.servers, tt.settings), now)
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

// A trojan password is a server credential, not a file restriction.
func TestServerPasswordIsNotALock(t *testing.T) {
	cfg := `{"outbounds":[{"protocol":"trojan","settings":{"servers":[{"address":"a","port":1,"password":"p"}]}}]}`
	if _, err := Open(build(t, "1", `[{"v2rayJson":`+cfg+`}]`, `{}`), now); err != nil {
		t.Fatal(err)
	}
}

func TestBadFiles(t *testing.T) {
	good := string(build(t, "1", `[{"v2rayJson":`+vless+`}]`, `{}`))
	tests := map[string]string{
		"empty":       "",
		"other file":  "vless://abc",
		"two parts":   good[:strings.LastIndex(good, ",")],
		"garbage":     "NPVT1 !!!,???,***",
		"scrambled":   "NPVT1 " + strings.Repeat("QUJDREVGR0hJSktMTU5PUFFSU1RVVldY,", 2) + "QUJDREVGR0hJSktMTU5PUFFSU1RVVldY",
		"new version": string(build(t, "2", `[]`, `{}`)),
		"no servers":  string(build(t, "1", `[]`, `{}`)),
		"null":        string(build(t, "1", `null`, `null`)),
	}
	for name, in := range tests {
		f, err := Open([]byte(in), now)
		if err == nil {
			t.Errorf("%s: opened %+v, want an error", name, f)
		} else if strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("%s: error leaks server details: %v", name, err)
		}
	}
}

// TestWriteSample writes a file for trying the app by hand. It points at a
// server on this computer. Usage: NPVT_SAMPLE=/path/out.npvt go test -run WriteSample
func TestWriteSample(t *testing.T) {
	out := os.Getenv("NPVT_SAMPLE")
	if out == "" {
		t.Skip("NPVT_SAMPLE not set")
	}
	dead := strings.Replace(vless, "28443", "28499", 1)
	data := build(t, "1", `[{"remarks":"Local test server","v2rayJson":`+asText(vless)+`},{"remarks":"Switched-off server","v2rayJson":`+dead+`}]`, `{}`)
	if err := os.WriteFile(out, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
