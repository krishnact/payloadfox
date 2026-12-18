package secrets

import (
	"encoding/base64"
	"testing"
)

func TestRoundTripAndLegacy(t *testing.T) {
	if err := SetKey(make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	tok, err := Encrypt([]byte("super-secret"), "destinations.target_config")
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(tok) || tok == "super-secret" {
		t.Fatalf("token not encrypted: %q", tok)
	}
	pt, err := Decrypt(tok, "destinations.target_config")
	if err != nil || string(pt) != "super-secret" {
		t.Fatalf("decrypt: %q %v", pt, err)
	}
	if _, err := Decrypt(tok, "sources.auth_config"); err == nil {
		t.Fatal("wrong AAD must fail")
	}
	if pt, err := Decrypt(`{"plain":true}`, "x"); err != nil || string(pt) != `{"plain":true}` {
		t.Fatalf("legacy plaintext passthrough failed: %q %v", pt, err)
	}
	enc, err := EncryptJSONB([]byte(`{"password":"p"}`), "destinations.target_config")
	if err != nil {
		t.Fatal(err)
	}
	if !IsJSONBEncrypted([]byte(enc)) {
		t.Fatalf("expected JSONB encrypted marker: %s", enc)
	}
	dec, err := DecryptJSONB([]byte(enc), "destinations.target_config")
	if err != nil || string(dec) != `{"password":"p"}` {
		t.Fatalf("jsonb decrypt: %s %v", dec, err)
	}
	legacy, err := DecryptJSONB([]byte(`{"a":1}`), "x")
	if err != nil || string(legacy) != `{"a":1}` {
		t.Fatalf("legacy jsonb: %s %v", legacy, err)
	}
}

func TestKeyParsingAndFile(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	k, err := ParseKey(b64)
	if err != nil || len(k) != 32 {
		t.Fatalf("parse key: %v", err)
	}
	if _, err := ParseKey("short"); err == nil {
		t.Fatal("short key must fail")
	}
	path := t.TempDir() + "/enc.key"
	k1, err := LoadOrCreateKeyFile(path)
	if err != nil || len(k1) != 32 {
		t.Fatalf("create key file: %v", err)
	}
	k2, err := LoadOrCreateKeyFile(path)
	if err != nil || string(k1) != string(k2) {
		t.Fatalf("key file not persistent: %v", err)
	}
}
