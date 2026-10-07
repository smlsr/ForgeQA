package main

import (
	"net"
	"strings"
)

// allowList is the set of hosts a sandbox may reach: exact names, or
// `*.suffix` for any subdomain of suffix (the apex itself needs its own entry).
type allowList struct {
	exact  map[string]struct{}
	suffix []string
}

// parseAllowList reads a comma- or whitespace-separated list of hosts.
func parseAllowList(csv string) allowList {
	a := allowList{exact: map[string]struct{}{}}
	for _, raw := range strings.FieldsFunc(csv, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		h := normalizeHost(raw)
		switch {
		case h == "":
		case strings.HasPrefix(h, "*."):
			if s := h[1:]; len(s) > 1 {
				a.suffix = append(a.suffix, s)
			}
		default:
			a.exact[h] = struct{}{}
		}
	}
	return a
}

// allows reports whether host (with or without a port) is on the list.
func (a allowList) allows(host string) bool {
	h := hostOnly(host)
	if h == "" {
		return false
	}
	if _, ok := a.exact[h]; ok {
		return true
	}
	for _, s := range a.suffix {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

func hostOnly(hostport string) string {
	h := hostport
	if sh, _, err := net.SplitHostPort(hostport); err == nil {
		h = sh
	}
	return normalizeHost(h)
}

func normalizeHost(h string) string {
	h = strings.TrimSpace(strings.ToLower(h))
	h = strings.TrimSuffix(h, ".")
	return strings.Trim(h, "[]")
}
