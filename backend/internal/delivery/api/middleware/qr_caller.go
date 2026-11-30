package middleware

import (
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"net/url"
	"regexp"
	"strings"
)

const QRGateContext = "qr_verified_gate"

// QRCaller binds a verified certificate's URI SAN to one configured gate.
// Empty configuration denies all callers; headers and body cannot set scope.
func QRCaller(configuration string) (gin.HandlerFunc, error) {
	type entry struct {
		URI         string `json:"uri"`
		FactoryCode string `json:"factory_code"`
		GateID      string `json:"gate_id"`
	}
	entries := []entry{}
	if strings.TrimSpace(configuration) == "" {
		configuration = "[]"
	}
	d := json.NewDecoder(strings.NewReader(configuration))
	d.DisallowUnknownFields()
	if err := d.Decode(&entries); err != nil {
		return nil, fmt.Errorf("QR_GATE_CLIENTS must be a JSON array of URI/factory/gate bindings")
	}
	if entries == nil {
		return nil, fmt.Errorf("QR_GATE_CLIENTS must be a JSON array")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("QR_GATE_CLIENTS must contain one JSON array")
	}
	bindings := make(map[string]usecase.QRGate, len(entries))
	gatePattern := regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	for _, e := range entries {
		u, err := url.Parse(e.URI)
		if err != nil || u.Scheme != "spiffe" || u.Host == "" || u.Path == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			!usecase.ValidFactoryCode(e.FactoryCode) || !gatePattern.MatchString(e.GateID) {
			return nil, fmt.Errorf("invalid QR_GATE_CLIENTS URI/factory/gate binding")
		}
		if _, duplicate := bindings[e.URI]; duplicate {
			return nil, fmt.Errorf("duplicate QR_GATE_CLIENTS URI")
		}
		bindings[e.URI] = usecase.QRGate{FactoryCode: e.FactoryCode, GateID: e.GateID}
	}
	return func(c *gin.Context) {
		state := c.Request.TLS
		if state == nil || len(state.VerifiedChains) == 0 || len(state.VerifiedChains[0]) == 0 {
			response.Error(c, fault.Denied)
			return
		}
		var gate usecase.QRGate
		matches := 0
		for _, uri := range state.VerifiedChains[0][0].URIs {
			if candidate, ok := bindings[uri.String()]; ok {
				gate, matches = candidate, matches+1
			}
		}
		if matches != 1 {
			response.Error(c, fault.Denied)
			return
		}
		c.Set(QRGateContext, gate)
		c.Next()
	}, nil
}
