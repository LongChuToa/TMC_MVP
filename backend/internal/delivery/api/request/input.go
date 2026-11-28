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

	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	um "TMC_MVP/internal/usecase/usermanagement/model"

	"github.com/gin-gonic/gin"
)

func ReadJSON(c *gin.Context, target any, allowUnknown bool) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" { response.Error(c, fault.Validation("Content-Type must be application/json.")); return false }
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') { response.Error(c, fault.Validation("Expected a JSON object.")); return false }
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil { response.Error(c, fault.Validation("Malformed JSON.")); return false }
		name, ok := key.(string)
		if _, exists := fields[name]; !ok || exists { response.Error(c, fault.Validation("Duplicate JSON fields are not allowed.")); return false }
		var value json.RawMessage
		if decoder.Decode(&value) != nil { response.Error(c, fault.Validation("Malformed JSON or body too large.")); return false }
		fields[name] = value
	}
	if _, err = decoder.Token(); err != nil { response.Error(c, fault.Validation("Malformed JSON.")); return false }
	var trailing any
	if decoder.Decode(&trailing) != io.EOF { response.Error(c, fault.Validation("Only one JSON object is allowed.")); return false }
	// Include even permitted unknown fields in the idempotency fingerprint.
	// Normalize object ordering without converting JSON numbers to float64.
	original, err := json.Marshal(fields)
	if err != nil { response.Error(c, err); return false }
	canonicalDecoder := json.NewDecoder(bytes.NewReader(original))
	canonicalDecoder.UseNumber()
	var normalized any
	if err = canonicalDecoder.Decode(&normalized); err != nil { response.Error(c, err); return false }
	canonical, err := json.Marshal(normalized)
	if err != nil { response.Error(c, err); return false }
	c.Set("canonical_body", json.RawMessage(canonical))
	objectType := reflect.TypeOf(target).Elem()
	if objectType.Kind() == reflect.Struct {
		allowed := map[string]bool{}
		for i := 0; i < objectType.NumField(); i++ { allowed[strings.Split(objectType.Field(i).Tag.Get("json"), ",")[0]] = true }
		for name := range fields {
			if !allowed[name] {
				if !allowUnknown { response.Error(c, fault.Validation("Unknown JSON field: "+name)); return false }
				delete(fields, name)
			}
		}
	}
	data, err := json.Marshal(fields)
	if err != nil { response.Error(c, err); return false }
	if json.Unmarshal(data, target) != nil { response.Error(c, fault.Validation("Invalid JSON field type.")); return false }
	return true
}
func Metadata(c *gin.Context) um.Metadata {
	ip := c.ClientIP()
	if net.ParseIP(ip) == nil { ip = "" }
	agent := c.Request.UserAgent()
	if len(agent) > 255 { agent = agent[:255]; for !utf8.ValidString(agent) { agent = agent[:len(agent)-1] } }
	payload, _ := c.Get("canonical_body")
	canonical, _ := payload.(json.RawMessage)
	return um.Metadata{RequestID: c.Writer.Header().Get("X-Request-Id"), SourceIP: ip,
		UserAgent: agent, IdempotencyKey: c.GetHeader("Idempotency-Key"), Payload: canonical}
}
func ExpectedVersion(c *gin.Context) (int, bool) {
	value := c.GetHeader("If-Match")
	if len(value) < 3 || value[0] != '"' || value[len(value)-1] != '"' { response.Error(c, fault.Validation("If-Match must contain a quoted positive version.")); return 0, false }
	version, err := strconv.ParseInt(value[1:len(value)-1], 10, 32)
	if err != nil || version < 1 || value != strconv.Quote(strconv.FormatInt(version, 10)) { response.Error(c, fault.Validation("Invalid If-Match version.")); return 0, false }
	return int(version), true
}
func PageLimit(c *gin.Context) (int, bool) {
	query, queryErr := url.ParseQuery(c.Request.URL.RawQuery)
	if queryErr != nil { response.Error(c, fault.Validation("Malformed query parameters.")); return 0, false }
	for _, values := range query { if len(values) != 1 { response.Error(c, fault.Validation("Repeated query parameters are not allowed.")); return 0, false } }
	if _, present := query["limit"]; !present { return 50, true }
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit < 1 || limit > 100 { response.Error(c, fault.Validation("limit must be between 1 and 100.")); return 0, false }
	return limit, true
}
func NoBody(c *gin.Context) bool {
	if c.Request.ContentLength == 0 { return true }
	response.Error(c, fault.Validation("This operation does not accept a request body."))
	return false
}
