package redact

import (
	"errors"
	"strings"
	"testing"
)

func TestStringRedactsCredentials(t *testing.T) {
	in := `Authorization: Bearer abc.def.ghi Cookie: session=supersecret password=hunter2 token=xyz https://open.feishu.cn/open-apis/bot/v2/hook/abcd`
	got := String(in)
	for _, leak := range []string{"abc.def.ghi", "supersecret", "hunter2", "xyz", "hook/abcd"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaked %q in %q", leak, got)
		}
	}
	if !strings.Contains(got, placeholder) {
		t.Fatalf("expected placeholder in %q", got)
	}
}

func TestStringRedactsBasic(t *testing.T) {
	got := String("Authorization: Basic dXNlcjpwYXNz")
	if strings.Contains(got, "dXNlcjpwYXNz") {
		t.Fatalf("basic leaked: %s", got)
	}
}

func TestKeyAndMap(t *testing.T) {
	if !Key("AUTH_BEARER_TOKEN") || !Key("webhook_secret") || Key("ticker") {
		t.Fatal("key classification")
	}
	got := Map(map[string]string{
		"ticker":   "AAPL",
		"password": "n0pe",
		"note":     "Authorization: Bearer leak-me",
	})
	if got["ticker"] != "AAPL" {
		t.Fatalf("ticker %q", got["ticker"])
	}
	if got["password"] != placeholder {
		t.Fatalf("password %q", got["password"])
	}
	if strings.Contains(got["note"], "leak-me") {
		t.Fatalf("note %q", got["note"])
	}
}

func TestError(t *testing.T) {
	if Error(nil) != "" {
		t.Fatal("nil")
	}
	got := Error(errors.New("token=abcd"))
	if strings.Contains(got, "abcd") {
		t.Fatalf("%s", got)
	}
}
