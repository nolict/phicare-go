package proxy

import (
	"fmt"
	"net/url"
	"strings"
)

// SessionBuilder turns a single ghostproxies gateway URL into per-session
// URLs. ghostproxies sticky sessions are selected by appending
// "-session-<id>" to the username, e.g. res-us-session-abc123.
type SessionBuilder struct {
	scheme string
	user   string
	pass   string
	host   string
}

func Parse(rawURL string) (*SessionBuilder, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("parse proxy url: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("proxy url must include scheme and host")
	}
	if u.User == nil {
		return nil, fmt.Errorf("proxy url must include credentials")
	}
	user := u.User.Username()
	// Tolerate input that already carries a session suffix.
	if idx := strings.Index(user, "-session-"); idx >= 0 {
		user = user[:idx]
	}
	pass, _ := u.User.Password()
	return &SessionBuilder{scheme: u.Scheme, user: user, pass: pass, host: u.Host}, nil
}

func (b *SessionBuilder) WithSession(sessionID string) string {
	u := &url.URL{
		Scheme: b.scheme,
		Host:   b.host,
		User:   url.UserPassword(b.user+"-session-"+sessionID, b.pass),
	}
	return u.String()
}

// Mask removes credentials from a proxy URL for logging.
func Mask(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	u.User = url.User("redacted")
	return u.String()
}
