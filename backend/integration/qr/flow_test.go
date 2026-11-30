// These checks call a real, explicitly configured development API and database.
// They do not implement or simulate a QR validator.
package qr_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type api struct {
	url, token string
	http       *http.Client
}

type reply struct {
	data   map[string]any
	header http.Header
}

func (a api) call(t *testing.T, method, path string, input any, status int, headers ...map[string]string) reply {
	t.Helper()
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, a.url+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	for _, values := range headers {
		for key, value := range values {
			req.Header.Set(key, value)
		}
	}
	res, err := a.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		t.Fatal(err)
	}
	result := reply{header: res.Header, data: map[string]any{}}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &result.data); err != nil {
			t.Fatalf("%s %s: response is not a JSON object", method, path)
		}
	}
	if res.StatusCode != status {
		// Never print bodies: login, PII and emergency responses contain secrets.
		code := ""
		if detail, ok := result.data["error"].(map[string]any); ok {
			code, _ = detail["code"].(string)
		}
		t.Fatalf("%s %s: status %d, want %d (code=%s, request_id=%s)", method, path, res.StatusCode, status, code, res.Header.Get("X-Request-Id"))
	}
	return result
}

func field(t *testing.T, r reply, key string) string {
	t.Helper()
	value, ok := r.data[key].(string)
	if !ok || value == "" {
		t.Fatalf("Missing string field %s", key)
	}
	return value
}

func unique(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value[:])
}

func freshKey(t *testing.T) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(public)
}

func login(t *testing.T, base api, username, password string) api {
	t.Helper()
	r := base.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, 200)
	base.token = field(t, r, "access_token")
	return base
}

func create(t *testing.T, hr api, factory, password string) (reply, string) {
	t.Helper()
	var value [4]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	code := fmt.Sprintf("TMC-%s-%06d", factory, binary.BigEndian.Uint32(value[:])%900000+100000)
	username := "qr-integration-" + unique(t)
	body := map[string]string{"employee_code": code, "factory_code": factory, "full_name": "QR integration employee", "hired_on": "2020-01-01", "username": username, "password": password}
	headers := map[string]string{"Idempotency-Key": unique(t)}
	r := hr.call(t, "POST", "/api/v1/employees", body, 201, headers)
	replay := hr.call(t, "POST", "/api/v1/employees", body, 201, headers)
	if field(t, r, "employee_id") != field(t, replay, "employee_id") || field(t, r, "account_id") != field(t, replay, "account_id") {
		t.Fatal("Create replay changed identity")
	}
	return r, username
}

func metadata(t *testing.T, r reply) {
	t.Helper()
	if field(t, r, "algorithm") != "ED25519" || r.data["token_ttl_seconds"] != float64(30) {
		t.Fatal("Incorrect algorithm or QR TTL")
	}
	expiry, err := time.Parse(time.RFC3339Nano, field(t, r, "not_after"))
	if err != nil {
		t.Fatal(err)
	}
	remaining := time.Until(expiry)
	if remaining < 90*24*time.Hour-time.Minute || remaining > 90*24*time.Hour+time.Minute {
		t.Fatal("Credential lifetime differs from 90 days")
	}
	for _, forbidden := range []string{"private_key", "signature", "nonce", "public_key"} {
		if _, found := r.data[forbidden]; found {
			t.Fatalf("Metadata unexpectedly contains %s", forbidden)
		}
	}
}

func status(t *testing.T, hr api, employeeID, state string) {
	t.Helper()
	path := "/api/v1/employees/" + employeeID
	current := hr.call(t, "GET", path, nil, 200)
	body := map[string]string{"status": state, "reason": "QR integration check"}
	if state == "TERMINATED" {
		body["terminated_on"] = time.Now().UTC().Format("2006-01-02")
	}
	hr.call(t, "POST", path+"/status", body, 200, map[string]string{"If-Match": current.header.Get("ETag"), "Idempotency-Key": unique(t)})
}

