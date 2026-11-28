package policy

import (
	"TMC_MVP/internal/domain/fault"
	"encoding/base64"
)

// Binary keys and hashes use standard, padded base64, as specified by the API.
func Decode32(value string) ([]byte, error) {
	data, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil || len(data) != 32 || base64.StdEncoding.EncodeToString(data) != value {
		return nil, fault.Validation("Expected a base64-encoded 32-byte value.")
	}
	return data, nil
}
