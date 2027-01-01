package npvt

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	ErrExpired  = errors.New("this config has expired. Ask whoever sent it for a new one")
	ErrPassword = errors.New("this config is password-protected, which this app does not support. Open it in NPV Tunnel")
	ErrDevice   = errors.New("this config is locked to a particular device. Open it in NPV Tunnel on that device")
	ErrExpiry   = errors.New("this config has an expiry date this app cannot read, so it was not opened")
)

// checkRestrictions looks for limits the file's creator set. The field names
// are not documented, so it matches on key words and refuses when unsure. It
// does not look inside the xray config itself, where "password" is an ordinary
// server credential.
func checkRestrictions(v any, now time.Time) error {
	switch x := v.(type) {
	case []any:
		for _, c := range x {
			if err := checkRestrictions(c, now); err != nil {
				return err
			}
		}
	case map[string]any:
		if _, ok := x["outbounds"]; ok {
			return nil
		}
		for k, c := range x {
			if err := checkField(strings.ToLower(k), c, now); err != nil {
				return err
			}
			if k == "v2rayJson" || isServerBlock(strings.ToLower(k)) {
				continue
			}
			if err := checkRestrictions(c, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// isServerBlock reports keys whose contents are connection credentials.
func isServerBlock(key string) bool {
	return strings.Contains(key, "ssh") || strings.Contains(key, "proxy") || strings.Contains(key, "dnstt")
}

func checkField(key string, v any, now time.Time) error {
	if !isSet(v) {
		return nil
	}
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(key, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("expir", "expdate", "validuntil"):
		if b, ok := v.(bool); ok {
			_ = b // a switch such as "showExpiry"; the date is in its own field
			return nil
		}
		t, ok := parseTime(v)
		if !ok {
			return ErrExpiry
		}
		if !now.Before(t) {
			return ErrExpired
		}
	case has("hwid", "deviceid", "devicelock", "lockdevice", "androidid"):
		return ErrDevice
	case has("configpassword", "filepassword", "lockpassword", "passphrase", "passwordprotect", "needpassword"):
		return ErrPassword
	}
	return nil
}

// isSet reports whether a field holds anything beyond its "off" value.
func isSet(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x > 0 // 0 and -1 both mean "no limit"
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s != "" && s != "0" && s != "-1" && s != "null" && s != "false" && s != "none" && s != "never"
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

func parseTime(v any) (time.Time, bool) {
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", "2006/01/02"} {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				if !strings.Contains(layout, "15") {
					t = t.AddDate(0, 0, 1) // a bare date is valid through that day
				}
				return t, t.Year() >= 2015 // reject e.g. Persian-calendar years
			}
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return time.Time{}, false
		}
		v = n
	}
	n, ok := v.(float64)
	if !ok || math.IsNaN(n) {
		return time.Time{}, false
	}
	switch {
	case n > 1e12 && n < 1e14: // milliseconds
		return time.UnixMilli(int64(n)), true
	case n > 1e9 && n < 1e11: // seconds
		return time.Unix(int64(n), 0), true
	}
	return time.Time{}, false
}