func TestAdminEmployeeQRFlow(t *testing.T) {
	endpoint := strings.TrimRight(os.Getenv("TMC_INTEGRATION_URL"), "/")
	if endpoint == "" {
		t.Skip("Set TMC_INTEGRATION_URL and SEED_PASSWORD to run against a disposable development API")
	}
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		t.Fatal("SEED_PASSWORD is required")
	}
	base := api{url: endpoint, http: &http.Client{Timeout: 15 * time.Second}}
	if caFile := os.Getenv("TMC_INTEGRATION_CA_FILE"); caFile != "" {
		data, err := os.ReadFile(caFile)
		if err != nil {
			t.Fatal(err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(data) {
			t.Fatal("Invalid integration CA")
		}
		transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}}
		t.Cleanup(transport.CloseIdleConnections)
		base.http.Transport = transport
	}
	base.call(t, "GET", "/health/ready", nil, 200)
	origin := os.Getenv("TMC_SWAGGER_ORIGIN")
	if origin == "" {
		origin = "http://localhost:8080"
	}
	preflight := base.call(t, "OPTIONS", "/api/v1/me/devices", nil, 204, map[string]string{"Origin": origin, "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "Authorization,Content-Type,Idempotency-Key"})
	if preflight.header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatal("Swagger origin is not allowed")
	}
	base.call(t, "GET", "/api/v1/me/qr-credential", nil, 401)
	base.call(t, "GET", "/api/v1/me/profile", nil, 401)
	admin := login(t, base, "an.nguyen", password)
	hr := login(t, base, "binh.tran", password)
	// Existing RBAC intentionally separates system administration and HR.
	a, usernameA := create(t, hr, "BD", password)
	b, usernameB := create(t, hr, "LA", password)
	idA, idB := field(t, a, "employee_id"), field(t, b, "employee_id")
	accountA := field(t, a, "account_id")
	employeeA := login(t, base, usernameA, password)
	employeeB := login(t, base, usernameB, password)
	selfA := employeeA.call(t, "GET", "/api/v1/me/profile?employee_id="+idB, nil, 200)
	selfB := employeeB.call(t, "GET", "/api/v1/me/profile", nil, 200)
	if field(t, selfA, "employee_id") != idA || field(t, selfB, "employee_id") != idB || selfA.header.Get("ETag") != a.header.Get("ETag") {
		t.Fatal("Self profile identity or version did not match the authenticated employee")
	}
	status(t, hr, idB, "ON_LEAVE")
	employeeB.call(t, "GET", "/api/v1/me/profile", nil, 200)
	status(t, hr, idB, "ACTIVE")
	t.Log("Admin/HR login, two employees and idempotent account creation: passed")

	pathA, pathB := "/api/v1/employees/"+idA, "/api/v1/employees/"+idB
	hr.call(t, "GET", "/api/v1/employees?factory=BD&limit=10", nil, 200)
	patch := map[string]string{"department": "Integration"}
	hr.call(t, "PATCH", pathA, patch, 200, map[string]string{"If-Match": a.header.Get("ETag")})
	hr.call(t, "PATCH", pathA, patch, 409, map[string]string{"If-Match": a.header.Get("ETag")})
	employeeA.call(t, "GET", pathA, nil, 403)
	grantHeaders := map[string]string{"Idempotency-Key": unique(t)}
	grantBody := map[string]string{"role_code": "SUPERVISOR", "factory_code": "BD"}
	grant := admin.call(t, "POST", "/api/v1/accounts/"+accountA+"/roles", grantBody, 201, grantHeaders)
	grantReplay := admin.call(t, "POST", "/api/v1/accounts/"+accountA+"/roles", grantBody, 201, grantHeaders)
	if field(t, grant, "grant_id") != field(t, grantReplay, "grant_id") {
		t.Fatal("Role replay changed grant")
	}
	employeeA.call(t, "GET", pathA, nil, 200)
	employeeA.call(t, "GET", pathB, nil, 403)
	admin.call(t, "DELETE", "/api/v1/accounts/"+accountA+"/roles/"+field(t, grant, "grant_id"), nil, 204)
	employeeA.call(t, "GET", pathA, nil, 403)
	admin.call(t, "POST", "/api/v1/accounts/"+accountA+"/unlock", nil, 204, map[string]string{"Idempotency-Key": unique(t)})
	t.Log("Profile update, stale version rejection, factory-scoped role grant/revoke and unlock: passed")

	fingerprintA, fingerprintB := freshKey(t), freshKey(t)
	registration := map[string]string{"platform": "WEB_PWA", "public_key": freshKey(t), "fingerprint_hash": fingerprintA}
	enrollHeaders := map[string]string{"Idempotency-Key": unique(t)}
	registeredA := employeeA.call(t, "POST", "/api/v1/me/devices", registration, 201, enrollHeaders)
	metadata(t, registeredA)
	replayedA := employeeA.call(t, "POST", "/api/v1/me/devices", registration, 201, enrollHeaders)
	if field(t, registeredA, "device_id") != field(t, replayedA, "device_id") || field(t, registeredA, "key_id") != field(t, replayedA, "key_id") {
		t.Fatal("Device replay changed credential")
	}
	registeredB := employeeB.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": freshKey(t), "fingerprint_hash": fingerprintB}, 201)
	metadata(t, registeredB)
	gotA := employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 200)
	metadata(t, gotA)
	if field(t, gotA, "key_id") != field(t, registeredA, "key_id") || field(t, gotA, "key_id") == field(t, registeredB, "key_id") {
		t.Fatal("Self-service credential belongs to the wrong employee")
	}
	employeeA.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": freshKey(t), "fingerprint_hash": fingerprintB}, 409)
	if field(t, employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 200), "key_id") != field(t, registeredA, "key_id") {
		t.Fatal("Rejected enrollment changed the active key")
	}
	t.Log("Device registration/replay, per-employee metadata, 30-second TTL, 90-day expiry and duplicate binding rejection: passed")

	emergencyHeaders := map[string]string{"Idempotency-Key": unique(t)}
	tokens := employeeA.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 2}, 201, emergencyHeaders)
	tokensReplay := employeeA.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 2}, 201, emergencyHeaders)
	first, _ := json.Marshal(tokens.data["tokens"])
	second, _ := json.Marshal(tokensReplay.data["tokens"])
	items, ok := tokens.data["tokens"].([]any)
	if !ok || len(items) != 2 || !bytes.Equal(first, second) {
		t.Fatal("Emergency issuance/replay mismatch")
	}
	rotateBody := map[string]string{"public_key": freshKey(t)}
	rotateHeaders := map[string]string{"Idempotency-Key": unique(t)}
	rotated := employeeA.call(t, "POST", "/api/v1/me/qr-credential/rotate", rotateBody, 200, rotateHeaders)
	rotatedReplay := employeeA.call(t, "POST", "/api/v1/me/qr-credential/rotate", rotateBody, 200, rotateHeaders)
	if field(t, rotated, "key_id") == field(t, registeredA, "key_id") || field(t, rotated, "key_id") != field(t, rotatedReplay, "key_id") {
		t.Fatal("Rotation or rotation replay mismatch")
	}
	employeeA.call(t, "POST", "/api/v1/me/qr-credential/rotate", map[string]string{"public_key": freshKey(t)}, 422, rotateHeaders)
	if field(t, employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 200), "key_id") != field(t, rotated, "key_id") {
		t.Fatal("Metadata did not follow rotation")
	}
	admin.call(t, "DELETE", "/api/v1/devices/"+field(t, registeredA, "device_id"), nil, 204)
	employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 404)
	newDevice := employeeA.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": freshKey(t), "fingerprint_hash": fingerprintA}, 201)
	if field(t, newDevice, "device_id") == field(t, registeredA, "device_id") {
		t.Fatal("Replacement reused revoked device")
	}
	t.Log("Emergency replay, key rotation/replay, reused idempotency key rejection and device revocation/re-enrollment: passed")

	status(t, hr, idA, "SUSPENDED")
	employeeA.call(t, "GET", "/api/v1/me/profile", nil, 401)
	employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 403)
	status(t, hr, idA, "ACTIVE")
	employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 404)
	audit := admin.call(t, "GET", pathA+"/audit?limit=100", nil, 200)
	auditBytes, _ := json.Marshal(audit.data["items"])
	if !bytes.Contains(auditBytes, []byte("QR_CREDENTIAL.ROTATE")) || !bytes.Contains(auditBytes, []byte("DEVICE.REVOKE")) {
		t.Fatal("Expected QR audit actions are missing")
	}
	status(t, hr, idA, "TERMINATED")
	employeeA.call(t, "GET", "/api/v1/me/profile", nil, 401)
	employeeA.call(t, "GET", "/api/v1/me/qr-credential", nil, 401)
	base.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": usernameA, "password": password}, 401)
	status(t, hr, idB, "TERMINATED")
	t.Log("Suspension/reactivation, revocation persistence, audit and terminated-account rejection: passed")
}
