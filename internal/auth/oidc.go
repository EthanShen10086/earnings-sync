package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	oidcHTTPTimeout = 5 * time.Second
	jwksCacheTTL    = 10 * time.Minute
	oidcLeeway      = 60 * time.Second
)

type oidcClaims struct {
	jwt.RegisteredClaims
	Email string   `json:"email"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

func (c oidcClaims) audienceOK(want string) bool {
	if want == "" {
		return true
	}
	for _, a := range c.Audience {
		if a == want {
			return true
		}
	}
	return false
}

type oidcVerifier struct {
	cfg    Config
	client *http.Client

	mu        sync.Mutex
	jwksURL   string
	keys      map[string]crypto.PublicKey
	fetchedAt time.Time
}

var verifierCache sync.Map // string -> *oidcVerifier

func (c Config) verifyOIDC(ctx context.Context, token string) (oidcClaims, error) {
	if c.AllowUnsignedOIDC && c.AllowInsecureDev {
		return parseUnsignedOIDC(token, c)
	}
	if c.verifier != nil {
		return c.verifier.Verify(ctx, token)
	}
	key := c.OIDCIssuer + "|" + c.OIDCJWKSURL + "|" + c.OIDCAudience
	if cached, ok := verifierCache.Load(key); ok {
		return cached.(*oidcVerifier).Verify(ctx, token)
	}
	v := newOIDCVerifier(c)
	actual, _ := verifierCache.LoadOrStore(key, v)
	return actual.(*oidcVerifier).Verify(ctx, token)
}

func newOIDCVerifier(cfg Config) *oidcVerifier {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: oidcHTTPTimeout}
	}
	return &oidcVerifier{cfg: cfg, client: client, keys: map[string]crypto.PublicKey{}}
}

func (v *oidcVerifier) Verify(ctx context.Context, token string) (oidcClaims, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg(), jwt.SigningMethodES256.Alg()}),
		jwt.WithIssuer(v.cfg.OIDCIssuer),
		jwt.WithAudience(v.cfg.OIDCAudience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(oidcLeeway),
	)
	var claims oidcClaims
	_, err := parser.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.publicKey(ctx, kid)
	})
	if err != nil {
		return oidcClaims{}, errAuth("oidc token verification failed")
	}
	if strings.TrimSpace(claims.Subject) == "" {
		return oidcClaims{}, errAuth("oidc claims.sub required")
	}
	if !claims.audienceOK(v.cfg.OIDCAudience) {
		return oidcClaims{}, errAuth("oidc aud mismatch")
	}
	if v.cfg.OIDCIssuer != "" && claims.Issuer != v.cfg.OIDCIssuer {
		return oidcClaims{}, errAuth("oidc iss mismatch")
	}
	return claims, nil
}

func (v *oidcVerifier) publicKey(ctx context.Context, kid string) (crypto.PublicKey, error) {
	if err := v.refresh(ctx, false); err != nil {
		return nil, err
	}
	if k, ok := v.lookup(kid); ok {
		return k, nil
	}
	if err := v.refresh(ctx, true); err != nil {
		return nil, err
	}
	if k, ok := v.lookup(kid); ok {
		return k, nil
	}
	return nil, fmt.Errorf("no matching jwk")
}

func (v *oidcVerifier) lookup(kid string) (crypto.PublicKey, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if kid != "" {
		k, ok := v.keys[kid]
		return k, ok
	}
	if len(v.keys) == 1 {
		for _, k := range v.keys {
			return k, true
		}
	}
	return nil, false
}

func (v *oidcVerifier) refresh(ctx context.Context, force bool) error {
	v.mu.Lock()
	fresh := time.Since(v.fetchedAt) < jwksCacheTTL && len(v.keys) > 0
	v.mu.Unlock()
	if fresh && !force {
		return nil
	}
	jwksURL, err := v.resolveJWKSURL(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	keys, err := parseJWKS(body)
	if err != nil {
		return err
	}
	v.mu.Lock()
	v.keys = keys
	v.jwksURL = jwksURL
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}

func (v *oidcVerifier) resolveJWKSURL(ctx context.Context) (string, error) {
	if u := strings.TrimSpace(v.cfg.OIDCJWKSURL); u != "" {
		return u, nil
	}
	v.mu.Lock()
	cached := v.jwksURL
	v.mu.Unlock()
	if cached != "" {
		return cached, nil
	}
	issuer := strings.TrimRight(v.cfg.OIDCIssuer, "/")
	disco := issuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, disco, nil)
	if err != nil {
		return "", err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oidc discovery status %d", resp.StatusCode)
	}
	var doc struct {
		JWKSURI string `json:"jwks_uri"`
		Issuer  string `json:"issuer"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return "", err
	}
	if strings.TrimSpace(doc.JWKSURI) == "" {
		return "", fmt.Errorf("oidc discovery missing jwks_uri")
	}
	return doc.JWKSURI, nil
}

