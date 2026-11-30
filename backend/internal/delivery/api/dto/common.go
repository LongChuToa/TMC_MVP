// Package dto defines HTTP payloads from docs/openapi.yaml.
// Objects whose properties are unspecified in the OpenAPI draft remain maps.
package dto

type Object map[string]any

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}
