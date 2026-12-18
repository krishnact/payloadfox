// Credential masking, merge-on-write, and encrypt/decrypt helpers shared by
// the inventory + email handlers. Secrets are always written encrypted; API
// responses mask them so a DB/API read never exposes reusable credentials.
package main

import (
	"encoding/json"
	"strings"

	"github.com/stacklab-cs/payloadfox/internal/secrets"
)

// MaskedValue replaces saved secret fields in API responses. The UI echoes it
// back unchanged; PATCH preserves the stored secret whenever a sensitive field
// is missing, empty, or still this placeholder.
const MaskedValue = "••••••••"

func masked(v string) bool { return v == "" || v == MaskedValue }

var baseSecretKeys = map[string]bool{
	"secret": true, "token": true, "password": true, "secret_access_key": true,
	"credentials_json": true, "server_key": true, "conn": true, "dsn": true,
	"uri": true, "webhook_url": true, "client_secret": true, "private_key": true,
}

func secretKeysForDest(dtype string) map[string]bool {
	m := make(map[string]bool, len(baseSecretKeys)+1)
	for k := range baseSecretKeys {
		m[k] = true
	}
	if dtype == "rabbitmq" {
		m["url"] = true // AMQP URL usually embeds user:password
	}
	return m
}

func sourceAuthSecretKeys() map[string]bool {
	return map[string]bool{"secret": true, "token": true, "password": true}
}

func signatureSecretKeys(sigType string) map[string]bool {
	if sigType == "midtrans" {
		return map[string]bool{"server_key": true}
	}
	return map[string]bool{"secret": true}
}

func decodeObj(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// maskJSONObject masks sensitive keys (or every non-empty string value when
// maskAll is true, used for header maps) inside a JSON object.
func maskJSONObject(raw []byte, sensitive map[string]bool, maskAll bool) json.RawMessage {
	m, err := decodeObj(raw)
	if err != nil {
		return json.RawMessage(raw)
	}
	for k, v := range m {
		if !maskAll && !sensitive[k] {
			continue
		}
		switch tv := v.(type) {
		case string:
			if tv != "" {
				m[k] = MaskedValue
			}
		case nil:
			delete(m, k)
		default:
			m[k] = MaskedValue
		}
	}
	b, _ := json.Marshal(m)
	return b
}

// mergeMaskedObject returns a new object merged over old: for every sensitive
// key (or all keys when maskAll), a missing/empty/masked incoming value keeps
// the previous stored value. Non-sensitive keys follow the incoming object;
// when keepSecrets is false (e.g. auth type switched to none) no secrets are
// carried over.
func mergeMaskedObject(oldRaw, newRaw []byte, sensitive map[string]bool, maskAll, keepSecrets bool) ([]byte, error) {
	oldObj, err := decodeObj(oldRaw)
	if err != nil {
		return nil, err
	}
	newObj, err := decodeObj(newRaw)
	if err != nil {
		return nil, err
	}
	if keepSecrets {
		for k := range newObj {
			if !maskAll && !sensitive[k] {
				continue
			}
			s, ok := newObj[k].(string)
			if maskedValue(ok, s) {
				if oldV, exists := oldObj[k]; exists && oldV != nil {
					newObj[k] = oldV
				} else {
					delete(newObj, k)
				}
			}
		}
		// keys omitted entirely from the incoming object also keep old secrets
		for k, oldV := range oldObj {
			if !maskAll && !sensitive[k] {
				continue
			}
			if _, present := newObj[k]; !present {
				if oldV != nil {
					newObj[k] = oldV
				}
			}
		}
	}
	b, err := json.Marshal(newObj)
	return b, err
}

func maskedValue(ok bool, s string) bool { return !ok || masked(strings.TrimSpace(s)) }

func encryptedJSONB(raw []byte, aad string) (string, error) {
	return secrets.EncryptJSONB(raw, aad)
}

func decryptedJSONB(raw []byte, aad string) ([]byte, error) {
	return secrets.DecryptJSONB(raw, aad)
}

func decryptJSONOrEmpty(raw []byte, aad string) []byte {
	out, err := secrets.DecryptJSONB(raw, aad)
	if err != nil {
		return []byte("{}")
	}
	return out
}
