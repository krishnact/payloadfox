// Package source validates inbound webhook authenticity before persistence.
// Supported signature_config shapes (stored per source):
//
//	{"type":"none"}                                              — no verification
//	{"type":"hmac","algorithm":"sha256","header":"X-Signature",
//	 "secret":"...","prefix":"sha256="}                          — generic HMAC
//	{"type":"midtrans","server_key":"..."}                       — Midtrans SHA512
//	(order_id+status_code+gross_amount+server_key vs body.signature_key)
package source

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"strings"
)

// Verify checks the request against sigCfg. Empty type (or "none") skips.
// Misconfiguration fails closed: reject rather than accept unverified.
func Verify(rawBody []byte, header func(string) string, sigCfg map[string]any) error {
	typ, _ := sigCfg["type"].(string)
	if typ == "" || typ == "none" {
		return nil
	}
	switch typ {
	case "hmac":
		return verifyHMAC(rawBody, header, sigCfg)
	case "midtrans":
		return verifyMidtrans(rawBody, sigCfg)
	default:
		return errors.New("unknown signature type")
	}
}

func verifyHMAC(rawBody []byte, header func(string) string, cfg map[string]any) error {
	algo, _ := cfg["algorithm"].(string)
	name, _ := cfg["header"].(string)
	secret, _ := cfg["secret"].(string)
	prefix, _ := cfg["prefix"].(string)
	if algo == "" || name == "" || secret == "" {
		return errors.New("incomplete hmac config")
	}
	var newHash func() hash.Hash
	switch strings.ToLower(algo) {
	case "sha256":
		newHash = sha256.New
	case "sha512":
		newHash = sha512.New
	default:
		return errors.New("unsupported hmac algorithm")
	}
	got := strings.TrimPrefix(header(name), prefix)
	mac := hmac.New(newHash, []byte(secret))
	mac.Write(rawBody)
	want := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return errors.New("signature mismatch")
	}
	return nil
}

func verifyMidtrans(rawBody []byte, cfg map[string]any) error {
	serverKey, _ := cfg["server_key"].(string)
	if serverKey == "" {
		return errors.New("incomplete midtrans config")
	}
	var body struct {
		OrderID     string `json:"order_id"`
		StatusCode  string `json:"status_code"`
		GrossAmount string `json:"gross_amount"`
		Signature   string `json:"signature_key"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return errors.New("invalid payload for midtrans verification")
	}
	if body.OrderID == "" || body.StatusCode == "" || body.GrossAmount == "" || body.Signature == "" {
		return errors.New("missing midtrans signature fields")
	}
	sum := sha512.Sum512([]byte(body.OrderID + body.StatusCode + body.GrossAmount + serverKey))
	if subtle.ConstantTimeCompare([]byte(body.Signature), []byte(hex.EncodeToString(sum[:]))) != 1 {
		return errors.New("signature mismatch")
	}
	return nil
}
