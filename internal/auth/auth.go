// Package auth provides IAM/SSO for the HTTP API.
// AUTH_MODE is fail-closed: the process refuses to start without an explicit
// mode. AUTH_MODE=bypass is allowed only when APP_ENV=development.
// AUTH_MODE=oidc verifies JWT signatures via JWKS (RS256/ES256) plus iss/aud/exp.
package auth

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/EthanShen10086/earnings-sync/internal/redact"
)

type contextKey struct{}

// Mode selects how requests are authenticated.
const (
	ModeBypass = "bypass" // local/dev only: inject a synthetic principal
	ModeBearer = "bearer" // shared static token
	ModeOIDC   = "oidc"   // signed JWT verified against JWKS
)

const envDevelopment = "development"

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
	Mode         string
	DevMode      bool
	DevSubject   string
	DevEmail     string
	DevName      string
	DevRoles     []string
	DevTenant    string
	BearerToken  string
	OIDCIssuer   string
	OIDCClientID string
	OIDCAudience string
	OIDCJWKSURL  string
	Verifier     TokenVerifier
	HTTPClient   *http.Client
}

// LoadConfig reads AUTH_* env vars. Missing AUTH_MODE does not fall back to bypass.
func LoadConfig() Config {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE")))
	roles := splitCSV(env("AUTH_DEV_ROLES", "admin,reader"))
	return Config{
		Mode:         mode,
		DevMode:      isDevelopment(),
		DevSubject:   env("AUTH_DEV_SUBJECT", "dev-user"),
		DevEmail:     env("AUTH_DEV_EMAIL", "dev@localhost"),
		DevName:      env("AUTH_DEV_NAME", "Dev Bypass"),
		DevRoles:     roles,
		DevTenant:    env("AUTH_DEV_TENANT", "local"),
		BearerToken:  os.Getenv("AUTH_BEARER_TOKEN"),
		OIDCIssuer:   strings.TrimSpace(os.Getenv("AUTH_OIDC_ISSUER")),
		OIDCClientID: strings.TrimSpace(os.Getenv("AUTH_OIDC_CLIENT_ID")),
		OIDCAudience: strings.TrimSpace(os.Getenv("AUTH_OIDC_AUDIENCE")),
		OIDCJWKSURL:  strings.TrimSpace(os.Getenv("AUTH_OIDC_JWKS_URL")),
	}
}

func isDevelopment() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	return v == envDevelopment || v == "dev" || v == "local"
}

// Validate enforces fail-closed startup rules.
func (c Config) Validate() error {
	switch c.Mode {
	case ModeBypass:
		if !c.DevMode {
			return fmt.Errorf("AUTH_MODE=bypass requires APP_ENV=development")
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
		return nil
	case "":
		return fmt.Errorf("AUTH_MODE is required (bearer or oidc; bypass only with APP_ENV=development)")
	default:
		return fmt.Errorf("unknown AUTH_MODE %q", c.Mode)
	}
}

// Prepare validates config and, for OIDC, constructs a JWKS verifier and warms keys.
func (c *Config) Prepare(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("auth config is nil")
	}
	if err := c.Validate(); err != nil {
		return err
	}
	if c.Mode != ModeOIDC {
		return nil
	}
	if c.Verifier != nil {
		return nil
	}
	v := &JWKSVerifier{
		Issuer:   c.OIDCIssuer,
		Audience: c.OIDCAudience,
		JWKSURL:  c.OIDCJWKSURL,
		Client:   c.HTTPClient,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	warmCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := v.Warm(warmCtx); err != nil {
		return fmt.Errorf("oidc jwks: %w", err)
	}
	c.Verifier = v
	return nil
}

// Providers lists SSO/IdP options for discovery UIs.
func (c Config) Providers() []map[string]any {
	oidcReady := c.OIDCIssuer != "" && c.OIDCAudience != ""
	return []map[string]any{
		{
			"id":          "dev-bypass",
			"type":        "bypass",
			"enabled":     c.Mode == ModeBypass && c.DevMode,
			"description": "Local synthetic principal; requires APP_ENV=development",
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
			"stub":        false,
			"live_ready":  oidcReady,
			"issuer":      c.OIDCIssuer,
			"client_id":   c.OIDCClientID,
			"audience":    c.OIDCAudience,
			"description": "OIDC: Bearer JWT verified via JWKS (RS256/ES256) with iss/aud/exp",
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
			_, _ = w.Write([]byte(`{"error":"` + jsonSafe(redact.String(err.Error())) + `"}`))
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
		if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(cfg.BearerToken)) != 1 {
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
		if cfg.Verifier == nil {
			return Principal{}, errAuth("oidc verifier not configured")
		}
		claims, err := cfg.Verifier.Verify(r.Context(), tok)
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
			Subject: claims.Sub,
			Email:   email,
			Name:    name,
			Roles:   roles,
			Tenant:  cfg.DevTenant,
			Source:  ModeOIDC,
		}, nil
	case ModeBypass:
		if !cfg.DevMode {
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

type authError string

func (e authError) Error() string { return string(e) }

func errAuth(msg string) error { return authError(msg) }

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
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

func jsonSafe(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `'`)
	return s
}
