package request

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
)

func jsonDecoder(c *gin.Context, maxBytes int64) (*json.Decoder, bool) {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		response.Error(c, fault.Validation("Content-Type must be application/json."))
		return nil, false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	decoder.UseNumber()
	return decoder, true
}

// Both object requests and Edge array items follow the same duplicate-field rule.
func readObject(d *json.Decoder) (map[string]any, error) {
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fault.Validation("Expected a JSON object.")
	}
	fields := map[string]any{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, fault.Validation("Malformed JSON.")
		}
		name, ok := key.(string)
		if _, exists := fields[name]; !ok || exists {
			return nil, fault.Validation("Duplicate JSON fields are not allowed.")
		}
		var value any
		if d.Decode(&value) != nil {
			return nil, fault.Validation("Malformed JSON or body too large.")
		}
		fields[name] = value
	}
	if _, err = d.Token(); err != nil {
		return nil, fault.Validation("Malformed JSON.")
	}
	return fields, nil
}

// Edge reports are arrays, unlike the object bodies accepted by ReadJSON.
func ReadJSONArray(c *gin.Context, target any, maxItems int) bool {
	d, ok := jsonDecoder(c, 256<<10)
	if !ok {
		return false
	}
	token, err := d.Token()
	if err != nil || token != json.Delim('[') {
		response.Error(c, fault.Validation("Expected a JSON array."))
		return false
	}
	items := []map[string]any{}
	for d.More() {
		if len(items) >= maxItems {
			response.Error(c, fault.Validation("Too many array items."))
			return false
		}
		item, err := readObject(d)
		if err != nil {
			response.Error(c, err)
			return false
		}
		items = append(items, item)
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

func ReadJSON(c *gin.Context, target any, allowUnknown bool) bool {
	decoder, ok := jsonDecoder(c, 64<<10)
	if !ok {
		return false
	}
	fields, err := readObject(decoder)
	if err != nil {
		response.Error(c, err)
		return false
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		response.Error(c, fault.Validation("Only one JSON object is allowed."))
		return false
	}
	// Retain unknown fields and exact numbers in the idempotency fingerprint.
	canonical, err := json.Marshal(fields)
	if err != nil {
		response.Error(c, err)
		return false
	}
	c.Set("canonical_body", json.RawMessage(canonical))
	objectType := reflect.TypeOf(target).Elem()
	if objectType.Kind() == reflect.Struct {
		allowed := map[string]bool{}
		for i := 0; i < objectType.NumField(); i++ {
			allowed[strings.Split(objectType.Field(i).Tag.Get("json"), ",")[0]] = true
		}
		for name := range fields {
			if !allowed[name] {
				if !allowUnknown {
					response.Error(c, fault.Validation("Unknown JSON field: "+name))
					return false
				}
				delete(fields, name)
			}
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		response.Error(c, err)
		return false
	}
	if json.Unmarshal(data, target) != nil {
		response.Error(c, fault.Validation("Invalid JSON field type."))
		return false
	}
	return true
}
func Metadata(c *gin.Context) usecase.Metadata {
	ip := c.ClientIP()
	if net.ParseIP(ip) == nil {
		ip = ""
	}
	agent := c.Request.UserAgent()
	if len(agent) > 255 {
		agent = agent[:255]
		for !utf8.ValidString(agent) {
			agent = agent[:len(agent)-1]
		}
	}
	payload, _ := c.Get("canonical_body")
	canonical, _ := payload.(json.RawMessage)
	return usecase.Metadata{RequestID: c.Writer.Header().Get("X-Request-Id"), SourceIP: ip,
		UserAgent: agent, IdempotencyKey: c.GetHeader("Idempotency-Key"), Payload: canonical}
}
func ExpectedVersion(c *gin.Context) (int, bool) {
	value := c.GetHeader("If-Match")
	if len(value) < 3 || value[0] != '"' || value[len(value)-1] != '"' {
		response.Error(c, fault.Validation("If-Match must contain a quoted positive version."))
		return 0, false
	}
	version, err := strconv.ParseInt(value[1:len(value)-1], 10, 32)
	if err != nil || version < 1 || value != strconv.Quote(strconv.FormatInt(version, 10)) {
		response.Error(c, fault.Validation("Invalid If-Match version."))
		return 0, false
	}
	return int(version), true
}
func PageLimit(c *gin.Context) (int, bool) {
	query, queryErr := url.ParseQuery(c.Request.URL.RawQuery)
	if queryErr != nil {
		response.Error(c, fault.Validation("Malformed query parameters."))
		return 0, false
	}
	for _, values := range query {
		if len(values) != 1 {
			response.Error(c, fault.Validation("Repeated query parameters are not allowed."))
			return 0, false
		}
	}
	if _, present := query["limit"]; !present {
		return 50, true
	}
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit < 1 || limit > 100 {
		response.Error(c, fault.Validation("limit must be between 1 and 100."))
		return 0, false
	}
	return limit, true
}
func NoBody(c *gin.Context) bool {
	if c.Request.ContentLength == 0 {
		return true
	}
	response.Error(c, fault.Validation("This operation does not accept a request body."))
	return false
}
