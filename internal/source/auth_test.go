package source

import "testing"

func hdr(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestVerifyAuth(t *testing.T) {
	if err := VerifyAuth(hdr(nil), nil); err != nil {
		t.Fatal("empty config must pass")
	}
	if err := VerifyAuth(hdr(nil), map[string]any{"type": "none"}); err != nil {
		t.Fatal("none must pass")
	}
	secret := map[string]any{"type": "secret", "header": "X-Hook", "secret": "s3cret"}
	if err := VerifyAuth(hdr(map[string]string{"X-Hook": "s3cret"}), secret); err != nil {
		t.Fatalf("secret header should pass: %v", err)
	}
	if err := VerifyAuth(hdr(map[string]string{"X-Hook": "nope"}), secret); err == nil {
		t.Fatal("wrong secret must fail")
	}
	// legacy rotated shape {"secret":...} defaults to X-Webhook-Secret
	if err := VerifyAuth(hdr(map[string]string{"X-Webhook-Secret": "abc"}), map[string]any{"secret": "abc"}); err != nil {
		t.Fatalf("legacy secret should pass: %v", err)
	}
	bearer := map[string]any{"type": "bearer", "token": "tok"}
	if err := VerifyAuth(hdr(map[string]string{"Authorization": "Bearer tok"}), bearer); err != nil {
		t.Fatalf("bearer should pass: %v", err)
	}
	if err := VerifyAuth(hdr(map[string]string{"Authorization": "Bearer bad"}), bearer); err == nil {
		t.Fatal("wrong bearer must fail")
	}
	basic := map[string]any{"type": "basic", "username": "u", "password": "p"}
	if err := VerifyAuth(hdr(map[string]string{"Authorization": "Basic dTpw"}), basic); err != nil {
		t.Fatalf("basic should pass: %v", err)
	}
	if err := VerifyAuth(hdr(map[string]string{"Authorization": "Basic dTpiYWQ="}), basic); err == nil {
		t.Fatal("wrong basic must fail")
	}
	if err := VerifyAuth(hdr(nil), map[string]any{"type": "weird"}); err == nil {
		t.Fatal("unknown auth type must fail closed")
	}
}
