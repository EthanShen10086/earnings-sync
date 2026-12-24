package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestBypassInjectsPrincipal(t *testing.T) {
	cfg := Config{Mode: ModeBypass, AllowInsecureDev: true, DevSubject: "u1", DevRoles: []string{"reader"}, DevTenant: "t"}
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

func TestBypassRejectedWithoutDevOptIn(t *testing.T) {
	cfg := Config{Mode: ModeBypass, DevSubject: "u1"}
	if err := cfg.ValidateStartup(); err == nil {
		t.Fatal("expected fail-closed startup")
	}
	_, err := Authenticate(cfg, httptest.NewRequest(http.MethodGet, "/v1/facts", nil))
	if err == nil {
		t.Fatal("expected bypass authenticate to fail")
	}
}

func TestLoadConfigDoesNotDefaultToBypass(t *testing.T) {
	t.Setenv("AUTH_MODE", "")
	t.Setenv("AUTH_ALLOW_INSECURE_DEV", "")
	cfg := LoadConfig()
	if cfg.Mode == ModeBypass {
		t.Fatalf("defaulted to bypass: %+v", cfg)
	}
	if err := cfg.ValidateStartup(); err == nil {
		t.Fatal("empty AUTH_MODE must fail closed")
	}
}

func TestValidateStartupBearerAndOIDC(t *testing.T) {
	if err := (Config{Mode: ModeBearer}).ValidateStartup(); err == nil {
		t.Fatal("bearer without token")
	}
	if err := (Config{Mode: ModeBearer, BearerToken: "x"}).ValidateStartup(); err != nil {
		t.Fatal(err)
	}
	if err := (Config{Mode: ModeOIDC, OIDCIssuer: "https://issuer.test"}).ValidateStartup(); err == nil {
		t.Fatal("oidc without audience")
	}
	if err := (Config{Mode: ModeOIDC, OIDCIssuer: "https://issuer.test", OIDCAudience: "earnings-sync"}).ValidateStartup(); err != nil {
		t.Fatal(err)
	}
	if err := (Config{Mode: ModeOIDC, OIDCIssuer: "https://issuer.test", OIDCAudience: "earnings-sync", AllowUnsignedOIDC: true}).ValidateStartup(); err == nil {
		t.Fatal("unsigned oidc without dev opt-in")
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
	cfg := Config{Mode: ModeOIDC, OIDCIssuer: "https://issuer.test", OIDCAudience: "earnings-sync"}
	_, err := Authenticate(cfg, httptest.NewRequest(http.MethodGet, "/v1/facts", nil))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestOIDCRejectsUnsignedAndTamperedTokens(t *testing.T) {
	idp := newTestIDP(t)
	defer idp.Close()
	cfg := idp.config()

	unsigned := MintStubOIDCToken(map[string]any{
		"sub": "oidc-user-1",
		"iss": idp.issuer,
		"aud": "earnings-sync",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+unsigned)
	if _, err := Authenticate(cfg, req); err == nil {
		t.Fatal("unsigned token must be rejected")
	}

	good := idp.signRS256(t, jwt.MapClaims{
		"sub": "oidc-user-1",
		"iss": idp.issuer,
		"aud": "earnings-sync",
		"exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Unix(),
	})
	tampered := good[:len(good)-4] + "xxxx"
	req2 := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req2.Header.Set("Authorization", "Bearer "+tampered)
	if _, err := Authenticate(cfg, req2); err == nil {
		t.Fatal("tampered token must be rejected")
	}
}

func TestOIDCAcceptsRS256AndES256(t *testing.T) {
	idp := newTestIDP(t)
	defer idp.Close()
	cfg := idp.config()
	cfg.DevRoles = []string{"reader"}
	cfg.DevTenant = "local"

	rs := idp.signRS256(t, jwt.MapClaims{
		"sub":   "oidc-user-1",
		"email": "u@example.com",
		"name":  "OIDC User",
		"iss":   idp.issuer,
		"aud":   "earnings-sync",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"roles": []string{"admin"},
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+rs)
	p, err := Authenticate(cfg, req)
	if err != nil {
		t.Fatal(err)
	}
	if p.Subject != "oidc-user-1" || p.Source != ModeOIDC || p.Email != "u@example.com" {
		t.Fatalf("principal %+v", p)
	}

	es := idp.signES256(t, jwt.MapClaims{
		"sub": "es-user",
		"iss": idp.issuer,
		"aud": "earnings-sync",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	req2 := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req2.Header.Set("Authorization", "Bearer "+es)
	p2, err := Authenticate(cfg, req2)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Subject != "es-user" {
		t.Fatalf("principal %+v", p2)
	}
}

func TestOIDCRejectsBadAudAndExpiry(t *testing.T) {
	idp := newTestIDP(t)
	defer idp.Close()
	cfg := idp.config()

	badAud := idp.signRS256(t, jwt.MapClaims{
		"sub": "x",
		"iss": idp.issuer,
		"aud": "other",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+badAud)
	if _, err := Authenticate(cfg, req); err == nil {
		t.Fatal("expected aud mismatch")
	}

	expired := idp.signRS256(t, jwt.MapClaims{
		"sub": "x",
		"iss": idp.issuer,
		"aud": "earnings-sync",
		"exp": time.Now().Add(-2 * time.Hour).Unix(),
	})
	req2 := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req2.Header.Set("Authorization", "Bearer "+expired)
	if _, err := Authenticate(cfg, req2); err == nil {
		t.Fatal("expected expired token rejection")
	}
}

func TestOIDCUnsignedAllowedOnlyInExplicitDev(t *testing.T) {
	cfg := Config{
		Mode:              ModeOIDC,
		AllowInsecureDev:  true,
		AllowUnsignedOIDC: true,
		OIDCIssuer:        "https://issuer.test",
		OIDCAudience:      "earnings-sync",
		DevRoles:          []string{"reader"},
	}
	tok := MintStubOIDCToken(map[string]any{
		"sub": "dev-oidc",
		"iss": "https://issuer.test",
		"aud": "earnings-sync",
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/facts", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	p, err := Authenticate(cfg, req)
	if err != nil {
		t.Fatal(err)
	}
	if p.Subject != "dev-oidc" {
		t.Fatalf("%+v", p)
	}
}

type testIDP struct {
	server *httptest.Server
	issuer string
	rsaKey *rsa.PrivateKey
	ecKey  *ecdsa.PrivateKey
}

func newTestIDP(t *testing.T) *testIDP {
	t.Helper()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	idp := &testIDP{rsaKey: rsaKey, ecKey: ecKey}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":   idp.issuer,
			"jwks_uri": idp.issuer + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{idp.rsaJWK(), idp.ecJWK()}})
	})
	idp.server = httptest.NewServer(mux)
	idp.issuer = idp.server.URL
	return idp
}

func (i *testIDP) Close() { i.server.Close() }

func (i *testIDP) config() Config {
	return Config{
		Mode:         ModeOIDC,
		OIDCIssuer:   i.issuer,
		OIDCAudience: "earnings-sync",
		HTTPClient:   i.server.Client(),
		OIDCJWKSURL:  i.issuer + "/jwks",
	}
}

func (i *testIDP) rsaJWK() map[string]string {
	pub := i.rsaKey.PublicKey
	return map[string]string{
		"kty": "RSA",
		"kid": "rsa-1",
		"use": "sig",
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

func (i *testIDP) ecJWK() map[string]string {
	return map[string]string{
		"kty": "EC",
		"kid": "ec-1",
		"use": "sig",
		"alg": "ES256",
		"crv": "P-256",
		"x":   base64.RawURLEncoding.EncodeToString(i.ecKey.X.Bytes()),
		"y":   base64.RawURLEncoding.EncodeToString(i.ecKey.Y.Bytes()),
	}
}

func (i *testIDP) signRS256(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "rsa-1"
	s, err := tok.SignedString(i.rsaKey)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (i *testIDP) signES256(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = "ec-1"
	s, err := tok.SignedString(i.ecKey)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
