package qr_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestEmergencyStatusContract(t *testing.T) {
	endpoint := os.Getenv("TMC_INTEGRATION_URL")
	if endpoint == "" {
		t.Skip("Requires disposable integration API")
	}
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		t.Fatal("SEED_PASSWORD required")
	}
	base := api{url: endpoint}
	// Reuse the normal client setup, with an explicit timeout.
	base.http = &http.Client{Timeout: 15 * time.Second}
	hr := login(t, base, "binh.tran", password)
	a, username := create(t, hr, "BD", password)
	owner := login(t, base, username, password)
	b, otherName := create(t, hr, "BD", password)
	other := login(t, base, otherName, password)
	owner.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": freshKey(t)}, 201)
	key := unique(t)
	issued := owner.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 2}, 201, map[string]string{"Idempotency-Key": key})
	replay := owner.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 2}, 201, map[string]string{"Idempotency-Key": key})
	tokens := issued.data["tokens"].([]any)
	if tokens[0] != replay.data["tokens"].([]any)[0] {
		t.Fatal("Legacy issuance replay changed")
	}
	page := owner.call(t, "GET", "/api/v1/me/emergency-tokens", nil, 200)
	if page.data["live_count"] != float64(2) || page.data["available_slots"] != float64(3) {
		t.Fatal("Incorrect capacity")
	}
	items := page.data["items"].([]any)
	if len(items) != 2 {
		t.Fatal("Incorrect metadata count")
	}
	expected := map[string]bool{}
	for _, raw := range tokens {
		sum := sha256.Sum256([]byte(raw.(string)))
		expected[hex.EncodeToString(sum[:])] = true
	}
	for _, value := range items {
		item := value.(map[string]any)
		if !expected[item["token_hash"].(string)] || item["expires_at"] == nil || item["status"] != "ISSUED" {
			t.Fatal("Metadata mismatch")
		}
		if item["token"] != nil {
			t.Fatal("Raw secret exposed")
		}
	}
	scoped := other.call(t, "GET", "/api/v1/me/emergency-tokens", nil, 200)
	if len(scoped.data["items"].([]any)) != 0 {
		t.Fatal("Cross-employee metadata leak")
	}
	owner.call(t, "POST", "/api/v1/me/qr-credential/rotate", map[string]string{"public_key": freshKey(t)}, 200)
	revoked := owner.call(t, "GET", "/api/v1/me/emergency-tokens", nil, 200)
	if revoked.data["live_count"] != float64(0) || revoked.data["available_slots"] != float64(5) {
		t.Fatal("Revocation capacity mismatch")
	}
	for _, value := range revoked.data["items"].([]any) {
		if value.(map[string]any)["status"] != "REVOKED" {
			t.Fatal("Stale token state")
		}
	}
	statusEmployee := a.data["employee_id"].(string)
	status(t, hr, statusEmployee, "TERMINATED")
	status(t, hr, b.data["employee_id"].(string), "TERMINATED")
}
