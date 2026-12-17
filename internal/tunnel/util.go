package tunnel

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
)

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func unb64(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

func newCmdID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return "cmd_" + hex.EncodeToString(b[:])
}
