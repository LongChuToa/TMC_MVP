package qrverification_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func emergencyDecision(t *testing.T, c client, token, reason string) map[string]any {
	t.Helper()
	r := c.call(t, "POST", "/internal/v1/emergency-tokens/verify", map[string]string{"token": token}, 200, nil)
	if r["reason"] != reason || r["allowed"] != (reason == "EMERGENCY_TOKEN_ACCEPTED") {
		t.Fatalf("unexpected emergency decision reason=%v allowed=%v", r["reason"], r["allowed"])
	}
	if reason != "EMERGENCY_TOKEN_ACCEPTED" && (r["employee_id"] != nil || r["key_id"] != nil || r["valid_until"] != nil) {
		t.Fatal("denial leaked grant fields")
	}
	return r
}

func TestEmergencyVerification(t *testing.T) {
	public, hr, gate, la, password := liveClients(t)
	e, username := createEmployee(t, hr, "BD", "EMERGENCY", password)
	employee := public
	employee.token = public.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, 200, nil)["access_token"].(string)
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	device := employee.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": base64.StdEncoding.EncodeToString(pub)}, 201, nil)
	issued := employee.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 5}, 201, nil)["tokens"].([]any)
	public.call(t, "POST", "/internal/v1/emergency-tokens/verify", map[string]string{"token": issued[0].(string)}, 403, nil)
	unknown := tlsClient(t, public.base, os.Getenv("TMC_QR_TLS_DIR"), "unknown")
	unknown.call(t, "POST", "/internal/v1/emergency-tokens/verify", map[string]string{"token": issued[0].(string)}, 403, nil)
	gate.call(t, "POST", "/internal/v1/emergency-tokens/verify", map[string]any{"token": nil}, 400, nil)
	gate.call(t, "POST", "/internal/v1/emergency-tokens/verify", map[string]any{"token": issued[0], "factory_code": "LA"}, 400, nil)
	emergencyDecision(t, la, issued[0].(string), "FACTORY_NOT_ALLOWED")
	emergencyDecision(t, gate, "invalid-token", "EMERGENCY_TOKEN_MALFORMED")
	emergencyDecision(t, gate, base64.RawURLEncoding.EncodeToString(make([]byte, 32)), "EMERGENCY_TOKEN_UNUSABLE")
	first := emergencyDecision(t, gate, issued[0].(string), "EMERGENCY_TOKEN_ACCEPTED")
	if first["employee_id"] != e["employee_id"] || first["key_id"] != device["key_id"] || first["factory_code"] != "BD" || first["gate_id"] != "bd-01" {
		t.Fatal("emergency scope/identity mismatch")
	}
	until, err := time.Parse(time.RFC3339Nano, first["valid_until"].(string))
	if err != nil || until.After(time.Now().Add(31*time.Second)) {
		t.Fatal("emergency grant outlives immediate gate decision window")
	}
	emergencyDecision(t, gate, issued[0].(string), "EMERGENCY_TOKEN_REPLAYED")
	peer := gate
	if endpoint := os.Getenv("TMC_QR_VERIFY_PEER_URL"); endpoint != "" {
		peer = tlsClient(t, strings.TrimRight(endpoint, "/"), os.Getenv("TMC_QR_TLS_DIR"), "bd")
	}
	type outcome struct {
		r      map[string]any
		status int
		err    error
	}
	results := make(chan outcome, 24)
	var workers sync.WaitGroup
	for i := 0; i < 24; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			c := gate
			if i%2 != 0 {
				c = peer
			}
			r, status, err := c.request("POST", "/internal/v1/emergency-tokens/verify", map[string]string{"token": issued[1].(string)}, nil)
			results <- outcome{r, status, err}
		}(i)
	}
	workers.Wait()
	close(results)
	grants := 0
	for o := range results {
		if o.err != nil || o.status != 200 {
			t.Fatalf("emergency concurrent request failed status=%d error=%v", o.status, o.err)
		}
		if o.r["allowed"] == true {
			grants++
		} else if o.r["reason"] != "EMERGENCY_TOKEN_REPLAYED" {
			t.Fatalf("unexpected denial %v", o.r["reason"])
		}
	}
	if grants != 1 {
		t.Fatalf("one token produced %d grants", grants)
	}
	t.Log("mTLS/scope and 24 concurrent emergency presentations: exactly one grant")
	status := func(value string) {
		record := hr.call(t, "GET", "/api/v1/employees/"+e["employee_id"].(string), nil, 200, nil)
		hr.call(t, "POST", "/api/v1/employees/"+e["employee_id"].(string)+"/status", map[string]string{"status": value, "reason": "Emergency eligibility test"}, 200, map[string]string{"If-Match": fmt.Sprintf(`"%.0f"`, record["version"].(float64))})
	}
	status("ON_LEAVE")
	emergencyDecision(t, gate, issued[2].(string), "EMPLOYEE_NOT_ELIGIBLE")
	status("ACTIVE")
	emergencyDecision(t, gate, issued[2].(string), "EMERGENCY_TOKEN_ACCEPTED")
	pub2, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	employee.call(t, "POST", "/api/v1/me/qr-credential/rotate", map[string]string{"public_key": base64.StdEncoding.EncodeToString(pub2)}, 200, nil)
	emergencyDecision(t, gate, issued[3].(string), "EMERGENCY_TOKEN_UNUSABLE")
	newToken := employee.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 1}, 201, nil)["tokens"].([]any)[0].(string)
	hr.call(t, "DELETE", "/api/v1/devices/"+device["device_id"].(string), nil, 204, nil)
	emergencyDecision(t, gate, newToken, "EMERGENCY_TOKEN_UNUSABLE")
	t.Log("Employee eligibility, non-consumption on denial, rotation and device revocation: passed")
}
