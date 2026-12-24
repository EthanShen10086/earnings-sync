// Package auth provides IAM/SSO for the HTTP API.
// Production defaults fail closed: AUTH_MODE is required, bypass and unsigned
// tokens need AUTH_ALLOW_INSECURE_DEV=1, and OIDC verifies JWT signatures.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/EthanShen10086/earnings-sync/internal/redact"
)

type contextKey struct{}

// Mode selects how requests are authenticated.
const (
	ModeBypass = "bypass" // local/dev only: inject a synthetic principal
	ModeBearer = "bearer" // shared static token
	ModeOIDC   = "oidc"   // JWT verified via JWKS (RS256/ES256)
)

const insecureDevEnv = "AUTH_ALLOW_INSECURE_DEV"

// Principal is the caller identity attached to the request context.
type Principal struct {
	Subject string   `json:"sub"`
	Email   string   `json:"email,omitempty"`
	Name    string   `json:"name,omitempty"`
	Roles   []string `json:"roles"`
	Tenant  string   `json:"tenant,omitempty"`
	Source  string   `json:"source"` // bypass | bearer | oidc
}

// Config is loaded from environment (see LoadConfig).
type Config struct {
	Mode              string
	AllowInsecureDev  bool
	AllowUnsignedOIDC bool
	DevSubject        string
	DevEmail          string
	DevName           string
	DevRoles          []string
	DevTenant         string
	BearerToken       string
	OIDCIssuer        string
	OIDCClientID      string
	OIDCAudience      string
	OIDCJWKSURL       string
	HTTPClient        *http.Client
	verifier          *oidcVerifier
}

// LoadConfig reads AUTH_* env vars. Missing AUTH_MODE does not fall back to bypass.
func LoadConfig() Config {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE")))
	roles := splitCSV(env("AUTH_DEV_ROLES", "admin,reader"))
	return Config{
		Mode:              mode,
		AllowInsecureDev:  envBool(insecureDevEnv),
		AllowUnsignedOIDC: envBool("AUTH_OIDC_ALLOW_UNSIGNED"),
		DevSubject:        env("AUTH_DEV_SUBJECT", "dev-user"),
		DevEmail:          env("AUTH_DEV_EMAIL", "dev@localhost"),
		DevName:           env("AUTH_DEV_NAME", "Dev Bypass"),
		DevRoles:          roles,
		DevTenant:         env("AUTH_DEV_TENANT", "local"),
		BearerToken:       os.Getenv("AUTH_BEARER_TOKEN"),
		OIDCIssuer:        strings.TrimSpace(os.Getenv("AUTH_OIDC_ISSUER")),
		OIDCClientID:      strings.TrimSpace(os.Getenv("AUTH_OIDC_CLIENT_ID")),
		OIDCAudience:      strings.TrimSpace(os.Getenv("AUTH_OIDC_AUDIENCE")),
		OIDCJWKSURL:       strings.TrimSpace(os.Getenv("AUTH_OIDC_JWKS_URL")),
	}
}

// ValidateStartup refuses insecure defaults unless explicit local development is opted in.
func (c Config) ValidateStartup() error {
	switch c.Mode {
	case ModeBypass:
		if !c.AllowInsecureDev {
			return fmt.Errorf("AUTH_MODE=bypass requires %s=1 (local development only)", insecureDevEnv)
		}
		return nil
	case ModeBearer:
		if strings.TrimSpace(c.BearerToken) == "" {
			return fmt.Errorf("AUTH_MODE=bearer requires AUTH_BEARER_TOKEN")
		}
		return nil
	case ModeOIDC:
		if c.OIDCIssuer == "" {
			return fmt.Errorf("AUTH_MODE=oidc requires AUTH_OIDC_ISSUER")
		}
		if c.OIDCAudience == "" {
			return fmt.Errorf("AUTH_MODE=oidc requires AUTH_OIDC_AUDIENCE")
		}
		if c.AllowUnsignedOIDC && !c.AllowInsecureDev {
			return fmt.Errorf("AUTH_OIDC_ALLOW_UNSIGNED requires %s=1", insecureDevEnv)
		}
		return nil
	case "":
		return fmt.Errorf("AUTH_MODE is required (bearer|oidc); local bypass needs AUTH_MODE=bypass and %s=1", insecureDevEnv)
	default:
		return fmt.Errorf("unsupported AUTH_MODE %q", c.Mode)
	}
}

