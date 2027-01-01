// Package npvt opens NPV Tunnel .npvt files so their servers can be connected
// to. File creators expect server details to stay hidden, so callers get a
// display name and an opaque connection config; addresses, ids and passwords
// must not be shown, logged or exported.
package npvt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MaxSize bounds the input; real files are a few KB.
const MaxSize = 8 << 20

const header = "NPVT1"

// Server is one connectable entry.
type Server struct {
	Name     string
	Protocol string // uppercase, e.g. VLESS
	Config   []byte // xray-core config: outbounds only. Never display this.
}

// File is an opened .npvt file.
type File struct {
	Servers     []Server
	Unsupported int // entries with no xray config, e.g. SSH
}

// Open reads the contents of an .npvt file. now is used for expiry checks.
func Open(raw []byte, now time.Time) (*File, error) {
	if len(raw) > MaxSize {
		return nil, errors.New("this file is too large to be an .npvt file")
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	payload, ok := strings.CutPrefix(text, header)
	if !ok {
		return nil, errors.New("this is not an .npvt file (it does not start with NPVT1)")
	}
	parts := strings.Split(payload, ",")
	if len(parts) != 3 {
		return nil, errors.New("this .npvt file is incomplete or damaged")
	}
	var plain [3][]byte
	for i, p := range parts {
		data, err := decodeOne(p)
		if err != nil {
			return nil, errors.New("this .npvt file is incomplete or damaged")
		}
		out, err := decrypt(data)
		if err != nil {
			return nil, errors.New("this .npvt file is incomplete or damaged")
		}
		plain[i] = bytes.TrimSpace(out)
	}

	version, err := strconv.Atoi(string(plain[0]))
	if err != nil {
		return nil, errors.New("this .npvt file is damaged, or uses a format this app does not know")
	}
	if version > 1 {
		return nil, fmt.Errorf("this file uses a newer .npvt format (version %d) that this app cannot open", version)
	}
	var servers, settings any
	if json.Unmarshal(plain[1], &servers) != nil || json.Unmarshal(plain[2], &settings) != nil {
		return nil, errors.New("this .npvt file is damaged, or uses a format this app does not know")
	}
	if err := checkRestrictions(settings, now); err != nil {
		return nil, err
	}

	entries, ok := servers.([]any)
	if !ok {
		entries = []any{servers}
	}
	f := &File{}
	var blocked error
	for _, e := range entries {
		if err := checkRestrictions(e, now); err != nil {
			blocked = err
			continue
		}
		found := findServers(e, "", 0)
		if len(found) == 0 {
			f.Unsupported++
		}
		f.Servers = append(f.Servers, found...)
	}
	if len(f.Servers) == 0 {
		if blocked != nil {
			return nil, blocked
		}
		return nil, errors.New("this file has no servers this app can use (SSH-only files are not supported)")
	}
	for i := range f.Servers {
		if f.Servers[i].Name == "" {
			f.Servers[i].Name = fmt.Sprintf("Server %d", i+1)
		}
	}
	return f, nil
}

// nameKeys are the fields that may hold an entry's label, best first.
var nameKeys = []string{"remarks", "remark", "name", "title"}

// findServers collects the xray configs inside one entry. Some versions store
// the config as an object and some as a JSON string.
func findServers(v any, name string, depth int) []Server {
	if depth > 8 {
		return nil
	}
	switch x := v.(type) {
	case []any:
		var out []Server
		for _, c := range x {
			out = append(out, findServers(c, name, depth+1)...)
		}
		return out
	case map[string]any:
		for _, k := range nameKeys {
			if name != "" {
				break // the entry's own label wins over one inside its config
			}
			if s, ok := x[k].(string); ok && strings.TrimSpace(s) != "" {
				name = strings.TrimSpace(s)
			}
		}
		if _, ok := x["outbounds"]; ok {
			if s, ok := toServer(x, name); ok {
				return []Server{s}
			}
			return nil
		}
		if raw, ok := x["v2rayJson"]; ok {
			if s, isText := raw.(string); isText {
				var inner any
				if json.Unmarshal([]byte(s), &inner) != nil {
					return nil
				}
				raw = inner
			}
			return findServers(raw, name, depth+1)
		}
		var out []Server
		for _, c := range x {
			switch c.(type) {
			case map[string]any, []any:
				out = append(out, findServers(c, name, depth+1)...)
			}
		}
		return out
	}
	return nil
}

// toServer reduces a phone config to what a Mac needs: its outbounds, with the
// proxy first because xray sends unrouted traffic to the first one. Inbounds,
// DNS and routing are dropped; they describe the phone's VPN interface.
func toServer(cfg map[string]any, name string) (Server, bool) {
	obs, _ := cfg["outbounds"].([]any)
	main := -1
	for i, o := range obs {
		ob, _ := o.(map[string]any)
		switch ob["protocol"] {
		case nil, "", "freedom", "direct", "blackhole", "block", "dns", "loopback":
			continue
		}
		if main < 0 || ob["tag"] == "proxy" {
			main = i
		}
	}
	if main < 0 {
		return Server{}, false
	}
	ordered := []any{obs[main]}
	for i, o := range obs {
		if i != main {
			ordered = append(ordered, o) // e.g. a fragment outbound it dials through
		}
	}
	data, err := json.Marshal(map[string]any{
		"log":       map[string]any{"loglevel": "none"},
		"outbounds": ordered,
	})
	if err != nil {
		return Server{}, false
	}
	proto, _ := obs[main].(map[string]any)["protocol"].(string)
	return Server{Name: name, Protocol: strings.ToUpper(proto), Config: data}, true
}
