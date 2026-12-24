package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBypassInjectsPrincipalInDev(t *testing.T) {
	cfg := Config{Mode: ModeBypass, DevMode: true, DevSubject: "u1", DevRoles: []string{"reader"}, DevTenant: "t"}
	var got Principal
	h := Middleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := FromContext(r.Context())
		if !ok {
			t.Fatal("missing principal")
		}
		got = p
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	if got.Subject != "u1" || got.Source != ModeBypass {
		t.Fatalf("got %+v", got)
	}
}

func TestBypassRejectedOutsideDev(t *testing.T) {
	cfg := Config{Mode: ModeBypass, DevMode: false, DevSubject: "u1"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validate error")
	}
	_, err := Authenticate(cfg, httptest.NewRequest(http.MethodGet, "/v1/facts", nil))
	if err == nil {
		t.Fatal("expected authenticate error")
	}
}

func TestLoadConfigDoesNotDefaultToBypass(t *testing.T) {
	t.Setenv("AUTH_MODE", "")
	t.Setenv("APP_ENV", "")
	cfg := LoadConfig()
	if cfg.Mode == ModeBypass {
		t.Fatalf("AUTH_MODE defaulted to bypass: %+v", cfg)
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("empty AUTH_MODE must fail closed")
	}
}

func TestValidateBypassRequiresDevelopment(t *testing.T) {
	t.Setenv("AUTH_MODE", "bypass")
	t.Setenv("APP_ENV", "production")
	cfg := LoadConfig()
	if err := cfg.Validate(); err == nil {
		t.Fatal("bypass in production must fail")
	}
	t.Setenv("APP_ENV", "development")
	cfg = LoadConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestBearerRejectsMissingToken(t *testing.T) {
	cfg := Config{Mode: ModeBearer, BearerToken: "secret"}
	h := Middleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestBearerAcceptsToken(t *testing.T) {
	cfg := Config{Mode: ModeBearer, BearerToken: "secret", DevSubject: "tok-user", DevRoles: []string{"admin"}}
	h := Middleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := FromContext(r.Context())
		if p.Subject != "tok-user" || p.Source != ModeBearer {
			t.Fatalf("principal %+v", p)
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestPublicPathsSkipAuth(t *testing.T) {
	cfg := Config{Mode: ModeBearer, BearerToken: "secret"}
	called := false
	h := Middleware(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	for _, path := range []string{"/v1/meta", "/healthz", "/livez", "/readyz", "/metrics"} {
		called = false
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !called || rec.Code != http.StatusOK {
			t.Fatalf("public path %s blocked: called=%v status=%d", path, called, rec.Code)
		}
	}
}

func TestOIDCRejectsMissingToken(t *testing.T) {
	cfg := Config{Mode: ModeOIDC, Verifier: &JWKSVerifier{Issuer: "https://issuer.test", Audience: "earnings-sync"}}
	_, err := Authenticate(cfg, httptest.NewRequest(http.MethodGet, "/v1/facts", nil))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestOIDCRejectsUnsignedAndTampered(t *testing.T) {
	priv, jwks := testRSAJWKS(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)

	v := &JWKSVerifier{Issuer: "https://issuer.test", Audience: "earnings-sync", JWKSURL: srv.URL, Client: srv.Client()}
	cfg := Config{Mode: ModeOIDC, OIDCIssuer: v.Issuer, OIDCAudience: v.Audience, Verifier: v, DevRoles: []string{"reader"}, DevTenant: "local"}

	unsigned := MintUnsignedOIDCToken(map[string]any{
		"sub": "oidc-user-1", "iss": v.Issuer, "aud": v.Audience, "exp": time.Now().Add(time.Hour).Unix(),
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+unsigned)
	if _, err := Authenticate(cfg, req); err == nil {
		t.Fatal("unsigned token must be rejected")
	}

	good, err := SignRS256JWT(priv, "k1", map[string]any{
		"sub": "oidc-user-1", "email": "u@example.com", "name": "OIDC User",
		"iss": v.Issuer, "aud": v.Audience, "roles": []string{"admin"},
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+good)
	p, err := Authenticate(cfg, req)
	if err != nil {
		t.Fatal(err)
	}
	if p.Subject != "oidc-user-1" || p.Source != ModeOIDC || p.Email != "u@example.com" {
		t.Fatalf("principal %+v", p)
	}

	tampered := good[:len(good)-4] + "xxxx"
	req = httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+tampered)
	if _, err := Authenticate(cfg, req); err == nil {
		t.Fatal("tampered token must be rejected")
	}
}

func TestOIDCRejectsBadAudAndExpiry(t *testing.T) {
	priv, jwks := testRSAJWKS(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)
	v := &JWKSVerifier{Issuer: "https://issuer.test", Audience: "expected", JWKSURL: srv.URL, Client: srv.Client()}
	cfg := Config{Mode: ModeOIDC, Verifier: v}

	badAud, err := SignRS256JWT(priv, "k1", map[string]any{
		"sub": "x", "iss": v.Issuer, "aud": "other", "exp": time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+badAud)
	if _, err := Authenticate(cfg, req); err == nil {
		t.Fatal("expected aud mismatch")
	}

	expired, err := SignRS256JWT(priv, "k1", map[string]any{
		"sub": "x", "iss": v.Issuer, "aud": "expected", "exp": time.Now().Add(-time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+expired)
	if _, err := Authenticate(cfg, req); err == nil {
		t.Fatal("expected expired token")
	}
}

func testRSAJWKS(t *testing.T) (*rsa.PrivateKey, jwksDoc) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return priv, jwksDoc{Keys: []jwk{rsaJWK("k1", &priv.PublicKey)}}
}
