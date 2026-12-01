package middleware

import (
	"TMC_MVP/internal/usecase"
	"crypto/tls"
	"crypto/x509"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestQRCallerUsesVerifiedIdentityOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uri, _ := url.Parse("spiffe://tmc/gates/bd-01")
	other, _ := url.Parse("spiffe://tmc/gates/unknown")
	for _, tc := range []struct {
		name  string
		state *tls.ConnectionState
		allow bool
	}{
		{name: "plain HTTP"},
		{name: "unverified peer", state: &tls.ConnectionState{PeerCertificates: []*x509.Certificate{{URIs: []*url.URL{uri}}}}},
		{name: "unknown identity", state: &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{other}}}}}},
		{name: "verified identity", state: &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{uri}}}}}, allow: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caller, err := QRCaller(`[{"uri":"spiffe://tmc/gates/bd-01","factory_code":"BD","gate_id":"bd-01"}]`)
			if err != nil {
				t.Fatal(err)
			}
			r := gin.New()
			r.POST("/verify", caller, func(c *gin.Context) {
				value, _ := c.Get(QRGateContext)
				gate := value.(usecase.QRGate)
				if gate.FactoryCode != "BD" || gate.GateID != "bd-01" {
					t.Fatal("untrusted scope")
				}
				c.Status(204)
			})
			req := httptest.NewRequest(http.MethodPost, "/verify", nil)
			req.TLS = tc.state
			req.Header.Set("X-Factory", "LA")
			req.Header.Set("X-Gate", "la-01")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if (w.Code == 204) != tc.allow {
				t.Fatalf("unexpected status %d", w.Code)
			}
		})
	}
}

func TestQRCallerConfigurationFailsClosed(t *testing.T) {
	for _, config := range []string{`{}`, `null`, `[] {}`, `[{"uri":"http://tmc/gate","factory_code":"BD","gate_id":"bd-01"}]`,
		`[{"uri":"spiffe://tmc/gate","factory_code":"BD","gate_id":"../bad"}]`,
		`[{"uri":"spiffe://tmc/gate","factory_code":"BD","gate_id":"bd-01","unknown":true}]`,
		`[{"uri":"spiffe://tmc/gate","factory_code":"BD","gate_id":"bd-01"},{"uri":"spiffe://tmc/gate","factory_code":"LA","gate_id":"la-01"}]`} {
		if _, err := QRCaller(config); err == nil {
			t.Fatalf("bad configuration accepted: %s", config)
		}
	}
}
