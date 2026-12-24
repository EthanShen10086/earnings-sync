// Package redact removes secrets from logs and error strings.
package redact

import (
	"regexp"
	"strings"
)

const placeholder = "[REDACTED]"

var (
	bearerRe = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-+/=]+`)
	basicRe  = regexp.MustCompile(`(?i)(basic\s+)[A-Za-z0-9._\-+/=]+`)
	cookieRe = regexp.MustCompile(`(?i)((?:set-)?cookie\s*[:=]\s*)([^;\s]+)`)
	kvRe     = regexp.MustCompile(`(?i)\b((?:access[_-]?token|refresh[_-]?token|id[_-]?token|api[_-]?key|client[_-]?secret|webhook[_-]?secret|password|passwd|secret|token|authorization)\b\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;&]+)`)
	hookRe   = regexp.MustCompile(`(?i)(https?://[^\s"]*(?:webhook|hooks|/hook/)[^\s"]*)`)
)

// String redacts cookies, Bearer/Basic credentials, webhook URLs, and common secret keys.
func String(s string) string {
	if s == "" {
		return s
	}
	out := bearerRe.ReplaceAllString(s, "${1}"+placeholder)
	out = basicRe.ReplaceAllString(out, "${1}"+placeholder)
	out = cookieRe.ReplaceAllString(out, "${1}"+placeholder)
	out = kvRe.ReplaceAllString(out, "${1}"+placeholder)
	out = hookRe.ReplaceAllString(out, placeholder)
	return out
}

// Key reports whether a structured-log or map key should be treated as secret.
func Key(k string) bool {
	n := strings.ToLower(strings.TrimSpace(k))
	n = strings.ReplaceAll(n, "-", "_")
	switch n {
	case "authorization", "cookie", "set_cookie", "set-cookie",
		"password", "passwd", "secret", "token", "access_token",
		"refresh_token", "id_token", "api_key", "apikey",
		"client_secret", "webhook", "webhook_url", "webhook_secret",
		"feishu_webhook_url", "feishu_webhook_secret",
		"auth_bearer_token", "bearer":
		return true
	}
	return strings.Contains(n, "password") ||
		strings.Contains(n, "secret") ||
		strings.Contains(n, "token") ||
		strings.Contains(n, "webhook") ||
		strings.HasSuffix(n, "_key")
}

// Map returns a copy of m with secret values replaced.
func Map(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if Key(k) {
			out[k] = placeholder
			continue
		}
		out[k] = String(v)
	}
	return out
}

// Error redacts an error message. Nil stays empty.
func Error(err error) string {
	if err == nil {
		return ""
	}
	return String(err.Error())
}
