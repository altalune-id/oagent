package widget

import (
	"net/mail"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// SECURITY: an origin is stored exactly as a browser sends it, so anything it would send differently is refused, never rewritten.
func checkOrigin(origin string) error {
	refuse := func(r OriginReason) error { return &InvalidOriginError{Origin: origin, Reason: r} }
	scheme, hostport, ok := strings.Cut(origin, "://")
	if !ok || (scheme != "https" && scheme != "http") || len(origin) > MaxOriginLen {
		return refuse(OriginFormat)
	}
	host, addr, ok := parseHostPort(scheme, hostport)
	if !ok {
		return refuse(OriginFormat)
	}
	if scheme == "http" && host != "localhost" && !addr.IsLoopback() {
		return refuse(OriginHTTPSRequired)
	}
	return nil
}

// SECURITY: the one reading of a host and port, for origins and links alike; it takes only what a browser leaves as written.
func parseHostPort(scheme, hostport string) (host string, addr netip.Addr, ok bool) {
	host, rest, v6 := hostport, "", strings.HasPrefix(hostport, "[")
	if v6 {
		end := strings.IndexByte(hostport, ']')
		if end < 0 {
			return "", addr, false
		}
		host, rest = hostport[1:end], hostport[end+1:]
	} else if i := strings.IndexByte(hostport, ':'); i >= 0 {
		host, rest = hostport[:i], hostport[i:]
	}
	if rest != "" && !validPort(scheme, rest) {
		return "", addr, false
	}
	switch {
	case v6:
		a, err := netip.ParseAddr(host)
		if err != nil || !a.Is6() || a.Is4In6() || a.Zone() != "" || a.String() != host {
			return "", addr, false
		}
		addr = a
	case !validHostname(host):
		return "", addr, false
	case endsInNumber(host):
		a, err := netip.ParseAddr(host)
		if err != nil || !a.Is4() || a.String() != host {
			return "", addr, false
		}
		addr = a
	}
	return host, addr, true
}

func validPort(scheme, rest string) bool {
	port, ok := strings.CutPrefix(rest, ":")
	if !ok {
		return false
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != port {
		return false
	}
	return (scheme != "https" || n != 443) && (scheme != "http" || n != 80)
}

func validHostname(host string) bool {
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

// NOTE: a browser rewrites a host ending in a number as IPv4: https://url.spec.whatwg.org/#ends-in-a-number-checker
func endsInNumber(host string) bool {
	last := host[strings.LastIndexByte(host, '.')+1:]
	if hex, ok := strings.CutPrefix(last, "0x"); ok {
		return strings.Trim(hex, "0123456789abcdef") == ""
	}
	return strings.Trim(last, "0123456789") == ""
}

func checkLinks(c Config) error {
	for _, l := range []struct {
		field  LinkField
		value  string
		mailto bool
	}{
		{LinkPrivacy, c.PrivacyURL, false},
		{LinkContact, c.ContactURL, true},
		{LinkSignIn, c.SignInURL, false},
		{LinkLogo, c.LogoURL, false},
	} {
		if l.value != "" && !validLink(l.value, l.mailto) {
			return &InvalidLinkError{Field: l.field}
		}
	}
	return nil
}

// SECURITY: browsers follow these links and pages quote them, so only plain ASCII that cannot close a quote or a tag gets through.
func validLink(raw string, mailto bool) bool {
	unsafe := func(r rune) bool { return r <= ' ' || r >= 0x7f || strings.ContainsRune(`"'<>\()`, r) }
	if len(raw) > MaxLinkLen || strings.ContainsFunc(raw, unsafe) {
		return false
	}
	if address, ok := strings.CutPrefix(raw, "mailto:"); ok {
		a, err := mail.ParseAddress(address)
		return mailto && err == nil && a.Address == address && !strings.ContainsAny(address, "?#%,")
	}
	rest, ok := strings.CutPrefix(raw, "https://")
	if !ok {
		return false
	}
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	if _, _, ok := parseHostPort("https", rest); !ok {
		return false
	}
	_, err := url.Parse(raw)
	return err == nil
}
