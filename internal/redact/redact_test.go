package redact

import (
	"net/http"
	"strings"
	"testing"
)

func TestStringRedactsBearerBasicCookieWebhookAndKeys(t *testing.T) {
	in := `Authorization: Bearer abc.def.ghi cookie=sessionid=supersecret password=hunter2 token=xyz https://open.feishu.cn/open-apis/bot/v2/hook/abcd webhook_secret=shh`
	got := String(in)
	for _, leak := range []string{"abc.def.ghi", "supersecret", "hunter2", "xyz", "hook/abcd", "shh"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaked %q in %q", leak, got)
		}
	}
	if !strings.Contains(got, placeholder) {
		t.Fatalf("expected placeholder in %q", got)
	}
	basic := String("Authorization: Basic dXNlcjpwYXNz")
	if strings.Contains(basic, "dXNlcjpwYXNz") {
		t.Fatalf("basic leaked: %s", basic)
	}
	plain := "AUTH_MODE is required (bearer or oidc; bypass only with APP_ENV=development)"
	if String(plain) != plain {
		t.Fatalf("plain auth hint was redacted: %s", String(plain))
	}
}

func TestHeaderRedactsSensitive(t *testing.T) {
	h := make(http.Header)
	h.Set("Authorization", "Bearer live-token")
	h.Set("Cookie", "sid=abc")
	h.Set("X-Request-Id", "r1")
	got := Header(h)
	if got.Get("Authorization") != placeholder || got.Get("Cookie") != placeholder {
		t.Fatalf("headers %+v", got)
	}
	if got.Get("X-Request-Id") != "r1" {
		t.Fatalf("kept header lost: %+v", got)
	}
}

func TestValueRedactsSecretKeys(t *testing.T) {
	if Value("api_token", "plain") != placeholder {
		t.Fatal("token key should redact")
	}
	if Value("ticker", "AAPL") != "AAPL" {
		t.Fatal("plain key should pass")
	}
}
