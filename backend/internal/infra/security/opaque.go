package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

type Opaque struct{}

func (s Opaque) New() (string, []byte) {
	var data [32]byte
	rand.Read(data[:])
	raw := base64.RawURLEncoding.EncodeToString(data[:])
	return raw, s.Hash(raw)
}
func (Opaque) Hash(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}
