package request

import (
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"mime"
	"net/http"
)

// Edge reports are arrays, unlike the object bodies accepted by ReadJSON.
func ReadJSONArray(c *gin.Context, target any, maxItems int) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		response.Error(c, fault.Validation("Content-Type must be application/json."))
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10))
	token, err := d.Token()
	if err != nil || token != json.Delim('[') {
		response.Error(c, fault.Validation("Expected a JSON array."))
		return false
	}
	items := []json.RawMessage{}
	for d.More() {
		if len(items) >= maxItems {
			response.Error(c, fault.Validation("Too many array items."))
			return false
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil || !uniqueObject(raw) {
			response.Error(c, fault.Validation("Expected objects without duplicate JSON fields."))
			return false
		}
		items = append(items, raw)
	}
	if _, err = d.Token(); err != nil {
		response.Error(c, fault.Validation("Malformed JSON array."))
		return false
	}
	var trailing any
	if d.Decode(&trailing) != io.EOF || len(items) == 0 {
		response.Error(c, fault.Validation("Expected one non-empty JSON array."))
		return false
	}
	data, err := json.Marshal(items)
	if err != nil {
		response.Error(c, err)
		return false
	}
	strict := json.NewDecoder(bytes.NewReader(data))
	strict.DisallowUnknownFields()
	if strict.Decode(target) != nil {
		response.Error(c, fault.Validation("Invalid or unknown JSON field."))
		return false
	}
	c.Set("canonical_body", json.RawMessage(data))
	return true
}
func uniqueObject(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return false
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
