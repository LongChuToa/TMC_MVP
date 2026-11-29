package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

type Opaque struct{}

func (s Opaque) New() (string, []byte, error) {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(data[:])
	return raw, s.Hash(raw), nil
}
func (Opaque) Hash(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}
