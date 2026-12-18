// Package secrets provides application-level envelope encryption for stored
// credentials (AES-256-GCM). Values are stored as "enc:v1:<base64(nonce||ct)>"
// with an AAD binding each ciphertext to its table/column. Legacy plaintext
// values are accepted on read so startup migration can re-encrypt them.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const Prefix = "enc:v1:"

// AAD bindings — one per encrypted column so ciphertext cannot be swapped.
const (
	AADSourceAuth      = "sources.auth_config"
	AADSourceSignature = "sources.signature_config"
	AADSourceEndpoint  = "sources.endpoint_key"
	AADDestTarget      = "destinations.target_config"
	AADDestAuth        = "destinations.auth_config"
	AADDestHeaders     = "destinations.headers"
	AADOrgSMTP         = "organizations.smtp_config"
)

var (
	mu  sync.RWMutex
	key []byte
)

// SetKey installs the 32-byte master key. Passing nil/empty generates an
// ephemeral key (useful for unit tests that never persist across restarts).
func SetKey(k []byte) error {
	if len(k) == 0 {
		mu.RLock()
		have := len(key) == 32
		mu.RUnlock()
		if have {
			return nil // keep the process key across repeated test servers
		}
		k = make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return err
		}
	}
	if len(k) != 32 {
		return fmt.Errorf("encryption key must be 32 bytes, got %d", len(k))
	}
	mu.Lock()
	key = append([]byte(nil), k...)
	mu.Unlock()
	return nil
}

func getKey() ([]byte, error) {
	mu.RLock()
	k := key
	mu.RUnlock()
	if len(k) == 32 {
		return k, nil
	}
	// lazy ephemeral key for direct handler tests that bypass newServer
	if err := SetKey(nil); err != nil {
		return nil, err
	}
	mu.RLock()
	defer mu.RUnlock()
	return key, nil
}

// ParseKey accepts a base64 (std/raw) or 64-char hex 32-byte key.
func ParseKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("empty encryption key")
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("encryption key must be 32 bytes encoded as base64 or hex")
}

// LoadOrCreateKeyFile loads a base64 key from path, generating one with 0600
// permissions on first use (same persist-on-first-run pattern as the tunnel CA).
func LoadOrCreateKeyFile(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("encryption key file path is empty")
	}
	if b, err := os.ReadFile(path); err == nil {
		return ParseKey(string(b))
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read encryption key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	enc := base64.StdEncoding.EncodeToString(raw)
	// O_EXCL makes concurrent API/worker first-boot safe: exactly one writer
	// wins, every other process re-reads the winner's key file.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if os.IsExist(err) {
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil, rerr
			}
			return ParseKey(string(b))
		}
		return nil, fmt.Errorf("create encryption key: %w", err)
	}
	if _, err := f.WriteString(enc + "\n"); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return raw, nil
}

// IsEncrypted reports whether s carries our ciphertext prefix.
func IsEncrypted(s string) bool { return strings.HasPrefix(s, Prefix) }

// Encrypt encrypts plaintext and returns the versioned base64 token.
func Encrypt(plaintext []byte, aad string) (string, error) {
	k, err := getKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, plaintext, []byte(aad))
	out := make([]byte, 0, len(nonce)+len(ct))
	out = append(out, nonce...)
	out = append(out, ct...)
	return Prefix + base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt reverses Encrypt. Values without the enc:v1: prefix are treated as
// legacy plaintext and returned unchanged.
func Decrypt(token string, aad string) ([]byte, error) {
	if !IsEncrypted(token) {
		return []byte(token), nil
	}
	k, err := getKey()
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(token, Prefix))
	if err != nil {
		return nil, fmt.Errorf("invalid ciphertext: %w", err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, []byte(aad))
	if err != nil {
		return nil, errors.New("could not decrypt credential (wrong key or tampered data)")
	}
	return pt, nil
}

// EncryptJSONB encrypts raw JSON bytes and returns a JSON string literal
// suitable for writing into a JSONB column via ::jsonb.
func EncryptJSONB(raw []byte, aad string) (string, error) {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	tok, err := Encrypt(raw, aad)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(tok)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// DecryptJSONB accepts either a legacy JSON object/array or an encrypted JSON
// string (with quotes, as returned by Postgres JSONB).
func DecryptJSONB(raw []byte, aad string) ([]byte, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return raw, nil
	}
	if strings.HasPrefix(trimmed, `"`) && IsEncrypted(strings.Trim(trimmed, `"`)) {
		var tok string
		if err := json.Unmarshal([]byte(trimmed), &tok); err != nil {
			return nil, err
		}
		return Decrypt(tok, aad)
	}
	return raw, nil
}

// IsJSONBEncrypted reports whether raw JSONB bytes hold an encrypted token.
func IsJSONBEncrypted(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(trimmed, `"`) {
		return false
	}
	var tok string
	if json.Unmarshal([]byte(trimmed), &tok) != nil {
		return false
	}
	return IsEncrypted(tok)
}

// KeyHash is the deterministic SHA-256 hex used for blind indexes (endpoint
// keys) and verification tokens.
func KeyHash(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}
