package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"
)

// MintUnsignedOIDCToken builds a JWT-shaped bearer with alg=none.
// Production and default OIDC verification reject this token.
func MintUnsignedOIDCToken(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	body := base64.RawURLEncoding.EncodeToString(payload)
	return header + "." + body + "."
}

// MintStubOIDCToken is retained as an alias for unsigned fixture tokens.
// Callers must not treat these as authenticated credentials.
func MintStubOIDCToken(claims map[string]any) string {
	return MintUnsignedOIDCToken(claims)
}

// SignRS256JWT mints a compact RS256 JWT for tests.
func SignRS256JWT(priv *rsa.PrivateKey, kid string, claims map[string]any) (string, error) {
	if priv == nil {
		return "", errAuth("nil rsa key")
	}
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signing := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(payload)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}
