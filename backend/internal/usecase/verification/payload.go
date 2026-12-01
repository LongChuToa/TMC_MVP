package verification

import (
	"TMC_MVP/internal/usecase"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxPayloadBytes = 2048

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,32}$`)
var secondsPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
var gatePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type payload struct {
	EmployeeID, KeyID, Nonce, Signature string
	IssuedAt, ExpiresAt                 int64
	nonce, signature                    []byte
}

func decodePayload(raw string) (payload, error) {
	var p payload
	bad := fmt.Errorf("invalid QR payload")
	if len(raw) > MaxPayloadBytes || !utf8.ValidString(raw) {
		return p, bad
	}
	d := json.NewDecoder(strings.NewReader(raw))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return p, bad
	}
	fields := make(map[string]json.RawMessage, 7)
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return p, bad
		}
		name, ok := t.(string)
		if _, exists := fields[name]; !ok || exists {
			return p, bad
		}
		switch name {
		case "version", "employee_id", "key_id", "issued_at", "expires_at", "nonce", "signature":
		default:
			return p, bad
		}
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return p, bad
		}
		fields[name] = value
	}
	if t, err = d.Token(); err != nil || t != json.Delim('}') || len(fields) != 7 {
		return p, bad
	}
	var extra any
	if d.Decode(&extra) != io.EOF || string(bytes.TrimSpace(fields["version"])) != "1" {
		return p, bad
	}
	for name, target := range map[string]*string{"employee_id": &p.EmployeeID, "key_id": &p.KeyID, "nonce": &p.Nonce, "signature": &p.Signature} {
		if json.Unmarshal(fields[name], target) != nil {
			return p, bad
		}
	}
	if !usecase.ValidUUID(p.EmployeeID) || !keyPattern.MatchString(p.KeyID) {
		return p, bad
	}
	for name, target := range map[string]*int64{"issued_at": &p.IssuedAt, "expires_at": &p.ExpiresAt} {
		value := string(bytes.TrimSpace(fields[name]))
		if !secondsPattern.MatchString(value) {
			return p, bad
		}
		*target, err = strconv.ParseInt(value, 10, 64)
		if err != nil || *target > 9007199254740991 {
			return p, bad
		}
	}
	p.nonce, err = canonicalURL(p.Nonce, 16)
	if err != nil {
		return p, bad
	}
	p.signature, err = canonicalURL(p.Signature, 64)
	if err != nil {
		return p, bad
	}
	return p, nil
}

func canonicalURL(value string, size int) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(decoded) != size || base64.RawURLEncoding.EncodeToString(decoded) != value {
		return nil, fmt.Errorf("invalid QR encoding")
	}
	return decoded, nil
}

func (p payload) signingBytes() []byte {
	// All string values have already been limited to ASCII characters that
	// require no escaping. Preserve their exact case and representation.
	return []byte(fmt.Sprintf(`{"employee_id":"%s","expires_at":%d,"issued_at":%d,"key_id":"%s","nonce":"%s","version":1}`,
		p.EmployeeID, p.ExpiresAt, p.IssuedAt, p.KeyID, p.Nonce))
}