// Providers lists SSO/IdP options for discovery UIs.
func (c Config) Providers() []map[string]any {
	oidcReady := c.OIDCIssuer != "" && c.OIDCAudience != ""
	return []map[string]any{
		{
			"id":          "dev-bypass",
			"type":        "bypass",
			"enabled":     c.Mode == ModeBypass && c.AllowInsecureDev,
			"description": "Local synthetic principal; requires AUTH_ALLOW_INSECURE_DEV=1",
		},
		{
			"id":          "static-bearer",
			"type":        "bearer",
			"enabled":     c.Mode == ModeBearer,
			"description": "Authorization: Bearer <AUTH_BEARER_TOKEN>",
		},
		{
			"id":          "oidc",
			"type":        "oidc",
			"enabled":     c.Mode == ModeOIDC,
			"ready":       oidcReady,
			"stub":        c.AllowUnsignedOIDC && c.AllowInsecureDev,
			"live_ready":  oidcReady && !c.AllowUnsignedOIDC,
			"issuer":      c.OIDCIssuer,
			"client_id":   c.OIDCClientID,
			"audience":    c.OIDCAudience,
			"jwks_url":    c.OIDCJWKSURL,
			"description": "OIDC Bearer JWT verified with JWKS (RS256/ES256) plus iss/aud/exp",
		},
	}
}

// Middleware authenticates requests and stores Principal in context.
// Public paths (health, metrics, OPTIONS, auth discovery) skip auth.
func Middleware(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if skipAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		p, err := Authenticate(cfg, r)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("WWW-Authenticate", challenge(cfg))
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": redact.Error(err)})
			return
		}
		ctx := context.WithValue(r.Context(), contextKey{}, p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Authenticate resolves a Principal for the request.
func Authenticate(cfg Config, r *http.Request) (Principal, error) {
	switch cfg.Mode {
	case ModeBearer:
		tok := bearerToken(r)
		if cfg.BearerToken == "" {
			return Principal{}, errAuth("AUTH_BEARER_TOKEN not configured")
		}
		if tok == "" || !tokenEqual(tok, cfg.BearerToken) {
			return Principal{}, errAuth("invalid or missing bearer token")
		}
		return Principal{
			Subject: cfg.DevSubject,
			Email:   cfg.DevEmail,
			Name:    cfg.DevName,
			Roles:   append([]string(nil), cfg.DevRoles...),
			Tenant:  cfg.DevTenant,
			Source:  ModeBearer,
		}, nil
	case ModeOIDC:
		tok := bearerToken(r)
		if tok == "" {
			return Principal{}, errAuth("oidc mode requires Authorization: Bearer <jwt>")
		}
		claims, err := cfg.verifyOIDC(r.Context(), tok)
		if err != nil {
			return Principal{}, err
		}
		roles := claims.Roles
		if len(roles) == 0 {
			roles = append([]string(nil), cfg.DevRoles...)
		}
		email := claims.Email
		if email == "" {
			email = cfg.DevEmail
		}
		name := claims.Name
		if name == "" {
			name = cfg.DevName
		}
		return Principal{
			Subject: claims.Subject,
			Email:   email,
			Name:    name,
			Roles:   roles,
			Tenant:  cfg.DevTenant,
			Source:  ModeOIDC,
		}, nil
	case ModeBypass:
		if !cfg.AllowInsecureDev {
			return Principal{}, errAuth("bypass auth is disabled")
		}
		return Principal{
			Subject: cfg.DevSubject,
			Email:   cfg.DevEmail,
			Name:    cfg.DevName,
			Roles:   append([]string(nil), cfg.DevRoles...),
			Tenant:  cfg.DevTenant,
			Source:  ModeBypass,
		}, nil
	default:
		return Principal{}, errAuth("authentication is not configured")
	}
}

// FromContext returns the authenticated principal, if any.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(contextKey{}).(Principal)
	return p, ok
}

func skipAuth(r *http.Request) bool {
	if r.Method == http.MethodOptions {
		return true
	}
	switch r.URL.Path {
	case "/healthz", "/livez", "/readyz", "/metrics", "/v1/meta", "/v1/auth/providers":
		return true
	}
	return false
}

func challenge(cfg Config) string {
	switch cfg.Mode {
	case ModeBearer, ModeOIDC:
		return `Bearer realm="earnings-sync"`
	default:
		return `Bearer realm="earnings-sync"`
	}
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	const p = "Bearer "
	if len(h) < len(p) || !strings.EqualFold(h[:len(p)], p) {
		return ""
	}
	return strings.TrimSpace(h[len(p):])
}

func tokenEqual(got, want string) bool {
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

type authError string

func (e authError) Error() string { return string(e) }

func errAuth(msg string) error { return authError(msg) }

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func envBool(k string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"reader"}
	}
	return out
}
