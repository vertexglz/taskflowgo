package httpapi

import (
	"net"
	"net/url"
	"strings"
)

// Config describes the network identity of the server. It is used to build
// the Host/Origin allowlist that stops DNS rebinding: a page served from an
// attacker-controlled domain must not be able to talk to the local API even
// when that domain resolves to 127.0.0.1.
type Config struct {
	// BindHost is the host part of the -addr flag. An empty value, 0.0.0.0
	// or :: means the server accepts connections on every local address.
	BindHost string
	// AllowedHosts adds host names that are legal for this deployment, e.g.
	// a LAN name used when the server is bound to a non-loopback address.
	AllowedHosts []string
}

type hostPolicy struct {
	allowed    map[string]struct{}
	allowAnyIP bool
}

func newHostPolicy(cfg Config) hostPolicy {
	p := hostPolicy{allowed: make(map[string]struct{})}
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		p.allowed[host] = struct{}{}
	}
	for _, host := range cfg.AllowedHosts {
		if host = normalizeHost(host); host != "" {
			p.allowed[host] = struct{}{}
		}
	}
	switch bind := normalizeHost(cfg.BindHost); bind {
	case "", "0.0.0.0", "::":
		p.allowAnyIP = true
	default:
		p.allowed[bind] = struct{}{}
	}
	return p
}

// normalizeHost strips an optional port, brackets, an IPv6 zone and a
// trailing dot, then lower-cases the result.
func normalizeHost(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	value = strings.Trim(value, "[]")
	if i := strings.IndexByte(value, '%'); i >= 0 {
		value = value[:i]
	}
	value = strings.ToLower(strings.TrimSuffix(value, "."))
	if value == "" {
		return ""
	}
	return value
}

func (p hostPolicy) allows(rawHost string) bool {
	host := normalizeHost(rawHost)
	if host == "" {
		return false
	}
	if _, ok := p.allowed[host]; ok {
		return true
	}
	return p.allowAnyIP && net.ParseIP(host) != nil
}

// sameEndpoint compares the authority of an Origin header with the request's
// Host header. Browsers send the exact same host:port for same-origin
// requests; anything else is rejected.
func sameEndpoint(originHost, requestHost string) bool {
	trim := func(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), ".") }
	return strings.EqualFold(trim(originHost), trim(requestHost)) && trim(requestHost) != ""
}

// validOrigin accepts only an explicit same-origin authority from the
// allowlist. "null", userinfo, paths and non-HTTP schemes are all rejected.
func (p hostPolicy) validOrigin(header, requestHost string) bool {
	u, err := url.Parse(header)
	if err != nil || u.User != nil || u.Opaque != "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Host == "" {
		return false
	}
	return p.allows(u.Host) && sameEndpoint(u.Host, requestHost)
}
