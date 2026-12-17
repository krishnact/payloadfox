package source

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"net/http"
	"testing"
)

func headers(h map[string]string) func(string) string {
	return func(k string) string { return h[http.CanonicalHeaderKey(k)] }
}

func TestNoneSkips(t *testing.T) {
	if err := Verify([]byte(`{}`), headers(nil), map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if err := Verify([]byte(`{}`), headers(nil), map[string]any{"type": "none"}); err != nil {
		t.Fatal(err)
	}
}

func TestHMAC(t *testing.T) {
	body := []byte(`{"order_id":"ORDER-123"}`)
	mac := hmac.New(sha256.New, []byte("s3cr3t"))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	cfg := map[string]any{
		"type": "hmac", "algorithm": "sha256",
		"header": "X-Signature", "secret": "s3cr3t", "prefix": "sha256=",
	}
	if err := Verify(body, headers(map[string]string{"X-Signature": sig}), cfg); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := Verify(body, headers(map[string]string{"X-Signature": "sha256=dead"}), cfg); err == nil {
		t.Fatal("tampered should fail")
	}
	if err := Verify(body, headers(nil), cfg); err == nil {
		t.Fatal("missing header should fail")
	}
	bad := map[string]any{"type": "hmac", "algorithm": "sha256"}
	if err := Verify(body, headers(nil), bad); err == nil {
		t.Fatal("incomplete config should fail closed")
	}
}

func TestMidtrans(t *testing.T) {
	key := "SB-Mid-server-xyz"
	payload := func(sig string) []byte {
		return []byte(`{"order_id":"ORDER-123","status_code":"200","gross_amount":"150000.00","signature_key":"` + sig + `"}`)
	}
	sum := sha512.Sum512([]byte("ORDER-123" + "200" + "150000.00" + key))
	valid := hex.EncodeToString(sum[:])
	cfg := map[string]any{"type": "midtrans", "server_key": key}
	if err := Verify(payload(valid), headers(nil), cfg); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := Verify(payload("0bad"), headers(nil), cfg); err == nil {
		t.Fatal("tampered should fail")
	}
	if err := Verify([]byte(`{"order_id":"x"}`), headers(nil), cfg); err == nil {
		t.Fatal("missing fields should fail")
	}
}
