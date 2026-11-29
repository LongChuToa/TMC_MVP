package security

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"time"

	"TMC_MVP/internal/domain/fault"
)

type JWT struct{ secret []byte }
type tokenClaims struct {
	Subject   string `json:"sub"`
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

func NewTokens(secret string) *JWT { return &JWT{secret: []byte(secret)} }
func (t *JWT) configured() error {
	if len(t.secret) < 32 {
		return fault.New(fault.Unavailable, "AUTH_CONFIGURATION_ERROR", "JWT_SECRET_KEY must contain at least 32 bytes.")
	}
	return nil
}
func (t *JWT) signature(value string) []byte {
	mac := hmac.New(sha256.New, t.secret)
	mac.Write([]byte(value))
	return mac.Sum(nil)
}
func (t *JWT) Issue(accountID string, now time.Time) (string, error) {
	if err := t.configured(); err != nil {
		return "", err
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(tokenClaims{accountID, "tmc-user-qr", "tmc-api", now.Unix(), now.Add(15 * time.Minute).Unix()})
	if err != nil {
		return "", err
	}
	input := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	return input + "." + base64.RawURLEncoding.EncodeToString(t.signature(input)), nil
}
func strictJSON(data []byte, target any) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil {
		return false
	}
	var trailing any
	return decoder.Decode(&trailing) == io.EOF
}
func (t *JWT) Verify(token string, now time.Time) (string, error) {
	if err := t.configured(); err != nil {
		return "", err
	}
	if len(token) > 4096 {
		return "", fault.Unauthenticated
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", fault.Unauthenticated
	}
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fault.Unauthenticated
	}
	var h struct {
		Algorithm string `json:"alg"`
		Type      string `json:"typ"`
	}
	if !strictJSON(header, &h) || h.Algorithm != "HS256" || h.Type != "JWT" {
		return "", fault.Unauthenticated
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, t.signature(parts[0]+"."+parts[1])) {
		return "", fault.Unauthenticated
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fault.Unauthenticated
	}
	var c tokenClaims
	if !strictJSON(payload, &c) || !uuidSubject(c.Subject) || c.Issuer != "tmc-user-qr" || c.Audience != "tmc-api" ||
		c.IssuedAt <= 0 || c.IssuedAt > now.Unix()+30 || c.ExpiresAt <= now.Unix() || c.ExpiresAt-c.IssuedAt != 900 {
		return "", fault.Unauthenticated
	}
	return c.Subject, nil
}
func uuidSubject(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
func (t *JWT) SignCSRF(refresh string) (string, error) {
	if err := t.configured(); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(t.signature("csrf:v1\x00" + refresh)), nil
}
