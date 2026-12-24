// Package redact scrubs secrets from logs, errors, and diagnostic strings.
package redact

import (
	"net/http"
	"regexp"
	"strings"
)

const placeholder = "[REDACTED]"

var (
	bearerRe = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-+=/]{8,}`)
	basicRe  = regexp.MustCompile(`(?i)(basic\s+)[A-Za-z0-9._\-+=/]{8,}`)
	cookieRe = regexp.MustCompile(`(?i)((?:cookie|set-cookie)\s*[:=]\s*)[^\s;]+`)
	// Query / JSON / env-style secret assignments.
	kvRe = regexp.MustCompile(`(?i)((?:access[_-]?token|refresh[_-]?token|id[_-]?token|api[_-]?key|client[_-]?secret|webhook[_-]?secret|password|passwd|secret|token|authorization|auth)["']?\s*[:=]\s*["']?)([^"'&\s,;}{]+)`)
	// Feishu / Slack / generic webhook URLs.
	webhookRe = regexp.MustCompile(`(?i)https?://[^\s"'<>]*(?:webhook|hooks\.slack\.com|open\.feishu\.cn|open\.larksuite\.com)[^\s"'<>]*`)
)

var sensitiveHeader = map[string]struct{}{
	"authorization":       {},
	"cookie":              {},
	"set-cookie":          {},
	"proxy-authorization": {},
	"x-api-key":           {},
	"x-auth-token":        {},
	"x-webhook-secret":    {},
}

var sensitiveKey = []string{
	"password", "passwd", "secret", "token", "authorization",
	"cookie", "api_key", "apikey", "webhook", "credential",
}

// String redacts secrets in free-form text (logs, errors, panic values).
func String(s string) string {
	if s == "" {
		return s
	}
	out := bearerRe.ReplaceAllString(s, "${1}"+placeholder)
	out = basicRe.ReplaceAllString(out, "${1}"+placeholder)
	out = cookieRe.ReplaceAllString(out, "${1}"+placeholder)
	out = webhookRe.ReplaceAllString(out, placeholder)
	out = kvRe.ReplaceAllString(out, "${1}"+placeholder)
	return out
}

// Header returns a copy of h with sensitive values replaced.
func Header(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	out := make(http.Header, len(h))
	for k, vals := range h {
		if _, ok := sensitiveHeader[strings.ToLower(k)]; ok {
			out[k] = []string{placeholder}
			continue
		}
		copied := make([]string, len(vals))
		for i, v := range vals {
			copied[i] = String(v)
		}
		out[k] = copied
	}
	return out
}

// Key reports whether a field name should be treated as secret.
func Key(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.ReplaceAll(n, "-", "_")
	for _, s := range sensitiveKey {
		if n == s || strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// Value redacts v when key looks sensitive; otherwise redacts String forms.
func Value(key string, v any) any {
	if Key(key) {
		return placeholder
	}
	switch t := v.(type) {
	case string:
		return String(t)
	case error:
		if t == nil {
			return t
		}
		return String(t.Error())
	default:
		return v
	}
}

// Placeholder is the replacement token used in redacted output.
func Placeholder() string { return placeholder }
