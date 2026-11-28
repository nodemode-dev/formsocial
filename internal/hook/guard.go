package hook

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type blockedError struct{ reason string }

func (e *blockedError) Error() string { return e.reason }

var nonPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"10.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
		"192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "fc00::/7", "fe80::/10",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func isLocalName(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && a.Unmap().IsLoopback()
}

func checkAddr(a netip.Addr, localName, allowPrivate bool) error {
	a = a.Unmap()
	if nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	switch {
	case !a.IsValid() || a.IsUnspecified() || a.IsMulticast() || (a.Is4() && a.As4()[0] == 0):
		return &blockedError{"the address does not point at a usable server"}
	case a.IsLoopback():
		if localName || allowPrivate {
			return nil
		}
		return &blockedError{"the address name points back at this computer; write localhost if you mean it"}
	case a.IsLinkLocalUnicast():
		if allowPrivate {
			return nil
		}
		return &blockedError{"the address is a link-local one, which hooks may not reach unless private addresses are allowed in settings"}
	}
	for _, p := range nonPublic {
		if p.Contains(a) {
			if allowPrivate {
				return nil
			}
			return &blockedError{"the address is on a private network, which hooks may not reach unless private addresses are allowed in settings"}
		}
	}
	return nil
}

func checkURL(raw string, allowPrivate bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || len(raw) > 2048 {
		return nil, &blockedError{"the address is not a web address"}
	}
	if u.User != nil {
		return nil, &blockedError{"the address must not carry a user name or password"}
	}
	host := u.Hostname()
	local := isLocalName(host)
	switch u.Scheme {
	case "https":
	case "http":
		if !local {
			return nil, &blockedError{"use an https address; plain http is only allowed for localhost"}
		}
	default:
		return nil, &blockedError{"use an https address"}
	}
	if a, err := netip.ParseAddr(host); err == nil {
		if err := checkAddr(a, local, allowPrivate); err != nil {
			return nil, err
		}
	}
	u.Fragment = ""
	return u, nil
}

func newClient(allowPrivate bool) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, &blockedError{"the address name could not be found"}
		}
		local := isLocalName(host)
		var last error = &blockedError{"the address name has no usable server"}
		for _, a := range addrs {
			if err := checkAddr(a, local, allowPrivate); err != nil {
				last = err
				continue
			}
			c, err := d.DialContext(ctx, network, net.JoinHostPort(a.Unmap().String(), port))
			if err == nil {
				return c, nil
			}
			last = err
		}
		return nil, last
	}
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            dial,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           8,
		IdleConnTimeout:        30 * time.Second,
		TLSHandshakeTimeout:    6 * time.Second,
		ResponseHeaderTimeout:  sendTimeout,
		MaxResponseHeaderBytes: 64 << 10,
		DisableKeepAlives:      true,
	}
	return &http.Client{
		Transport:     tr,
		Timeout:       sendTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func reason(err error) string {
	var b *blockedError
	if errors.As(err, &b) {
		return b.reason
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "the server did not answer within 10 seconds"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "the server did not answer within 10 seconds"
	}
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Op == "dial" {
		return "could not connect to the server"
	}
	return "the request failed: " + clip(err.Error(), 200)
}
