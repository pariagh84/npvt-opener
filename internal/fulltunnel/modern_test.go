package fulltunnel

import (
	"encoding/json"
	"testing"
)

func TestModern(t *testing.T) {
	for old, want := range map[string]string{
		`{"protocol":"vless","settings":{"vnext":[{"address":"a","port":443,"users":[{"id":"u","encryption":"none","flow":"f"}]}]}}`: `{"protocol":"vless","settings":{"address":"a","encryption":"none","flow":"f","id":"u","port":443}}`,
		`{"protocol":"vmess","settings":{"vnext":[{"address":"a","port":1,"users":[{"id":"u","alterId":0,"security":"auto"}]}]}}`:    `{"protocol":"vmess","settings":{"address":"a","id":"u","port":1,"security":"auto"}}`,
		`{"protocol":"trojan","settings":{"servers":[{"address":"a","port":1,"password":"p"}]},"proxySettings":{"tag":"x"}}`:         `{"protocol":"trojan","settings":{"address":"a","password":"p","port":1},"streamSettings":{"sockopt":{"dialerProxy":"x"}}}`,
		`{"protocol":"socks","settings":{"servers":[{"address":"a","port":1,"users":[{"user":"n","pass":"p"}]}]}}`:                   `{"protocol":"socks","settings":{"address":"a","pass":"p","port":1,"user":"n"}}`,
		`{"protocol":"vless","settings":{"address":"a","port":443,"id":"u"},"streamSettings":{"network":"ws"}}`:                      `{"protocol":"vless","settings":{"address":"a","id":"u","port":443},"streamSettings":{"network":"ws"}}`,
		`{"protocol":"freedom"}`: `{"protocol":"freedom"}`,
	} {
		var ob map[string]any
		if err := json.Unmarshal([]byte(old), &ob); err != nil {
			t.Fatal(err)
		}
		Modern(map[string]any{"outbounds": []any{ob}})
		if got, _ := json.Marshal(ob); string(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
