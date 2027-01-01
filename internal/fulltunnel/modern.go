package fulltunnel

// Modern rewrites what older apps put into an Xray config and the core no
// longer reads: servers in lists called vnext and servers, and proxySettings.
func Modern(cfg map[string]any) {
	obs, _ := cfg["outbounds"].([]any)
	for _, o := range obs {
		if ob, ok := o.(map[string]any); ok {
			ModernOutbound(ob)
		}
	}
}

// ModernOutbound does the same for one outbound.
func ModernOutbound(ob map[string]any) {
	set, _ := ob["settings"].(map[string]any)
	for _, k := range []string{"vnext", "servers"} {
		l, ok := set[k].([]any)
		if !ok {
			continue
		}
		delete(set, k)
		if len(l) == 0 {
			continue
		}
		server, _ := l[0].(map[string]any)
		for name, v := range server {
			if name != "users" {
				set[name] = v
			}
		}
		if users, _ := server["users"].([]any); len(users) > 0 {
			user, _ := users[0].(map[string]any)
			for name, v := range user {
				if name != "alterId" {
					set[name] = v
				}
			}
		}
	}
	if p, ok := ob["proxySettings"].(map[string]any); ok {
		delete(ob, "proxySettings")
		if tag, _ := p["tag"].(string); tag != "" {
			child(child(ob, "streamSettings"), "sockopt")["dialerProxy"] = tag
		}
	}
}
