package ui

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"npvtopener/internal/model"
	"npvtopener/internal/npvt"
)

// describe turns a server's label into a flag, a title and a second line. Only
// the name and protocol are used: everything else in the file stays hidden.
func describe(s npvt.Server) (flag, title, sub string) {
	code, rest := splitFlag(strings.Map(visible, s.Name))
	rest = strings.Trim(strings.Join(strings.Fields(rest), " "), " |-_·•:,/\u200c\u200d\ufe0f")
	if !strings.ContainsFunc(rest, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
		rest = "" // only symbols
	}
	flag, title, sub = "🌐", rest, protocolName(s.Protocol)
	if code != "" {
		if region, err := language.ParseRegion(code); err == nil {
			if name := display.English.Regions().Name(region); name != "" {
				flag, title = flagOf(code), name
			}
		}
	}
	if title == "" {
		title = "Unnamed server"
	}
	if rest != "" && rest != title {
		sub += " · " + rest
	}
	return flag, title, sub
}

// visible turns characters that draw nothing into spaces. Joiners stay, because
// Persian text and emoji need them.
func visible(r rune) rune {
	switch {
	case r == '\u200c' || r == '\u200d' || r == '\ufe0f':
		return r
	case r == '\u3164' || r == '\u115f' || r == '\u1160' || r == '\uffa0' || r == '\u2800' || !unicode.IsGraphic(r):
		return ' '
	}
	return r
}

func protocolName(p string) string {
	switch p {
	case "VMESS":
		return "VMess"
	case "TROJAN":
		return "Trojan"
	case "SHADOWSOCKS":
		return "Shadowsocks"
	}
	return p
}

const regionalA = '\U0001F1E6' // flag emoji are two letters from this block

// splitFlag returns the country code of the first flag emoji in s and s with
// every flag removed.
func splitFlag(s string) (code, rest string) {
	var out strings.Builder
	runes := []rune(s)
	letter := func(i int) bool { return i < len(runes) && runes[i] >= regionalA && runes[i] < regionalA+26 }
	for i := 0; i < len(runes); i++ {
		if letter(i) && letter(i+1) {
			if code == "" {
				code = string([]rune{'A' + runes[i] - regionalA, 'A' + runes[i+1] - regionalA})
			}
			i++
			out.WriteByte(' ')
			continue
		}
		out.WriteRune(runes[i])
	}
	return code, out.String()
}

func flagOf(code string) string {
	return string([]rune{regionalA + rune(code[0]-'A'), regionalA + rune(code[1]-'A')})
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// quality describes a test result: a short text, 0 to 4 signal bars and whether
// the text is good (0), middling (1), bad (2) or neutral (3).
func quality(ms int64, v model.Verdict) (text string, bars, tone int) {
	switch {
	case ms >= 0 && ms < 400:
		return fmt.Sprintf("%d ms", ms), 4, 0
	case ms >= 0 && ms < 800:
		return fmt.Sprintf("%d ms", ms), 3, 0
	case ms >= 0 && ms < 2000:
		return fmt.Sprintf("%d ms", ms), 2, 1
	case ms >= 0:
		return fmt.Sprintf("%d ms", ms), 1, 2
	}
	switch v {
	case model.VerdictUntested:
		return "", 0, 3
	case model.VerdictReset, model.VerdictBlockPage:
		return "Blocked", 0, 2
	case model.VerdictThrottled:
		return "Cut off", 0, 2
	case model.VerdictProxyError:
		return "Not supported", 0, 3
	}
	return "No reply", 0, 2
}
