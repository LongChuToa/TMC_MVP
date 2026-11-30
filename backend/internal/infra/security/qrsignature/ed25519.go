package qrsignature

import "crypto/ed25519"

type Ed25519 struct{}

func (Ed25519) Verify(key, message, signature []byte) bool {
	return len(key) == ed25519.PublicKeySize && len(signature) == ed25519.SignatureSize && ed25519.Verify(ed25519.PublicKey(key), message, signature)
}
