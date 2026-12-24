package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

const jwksCacheTTL = 5 * time.Minute

// TokenVerifier validates a compact JWT and returns claims.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (oidcClaims, error)
}

type oidcClaims struct {
	Sub   string   `json:"sub"`
	Email string   `json:"email"`
	Name  string   `json:"name"`
	Iss   string   `json:"iss"`
	Aud   any      `json:"aud"`
	Exp   int64    `json:"exp"`
	Nbf   int64    `json:"nbf"`
	Iat   int64    `json:"iat"`
	Roles []string `json:"roles"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

type jwksDoc struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type discoveryDoc struct {
	Issuer  string `json:"issuer"`
	JWKSURI string `json:"jwks_uri"`
}

// JWKSVerifier verifies RS256/ES256 JWTs against a JWKS endpoint.
type JWKSVerifier struct {
	Issuer   string
	Audience string
	JWKSURL  string
	Client   *http.Client
	Now      func() time.Time

	mu        sync.Mutex
	cached    jwksDoc
	cachedAt  time.Time
	cachedURL string
}

func (v *JWKSVerifier) client() *http.Client {
	if v.Client != nil {
		return v.Client
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (v *JWKSVerifier) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

// Verify checks signature, issuer, audience, expiry, and subject.
func (v *JWKSVerifier) Verify(ctx context.Context, token string) (oidcClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return oidcClaims{}, errAuth("oidc requires a signed JWT (header.payload.sig)")
	}
	headerRaw, err := decodeB64(parts[0])
	if err != nil {
		return oidcClaims{}, errAuth("oidc jwt header decode failed")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerRaw, &hdr); err != nil {
		return oidcClaims{}, errAuth("oidc jwt header must be JSON")
	}
	alg := strings.ToUpper(strings.TrimSpace(hdr.Alg))
	if alg == "" || alg == "NONE" {
		return oidcClaims{}, errAuth("oidc unsigned tokens are rejected")
	}
	if alg != "RS256" && alg != "ES256" && alg != "RS384" && alg != "RS512" && alg != "ES384" {
		return oidcClaims{}, errAuth("oidc jwt alg not allowed")
	}
	if strings.TrimSpace(parts[2]) == "" {
		return oidcClaims{}, errAuth("oidc jwt signature missing")
	}

	keys, err := v.keys(ctx)
	if err != nil {
		return oidcClaims{}, errAuth("oidc jwks unavailable")
	}
	key, err := pickKey(keys, hdr.Kid, alg)
	if err != nil {
		return oidcClaims{}, err
	}
	signing := parts[0] + "." + parts[1]
	sig, err := decodeB64(parts[2])
	if err != nil {
		return oidcClaims{}, errAuth("oidc jwt signature decode failed")
	}
	if err := verifySig(alg, key, []byte(signing), sig); err != nil {
		return oidcClaims{}, errAuth("oidc jwt signature invalid")
	}

	payload, err := decodeB64(parts[1])
	if err != nil {
		return oidcClaims{}, errAuth("oidc jwt payload decode failed")
	}
	var claims oidcClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return oidcClaims{}, errAuth("oidc jwt payload must be JSON claims")
	}
	if strings.TrimSpace(claims.Sub) == "" {
		return oidcClaims{}, errAuth("oidc claims.sub required")
	}
	now := v.now().Unix()
	if claims.Exp == 0 {
		return oidcClaims{}, errAuth("oidc claims.exp required")
	}
	if now >= claims.Exp {
		return oidcClaims{}, errAuth("oidc token expired")
	}
	if claims.Nbf != 0 && now < claims.Nbf {
		return oidcClaims{}, errAuth("oidc token not yet valid")
	}
	if v.Issuer != "" && claims.Iss != v.Issuer {
		return oidcClaims{}, errAuth("oidc iss mismatch")
	}
	if !claims.audienceOK(v.Audience) {
		return oidcClaims{}, errAuth("oidc aud mismatch")
	}
	return claims, nil
}

func (v *JWKSVerifier) keys(ctx context.Context) (jwksDoc, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.cached.Keys) > 0 && v.now().Sub(v.cachedAt) < jwksCacheTTL {
		return v.cached, nil
	}
	url := strings.TrimSpace(v.JWKSURL)
	if url == "" {
		discovered, err := v.discover(ctx)
		if err != nil {
			return jwksDoc{}, err
		}
		url = discovered
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return jwksDoc{}, err
	}
	resp, err := v.client().Do(req)
	if err != nil {
		return jwksDoc{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return jwksDoc{}, fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return jwksDoc{}, err
	}
	var doc jwksDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return jwksDoc{}, err
	}
	if len(doc.Keys) == 0 {
		return jwksDoc{}, fmt.Errorf("jwks empty")
	}
	v.cached = doc
	v.cachedAt = v.now()
	v.cachedURL = url
	return doc, nil
}

func (v *JWKSVerifier) discover(ctx context.Context) (string, error) {
	issuer := strings.TrimRight(strings.TrimSpace(v.Issuer), "/")
	if issuer == "" {
		return "", fmt.Errorf("issuer required for discovery")
	}
	u := issuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := v.client().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("discovery status %d", resp.StatusCode)
	}
	var doc discoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return "", err
	}
	if strings.TrimSpace(doc.JWKSURI) == "" {
		return "", fmt.Errorf("discovery missing jwks_uri")
	}
	return doc.JWKSURI, nil
}

// Warm fetches JWKS so a misconfigured IdP fails at startup.
func (v *JWKSVerifier) Warm(ctx context.Context) error {
	_, err := v.keys(ctx)
	return err
}

func pickKey(doc jwksDoc, kid, alg string) (jwk, error) {
	var fallback *jwk
	for i := range doc.Keys {
		k := doc.Keys[i]
		if kid != "" && k.Kid != kid {
			continue
		}
		if k.Alg != "" && !strings.EqualFold(k.Alg, alg) {
			continue
		}
		if kid != "" {
			return k, nil
		}
		if fallback == nil {
			cp := k
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, nil
	}
	return jwk{}, errAuth("oidc jwks key not found")
}

func verifySig(alg string, key jwk, signing, sig []byte) error {
	switch alg {
	case "RS256", "RS384", "RS512":
		pub, err := rsaPublic(key)
		if err != nil {
			return err
		}
		hash, hashed := hashFor(alg, signing)
		return rsa.VerifyPKCS1v15(pub, hash, hashed, sig)
	case "ES256", "ES384":
		pub, err := ecdsaPublic(key)
		if err != nil {
			return err
		}
		_, hashed := hashFor(alg, signing)
		r, s, err := ecdsaRS(sig, pub.Curve.Params().BitSize)
		if err != nil {
			return err
		}
		if !ecdsa.Verify(pub, hashed, r, s) {
			return fmt.Errorf("ecdsa verify failed")
		}
		return nil
	default:
		return fmt.Errorf("unsupported alg")
	}
}

func hashFor(alg string, signing []byte) (crypto.Hash, []byte) {
	switch alg {
	case "RS384", "ES384":
		sum := sha512.Sum384(signing)
		return crypto.SHA384, sum[:]
	case "RS512":
		sum := sha512.Sum512(signing)
		return crypto.SHA512, sum[:]
	default:
		sum := sha256.Sum256(signing)
		return crypto.SHA256, sum[:]
	}
}

func rsaPublic(k jwk) (*rsa.PublicKey, error) {
	if !strings.EqualFold(k.Kty, "RSA") {
		return nil, fmt.Errorf("expected RSA key")
	}
	nb, err := decodeB64(k.N)
	if err != nil {
		return nil, err
	}
	eb, err := decodeB64(k.E)
	if err != nil {
		return nil, err
	}
	var e int
	for _, b := range eb {
		e = e<<8 + int(b)
	}
	if e == 0 {
		return nil, fmt.Errorf("invalid rsa exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}, nil
}

func ecdsaPublic(k jwk) (*ecdsa.PublicKey, error) {
	if !strings.EqualFold(k.Kty, "EC") {
		return nil, fmt.Errorf("expected EC key")
	}
	var curve elliptic.Curve
	switch k.Crv {
	case "P-256":
		curve = elliptic.P256()
	case "P-384":
		curve = elliptic.P384()
	default:
		return nil, fmt.Errorf("unsupported curve")
	}
	xb, err := decodeB64(k.X)
	if err != nil {
		return nil, err
	}
	yb, err := decodeB64(k.Y)
	if err != nil {
		return nil, err
	}
	byteLen := (curve.Params().BitSize + 7) / 8
	if len(xb) > byteLen || len(yb) > byteLen {
		return nil, fmt.Errorf("invalid ec coordinate length")
	}
	uncompressed := make([]byte, 1+2*byteLen)
	uncompressed[0] = 0x04
	copy(uncompressed[1+byteLen-len(xb):1+byteLen], xb)
	copy(uncompressed[1+2*byteLen-len(yb):], yb)
	return ecdsa.ParseUncompressedPublicKey(curve, uncompressed)
}

func ecdsaRS(sig []byte, bits int) (*big.Int, *big.Int, error) {
	size := (bits + 7) / 8
	if len(sig) != 2*size {
		return nil, nil, fmt.Errorf("invalid ecdsa signature length")
	}
	r := new(big.Int).SetBytes(sig[:size])
	s := new(big.Int).SetBytes(sig[size:])
	return r, s, nil
}

func (c oidcClaims) audienceOK(want string) bool {
	if want == "" {
		return false
	}
	switch v := c.Aud.(type) {
	case string:
		return v == want
	case []any:
		for _, a := range v {
			if s, ok := a.(string); ok && s == want {
				return true
			}
		}
	case []string:
		for _, s := range v {
			if s == want {
				return true
			}
		}
	}
	return false
}

func decodeB64(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

// rsaJWK encodes a public RSA key as a JWK (tests and local JWKS fixtures).
func rsaJWK(kid string, pub *rsa.PublicKey) jwk {
	e := make([]byte, 8)
	binary.BigEndian.PutUint64(e, uint64(pub.E))
	i := 0
	for i < len(e)-1 && e[i] == 0 {
		i++
	}
	return jwk{
		Kty: "RSA",
		Kid: kid,
		Alg: "RS256",
		Use: "sig",
		N:   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(e[i:]),
	}
}
