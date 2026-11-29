package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"

	"TMC_MVP/internal/domain/fault"
)

type AESGCM struct{ encryptionKey, indexKey string }

// Keys are supplied externally. Nothing generates or rotates a key at startup.
func NewPersonalData(encryptionKey, indexKey string) *AESGCM {
	return &AESGCM{encryptionKey: encryptionKey, indexKey: indexKey}
}
func (p *AESGCM) cipher() (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(p.encryptionKey)
	if err != nil || len(key) != 32 {
		return nil, fault.New(fault.Unavailable, "PII_CONFIGURATION_ERROR", "PII_ENCRYPTION_KEY must be a base64-encoded 32-byte key.")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func (p *AESGCM) encrypt(plain []byte, purpose string) ([]byte, error) {
	aead, err := p.cipher()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, []byte(purpose)), nil
}
func (p *AESGCM) decrypt(data []byte, purpose string) ([]byte, error) {
	aead, err := p.cipher()
	if err != nil {
		return nil, err
	}
	size := aead.NonceSize()
	if len(data) < size+aead.Overhead() {
		return nil, errors.New("invalid encrypted data")
	}
	return aead.Open(nil, data[:size], data[size:], []byte(purpose))
}
func (p *AESGCM) Encrypt(value string) ([]byte, []byte, error) {
	indexKey, err := base64.StdEncoding.DecodeString(p.indexKey)
	encryptionKey, encryptionErr := base64.StdEncoding.DecodeString(p.encryptionKey)
	if err != nil || encryptionErr != nil || len(indexKey) != 32 || hmac.Equal(indexKey, encryptionKey) {
		return nil, nil, fault.New(fault.Unavailable, "PII_CONFIGURATION_ERROR", "PII_INDEX_KEY must be a separate base64-encoded 32-byte key.")
	}
	data, err := p.encrypt([]byte(value), "national_id:v1")
	if err != nil {
		return nil, nil, err
	}
	mac := hmac.New(sha256.New, indexKey)
	mac.Write([]byte(value))
	return data, mac.Sum(nil), nil
}
func (p *AESGCM) Decrypt(data []byte) (string, error) {
	plain, err := p.decrypt(data, "national_id:v1")
	if err != nil {
		return "", unreadable(err, "PII_DATA_UNAVAILABLE", "Encrypted personal data cannot be read.")
	}
	return string(plain), nil
}
func (p *AESGCM) Seal(data []byte) ([]byte, error) {
	sealed, err := p.encrypt(data, "idempotency:v1")
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Version    int    `json:"version"`
		Ciphertext []byte `json:"ciphertext"`
	}{1, sealed})
}
func (p *AESGCM) Open(data []byte) ([]byte, error) {
	var envelope struct {
		Version    int    `json:"version"`
		Ciphertext []byte `json:"ciphertext"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, unreadable(err, "IDEMPOTENCY_DATA_UNAVAILABLE", "Stored response cannot be read.")
	}
	if envelope.Version != 1 {
		return nil, fault.New(fault.Unavailable, "IDEMPOTENCY_DATA_UNAVAILABLE", "Stored response has an unsupported format.")
	}
	plain, err := p.decrypt(envelope.Ciphertext, "idempotency:v1")
	if err != nil {
		return nil, unreadable(err, "IDEMPOTENCY_DATA_UNAVAILABLE", "Stored response cannot be read.")
	}
	return plain, nil
}

func unreadable(err error, code, message string) error {
	var failure *fault.Error
	if errors.As(err, &failure) {
		return err
	}
	return fault.New(fault.Unavailable, code, message)
}
