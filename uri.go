package m3u8

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var percent = regexp.MustCompile(`%([0-9A-Fa-f]{2})?`)

// isAbsoluteURI reports whether s starts with a scheme (RFC 3986, Section 3.1).
func isAbsoluteURI(s string) bool {
	scheme, _, found := strings.Cut(s, ":")
	return found && scheme != "" && isLetter(scheme[0]) && allBytes(scheme, func(c byte) bool {
		return isLetter(c) || isDigit(c) || c == '+' || c == '.' || c == '-'
	})
}

// checkURI checks a URI line.
func checkURI(s string, vars variables) error {
	switch {
	case s == "":
		return errors.New("URI is empty")
	case s[0] == '#':
		return fmt.Errorf("URI %q starts with #", s)
	case strings.IndexByte(s, ' ') >= 0 || strings.IndexByte(s, '\t') >= 0:
		return fmt.Errorf("URI %q contains whitespace", s)
	}
	return vars.check(s)
}

// sameResource reports whether two URIs of a playlist can be the same resource.
// The URI of the playlist and the values of variables are not known, so it is
// false only if the resources are different, except for the limits below.
//
// ponytail: URIs with a variable, or that url.Parse refuses, always count as the
// same. Two spellings of an IPv6 address, and a %2F before a dot segment, count as
// different. Write a full RFC 3986 comparison if playlists need these.
func sameResource(a, b string) bool {
	if a == b || hasVariable(a) || hasVariable(b) {
		return true
	}
	u, err := url.Parse(escapePercent(a))
	v, err2 := url.Parse(escapePercent(b))
	if err != nil || err2 != nil {
		return true
	}
	differ := func(x, y string) bool { return x != "" && y != "" && !strings.EqualFold(x, y) }
	if differ(u.Scheme, v.Scheme) || differ(u.Hostname(), v.Hostname()) || differ(port(u), port(v)) ||
		u.Opaque != v.Opaque || decodeQuery(u) != decodeQuery(v) {
		return false
	}
	noPath := func(u *url.URL) bool { return u.Host == "" && u.Path == "" }
	if noPath(u) || noPath(v) {
		return true // uses the path of the playlist
	}
	p, q := resolvePath(u), resolvePath(v)
	fromRoot := func(u *url.URL) bool { return u.Host != "" || strings.HasPrefix(u.Path, "/") }
	leaves := func(u *url.URL) bool { return !fromRoot(u) && strings.HasPrefix(path.Clean(u.Path)+"/", "../") }
	if fromRoot(u) == fromRoot(v) && !leaves(u) && !leaves(v) {
		return p == q
	}
	// The directory of the playlist decides, but it cannot change the last part.
	return p[strings.LastIndex(p, "/"):] == q[strings.LastIndex(q, "/"):]
}

// escapePercent escapes each % that does not start an escape, because url.Parse
// refuses it.
func escapePercent(s string) string {
	return percent.ReplaceAllStringFunc(s, func(m string) string {
		if m == "%" {
			return "%25"
		}
		return m
	})
}

// port returns an empty string if the port is not known.
func port(u *url.URL) string {
	switch {
	case u.Port() != "":
		return strings.TrimLeft(u.Port(), "0")
	case u.Host == "":
		return ""
	case u.Scheme == "http":
		return "80"
	case u.Scheme == "https":
		return "443"
	}
	return ""
}

// resolvePath decodes the path and removes its dot segments. Section 4.1 uses
// RFC 3986 to resolve URIs.
func resolvePath(u *url.URL) string {
	root := &url.URL{Path: "/"}
	return root.ResolveReference(&url.URL{Path: "/" + strings.TrimPrefix(u.Path, "/")}).Path
}

func decodeQuery(u *url.URL) string {
	if q, err := url.PathUnescape(u.RawQuery); err == nil {
		return q
	}
	return u.RawQuery
}