type jwksDoc struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func parseJWKS(body []byte) (map[string]crypto.PublicKey, error) {
	var doc jwksDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	out := map[string]crypto.PublicKey{}
	for i, k := range doc.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		pub, err := k.publicKey()
		if err != nil {
			continue
		}
		kid := k.Kid
		if kid == "" {
			kid = fmt.Sprintf("idx-%d", i)
		}
		out[kid] = pub
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("jwks has no usable signing keys")
	}
	return out, nil
}

func (k jwk) publicKey() (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		var e int
		for _, b := range eb {
			e = e<<8 + int(b)
		}
		if e == 0 {
			return nil, fmt.Errorf("bad rsa exponent")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}, nil
	case "EC":
		if k.Crv != "P-256" {
			return nil, fmt.Errorf("unsupported crv")
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		raw, err := uncompressedP256(xb, yb)
		if err != nil {
			return nil, err
		}
		return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	default:
		return nil, fmt.Errorf("unsupported kty")
	}
}

// parseUnsignedOIDC is only reachable when AUTH_ALLOW_INSECURE_DEV and AUTH_OIDC_ALLOW_UNSIGNED are set.
func uncompressedP256(x, y []byte) ([]byte, error) {
	if len(x) == 0 || len(y) == 0 || len(x) > 32 || len(y) > 32 {
		return nil, fmt.Errorf("bad p256 coordinate")
	}
	out := make([]byte, 65)
	out[0] = 0x04
	copy(out[1+32-len(x):33], x)
	copy(out[33+32-len(y):], y)
	return out, nil
}

func parseUnsignedOIDC(token string, cfg Config) (oidcClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return oidcClaims{}, errAuth("oidc requires JWT-shaped bearer (header.payload.sig)")
	}
	raw, err := decodeB64(parts[1])
	if err != nil {
		return oidcClaims{}, errAuth("oidc payload decode failed")
	}
	var c oidcClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return oidcClaims{}, errAuth("oidc payload must be JSON claims")
	}
	if strings.TrimSpace(c.Subject) == "" {
		// encoding/json on RegisteredClaims uses "sub"
		var legacy struct {
			Sub string `json:"sub"`
		}
		_ = json.Unmarshal(raw, &legacy)
		c.Subject = legacy.Sub
	}
	if strings.TrimSpace(c.Subject) == "" {
		return oidcClaims{}, errAuth("oidc claims.sub required")
	}
	if cfg.OIDCIssuer != "" && c.Issuer != "" && c.Issuer != cfg.OIDCIssuer {
		return oidcClaims{}, errAuth("oidc iss mismatch")
	}
	if cfg.OIDCIssuer != "" && c.Issuer == "" {
		return oidcClaims{}, errAuth("oidc claims.iss required when AUTH_OIDC_ISSUER set")
	}
	if !c.audienceOK(cfg.OIDCAudience) {
		return oidcClaims{}, errAuth("oidc aud mismatch")
	}
	return c, nil
}

func decodeB64(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

// MintStubOIDCToken builds an unsigned JWT-shaped token. Production OIDC rejects it.
func MintStubOIDCToken(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	body := base64.RawURLEncoding.EncodeToString(payload)
	sig := base64.RawURLEncoding.EncodeToString([]byte("stub-sig"))
	return header + "." + body + "." + sig
}
