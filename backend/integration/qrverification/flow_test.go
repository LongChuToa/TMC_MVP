// These tests require an explicitly configured disposable TLS API/database.
// They exercise M1 decisions, not gate hardware or attendance processing.
package qrverification_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type client struct {
	base  string
	http  *http.Client
	token string
}

func (c client) request(method, path string, body any, headers map[string]string) (map[string]any, int, error) {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
	}
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	result := map[string]any{}
	data, err = io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return nil, response.StatusCode, err
	}
	if len(data) > 0 {
		err = json.Unmarshal(data, &result)
	}
	return result, response.StatusCode, err
}

func (c client) call(t *testing.T, method, path string, body any, status int, headers map[string]string) map[string]any {
	t.Helper()
	result, code, err := c.request(method, path, body, headers)
	if err != nil || code != status {
		t.Fatalf("%s %s: status=%d expected=%d error=%v (response omitted)", method, path, code, status, err)
	}
	return result
}

func tlsClient(t *testing.T, base, dir, identity string) client {
	t.Helper()
	ca, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		t.Fatal("invalid test CA")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}
	if identity != "" {
		cert, err := tls.LoadX509KeyPair(filepath.Join(dir, identity+".crt"), filepath.Join(dir, identity+".key"))
		if err != nil {
			t.Fatal(err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	transport := &http.Transport{TLSClientConfig: cfg}
	t.Cleanup(transport.CloseIdleConnections)
	return client{base: base, http: &http.Client{Transport: transport, Timeout: 10 * time.Second}}
}

func sign(t *testing.T, employee, key string, private ed25519.PrivateKey, issued int64, ttl int64) string {
	t.Helper()
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(nonce)
	text := fmt.Sprintf(`{"employee_id":"%s","expires_at":%d,"issued_at":%d,"key_id":"%s","nonce":"%s","version":1}`, employee, issued+ttl, issued, key, n)
	outer := map[string]any{"version": 1, "employee_id": employee, "key_id": key, "issued_at": issued, "expires_at": issued + ttl, "nonce": n,
		"signature": base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, []byte(text)))}
	data, err := json.Marshal(outer)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func checkDecision(t *testing.T, c client, raw, reason string) map[string]any {
	t.Helper()
	result := c.call(t, "POST", "/internal/v1/qr/verify", map[string]string{"qr_payload": raw}, 200, nil)
	if result["reason"] != reason || result["allowed"] != (reason == "QR_ACCEPTED") {
		t.Fatalf("unexpected decision reason=%v allowed=%v", result["reason"], result["allowed"])
	}
	if result["verification_id"] == "" || result["request_id"] == "" {
		t.Fatal("missing decision identifiers")
	}
	if reason != "QR_ACCEPTED" && (result["valid_until"] != nil || result["employee_id"] != nil || result["key_id"] != nil) {
		t.Fatal("denial contained grant fields")
	}
	return result
}

func TestM1QRVerification(t *testing.T) {
	base := strings.TrimRight(os.Getenv("TMC_QR_VERIFY_URL"), "/")
	if base == "" {
		t.Skip("Set TMC_QR_VERIFY_URL, TMC_QR_TLS_DIR and SEED_PASSWORD for a disposable TLS stack")
	}
	dir, password := os.Getenv("TMC_QR_TLS_DIR"), os.Getenv("SEED_PASSWORD")
	if dir == "" || password == "" {
		t.Fatal("TLS fixture directory and SEED_PASSWORD required")
	}
	public := tlsClient(t, base, dir, "")
	gate := tlsClient(t, base, dir, "bd")
	otherFactory := tlsClient(t, base, dir, "la")
	unknown := tlsClient(t, base, dir, "unknown")
	public.call(t, "POST", "/internal/v1/qr/verify", map[string]string{"qr_payload": "{}"}, 403, nil)
	unknown.call(t, "POST", "/internal/v1/qr/verify", map[string]string{"qr_payload": "{}"}, 403, nil)
	gate.call(t, "POST", "/internal/v1/qr/verify", map[string]any{"qr_payload": "{}", "factory_code": "LA"}, 400, nil)
	gate.call(t, "POST", "/internal/v1/qr/verify", map[string]any{"qr_payload": nil}, 400, nil)
	gate.call(t, "POST", "/internal/v1/qr/verify", map[string]any{}, 400, nil)
	login := public.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "binh.tran", "password": password}, 200, nil)
	hr := public
	hr.token = login["access_token"].(string)
	code := "TMC-BD-" + fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	username := "verify-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	e := hr.call(t, "POST", "/api/v1/employees", map[string]string{"employee_code": code, "factory_code": "BD", "full_name": "QR verification integration",
		"hired_on": "2026-01-01", "username": username, "password": password}, 201, nil)
	employeeID := e["employee_id"].(string)
	login = public.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, 200, nil)
	employee := public
	employee.token = login["access_token"].(string)
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	registration := employee.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": base64.StdEncoding.EncodeToString(pub)}, 201, nil)
	keyID := registration["key_id"].(string)
	raw := sign(t, employeeID, keyID, private, time.Now().Unix(), 30)
	checkDecision(t, otherFactory, raw, "FACTORY_NOT_ALLOWED")
	accepted := checkDecision(t, gate, raw, "QR_ACCEPTED")
	if accepted["factory_code"] != "BD" || accepted["gate_id"] != "bd-01" || accepted["employee_id"] != employeeID {
		t.Fatal("wrong gate/employee binding")
	}
	checkDecision(t, gate, raw, "QR_REPLAYED")
	raw = sign(t, employeeID, keyID, private, time.Now().Unix(), 30)
	var changed map[string]any
	_ = json.Unmarshal([]byte(raw), &changed)
	changed["nonce"] = "AAECAwQFBgcICQoLDA0ODw"
	bad, _ := json.Marshal(changed)
	checkDecision(t, gate, string(bad), "QR_INVALID_SIGNATURE")
	checkDecision(t, gate, raw, "QR_ACCEPTED")
	checkDecision(t, gate, strings.Replace(raw, `"version":1`, `"version":1,"version":1`, 1), "QR_MALFORMED")
	checkDecision(t, gate, sign(t, employeeID, keyID, private, time.Now().Unix()-31, 30), "QR_EXPIRED")
	checkDecision(t, gate, sign(t, employeeID, keyID, private, time.Now().Unix()+60, 30), "QR_NOT_YET_VALID")
	checkDecision(t, gate, sign(t, employeeID, keyID, private, time.Now().Unix(), 31), "QR_INVALID_LIFETIME")
	checkDecision(t, gate, sign(t, employeeID, "unknown-key", private, time.Now().Unix(), 30), "QR_KEY_UNUSABLE")
	t.Log("TLS caller/scope, contract, signature, time and atomic replay: passed")

	peer := gate
	if other := os.Getenv("TMC_QR_VERIFY_PEER_URL"); other != "" {
		peer = tlsClient(t, strings.TrimRight(other, "/"), dir, "bd")
	}
	raw = sign(t, employeeID, keyID, private, time.Now().Unix(), 30)
	type outcome struct {
		result map[string]any
		status int
		err    error
	}
	results := make(chan outcome, 24)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := gate
			if i%2 == 1 {
				c = peer
			}
			r, status, err := c.request("POST", "/internal/v1/qr/verify", map[string]string{"qr_payload": raw}, nil)
			results <- outcome{r, status, err}
		}(i)
	}
	wg.Wait()
	close(results)
	grants := 0
	for result := range results {
		if result.err != nil || result.status != 200 {
			t.Fatalf("concurrent request failed status=%d error=%v", result.status, result.err)
		}
		if result.result["allowed"] == true {
			grants++
		} else if result.result["reason"] != "QR_REPLAYED" {
			t.Fatalf("unexpected concurrent denial %v", result.result["reason"])
		}
	}
	if grants != 1 {
		t.Fatalf("same nonce produced %d grants", grants)
	}
	t.Log("24 concurrent requests through shared nonce storage: exactly one grant")

	pub2, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	employee.call(t, "POST", "/api/v1/me/qr-credential/rotate", map[string]string{"public_key": base64.StdEncoding.EncodeToString(pub2)}, 200, nil)
	checkDecision(t, gate, sign(t, employeeID, keyID, private, time.Now().Unix(), 30), "QR_KEY_UNUSABLE")
	pub3, private3, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	registration = employee.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": base64.StdEncoding.EncodeToString(pub3)}, 201, nil)
	keyID = registration["key_id"].(string)
	e = hr.call(t, "GET", "/api/v1/employees/"+employeeID, nil, 200, nil)
	version := fmt.Sprintf(`"%.0f"`, e["version"].(float64))
	hr.call(t, "POST", "/api/v1/employees/"+employeeID+"/status", map[string]string{"status": "ON_LEAVE", "reason": "QR integration eligibility test"}, 200, map[string]string{"If-Match": version})
	checkDecision(t, gate, sign(t, employeeID, keyID, private3, time.Now().Unix(), 30), "EMPLOYEE_NOT_ELIGIBLE")
	hr.call(t, "DELETE", "/api/v1/devices/"+registration["device_id"].(string), nil, 204, nil)
	checkDecision(t, gate, sign(t, employeeID, keyID, private3, time.Now().Unix(), 30), "QR_KEY_UNUSABLE")
	t.Log("Rotation, employee eligibility and device revocation: passed")
}
