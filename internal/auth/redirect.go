package auth

import (
	"net/url"
	"strings"
)

// SanitizeNext returns raw when it is a safe relative same-origin path
// (single leading '/', no scheme, host, backslash, or control characters),
// falling back to "/" otherwise. Shared across login, signup, magic-link,
// and OAuth redirects so ?next= can never become an open redirect.
func SanitizeNext(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") {
		return "/"
	}
	if strings.ContainsAny(s, "\\\r\n\t") {
		return "/"
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return s
}
