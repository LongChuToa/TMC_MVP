package qr_test

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func publicAPI(t *testing.T) (api, string) {
	t.Helper()
	endpoint := strings.TrimRight(os.Getenv("TMC_INTEGRATION_URL"), "/")
	if endpoint == "" {
		t.Skip("Set TMC_INTEGRATION_URL and SEED_PASSWORD for the disposable API")
	}
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		t.Fatal("SEED_PASSWORD is required")
	}
	return api{url: endpoint, http: &http.Client{Timeout: 15 * time.Second}}, password
}

func secureAPI(t *testing.T, clientCertificate bool) api {
	t.Helper()
	endpoint, dir := os.Getenv("TMC_TLS_URL"), os.Getenv("TMC_TEST_TLS_DIR")
	if endpoint == "" || dir == "" {
		t.Skip("Run integration/full-test.ps1 for HTTPS and mTLS checks")
	}
	data, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		t.Fatal("Invalid test CA")
	}
	config := &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	if clientCertificate {
		cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "client.pem"), filepath.Join(dir, "client-key.pem"))
		if err != nil {
			t.Fatal(err)
		}
		config.Certificates = []tls.Certificate{cert}
	}
	transport := &http.Transport{TLSClientConfig: config}
	t.Cleanup(transport.CloseIdleConnections)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return api{url: strings.TrimRight(endpoint, "/"), http: &http.Client{Transport: transport, Jar: jar, Timeout: 15 * time.Second}}
}

func TestPublicAPIBoundaries(t *testing.T) {
	base, password := publicAPI(t)
	t.Run("health", func(t *testing.T) {
		for _, path := range []string{"/health", "/health/ready"} {
			r := base.call(t, "GET", path, nil, 200)
			if field(t, r, "status") != "ok" || r.header.Get("Cache-Control") != "no-store" {
				t.Fatal("Invalid health response")
			}
		}
	})
	t.Run("all_protected_routes_require_bearer", func(t *testing.T) {
		id := "00000000-0000-4000-8000-000000000001"
		routes := [][2]string{
			{"POST", "/employees"}, {"GET", "/employees"}, {"GET", "/employees/" + id}, {"PATCH", "/employees/" + id},
			{"POST", "/employees/" + id + "/status"}, {"GET", "/employees/" + id + "/audit"},
			{"POST", "/accounts/" + id + "/roles"}, {"DELETE", "/accounts/" + id + "/roles/" + id}, {"POST", "/accounts/" + id + "/unlock"},
			{"POST", "/me/devices"}, {"GET", "/me/qr-credential"}, {"POST", "/me/qr-credential/rotate"},
			{"POST", "/me/emergency-tokens"}, {"DELETE", "/devices/" + id}, {"POST", "/qr-credentials/" + id + "/revoke"},
		}
		for _, route := range routes {
			t.Run(route[0]+route[1], func(t *testing.T) {
				r := base.call(t, route[0], "/api/v1"+route[1], nil, 401)
				if r.header.Get("WWW-Authenticate") != "Bearer" {
					t.Fatal("Missing bearer challenge")
				}
			})
		}
	})
	t.Run("routing_and_origin", func(t *testing.T) {
		base.call(t, "GET", "/api/v1/does-not-exist", nil, 404)
		base.call(t, "PUT", "/api/v1/auth/login", nil, 405)
		base.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "unknown-" + unique(t), "password": password}, 401)
		base.call(t, "POST", "/api/v1/auth/login", map[string]string{}, 400)
		base.call(t, "POST", "/api/v1/auth/refresh", nil, 401)
		base.call(t, "POST", "/api/v1/auth/logout", nil, 204)
		base.call(t, "OPTIONS", "/api/v1/employees", nil, 403, map[string]string{"Origin": "https://untrusted.invalid", "Access-Control-Request-Method": "GET"})
		bad := base
		bad.token = "invalid.jwt.value"
		bad.call(t, "GET", "/api/v1/employees", nil, 401)
	})
	hr := login(t, base, "binh.tran", password)
	t.Run("validation", func(t *testing.T) {
		for _, query := range []string{"limit=0", "limit=101", "limit=bad", "limit=1&limit=2", "status=INVALID", "cursor=invalid"} {
			t.Run(query, func(t *testing.T) { hr.call(t, "GET", "/api/v1/employees?"+query, nil, 400) })
		}
		hr.call(t, "GET", "/api/v1/employees/not-a-uuid", nil, 400)
		hr.call(t, "POST", "/api/v1/employees", map[string]string{}, 400)
		hr.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": "invalid"}, 400)
		hr.call(t, "POST", "/api/v1/me/qr-credential/rotate", map[string]string{"public_key": "invalid"}, 400)
		hr.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 6}, 400)
	})
	t.Run("malformed_JSON", func(t *testing.T) {
		for _, body := range []string{`{"username":"a","username":"b","password":"x"}`, `{} {}`, `[]`, `{"username":3}`, `{"username":`, strings.Repeat(" ", 65537) + `{}`} {
			req, err := http.NewRequest("POST", base.url+"/api/v1/auth/login", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			res, err := base.http.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 400 {
				t.Fatalf("Malformed JSON returned %d", res.StatusCode)
			}
		}
	})
	t.Run("lockout_and_admin_unlock", func(t *testing.T) {
		created, username := create(t, hr, "BD", password)
		id := field(t, created, "employee_id")
		t.Cleanup(func() { status(t, hr, id, "TERMINATED") })
		for i := 1; i <= 5; i++ {
			want := 401
			if i == 5 {
				want = 423
			}
			base.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": "incorrect-test-password"}, want)
		}
		base.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, 423)
		admin := login(t, base, "an.nguyen", password)
		admin.call(t, "POST", "/api/v1/accounts/"+field(t, created, "account_id")+"/unlock", nil, 204)
		login(t, base, username, password)
	})
}

func sessionHeaders(t *testing.T, a api) map[string]string {
	t.Helper()
	u, err := url.Parse(a.url + "/api/v1/auth/refresh")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range a.http.Jar.Cookies(u) {
		if c.Name == "csrf_token" {
			return map[string]string{"X-CSRF-Token": c.Value}
		}
	}
	t.Fatal("Missing CSRF cookie")
	return nil
}

func TestHTTPSSessions(t *testing.T) {
	_, password := publicAPI(t)
	t.Run("rotation_CSRF_logout", func(t *testing.T) {
		a := secureAPI(t, false)
		r := a.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "an.nguyen", "password": password}, 200)
		cookies := (&http.Response{Header: r.header}).Cookies()
		found := 0
		for _, c := range cookies {
			if c.Name != "refresh_token" && c.Name != "csrf_token" {
				continue
			}
			found++
			if !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 604800 || (c.Name == "refresh_token") != c.HttpOnly {
				t.Fatal("Incorrect session cookie protections")
			}
		}
		if found != 2 {
			t.Fatal("Expected both session cookies")
		}
		old := sessionHeaders(t, a)["X-CSRF-Token"]
		a.call(t, "POST", "/api/v1/auth/refresh", nil, 403)
		a.call(t, "POST", "/api/v1/auth/refresh", nil, 403, map[string]string{"X-CSRF-Token": strings.Repeat("x", 43)})
		a.call(t, "POST", "/api/v1/auth/refresh", nil, 403, map[string]string{"X-CSRF-Token": old, "Origin": "https://untrusted.invalid"})
		fresh := a.call(t, "POST", "/api/v1/auth/refresh", nil, 200, sessionHeaders(t, a))
		if field(t, fresh, "access_token") == "" || sessionHeaders(t, a)["X-CSRF-Token"] == old {
			t.Fatal("Session was not rotated")
		}
		a.call(t, "POST", "/api/v1/auth/logout", nil, 403)
		a.call(t, "POST", "/api/v1/auth/logout", nil, 204, sessionHeaders(t, a))
		a.call(t, "POST", "/api/v1/auth/refresh", nil, 401)
		a.call(t, "POST", "/api/v1/auth/logout", nil, 204)
	})
	t.Run("refresh_reuse_revokes_family", func(t *testing.T) {
		a := secureAPI(t, false)
		a.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "an.nguyen", "password": password}, 200)
		u, _ := url.Parse(a.url + "/api/v1/auth/refresh")
		stolen := a.http.Jar.Cookies(u)
		oldHeaders := sessionHeaders(t, a)
		a.call(t, "POST", "/api/v1/auth/refresh", nil, 200, oldHeaders)
		attacker := secureAPI(t, false)
		attacker.http.Jar.SetCookies(u, stolen)
		attacker.call(t, "POST", "/api/v1/auth/refresh", nil, 401, oldHeaders)
		a.call(t, "POST", "/api/v1/auth/refresh", nil, 401, sessionHeaders(t, a))
	})
}

func TestInternalAndCredentialAPIs(t *testing.T) {
	base, password := publicAPI(t)
	edge, noCert := secureAPI(t, true), secureAPI(t, false)
	hr, admin := login(t, base, "binh.tran", password), login(t, base, "an.nguyen", password)
	created, username := create(t, hr, "BD", password)
	id, code := field(t, created, "employee_id"), field(t, created, "employee_code")
	t.Cleanup(func() { status(t, hr, id, "TERMINATED") })
	employee := login(t, base, username, password)
	t.Run("mTLS_required_on_all_internal_routes", func(t *testing.T) {
		for _, route := range [][2]string{{"GET", "/employees/" + id}, {"GET", "/employees/" + code + "/access-status"}, {"GET", "/edge/BD/snapshot"}, {"GET", "/edge/BD/events"}, {"POST", "/edge/BD/emergency-token-usage"}} {
			t.Run(route[0]+route[1], func(t *testing.T) {
				for _, a := range []api{base, noCert} {
					a.call(t, route[0], "/internal/v1"+route[1], nil, 403, map[string]string{"X-Client-Cert": "forged", "X-Forwarded-Client-Cert": "forged"})
				}
			})
		}
	})
	t.Run("basic_employee_and_access_status", func(t *testing.T) {
		r := edge.call(t, "GET", "/internal/v1/employees/"+id, nil, 200)
		if field(t, r, "employee_code") != code {
			t.Fatal("Wrong internal employee")
		}
		for _, key := range []string{"national_id", "phone_number", "work_email", "password"} {
			if _, exists := r.data[key]; exists {
				t.Fatal("Internal basic response contains sensitive profile fields")
			}
		}
		r = edge.call(t, "GET", "/internal/v1/employees/"+code+"/access-status", nil, 200)
		if r.data["may_enter"] != false {
			t.Fatal("Employee without key may enter")
		}
		edge.call(t, "GET", "/internal/v1/employees/not-a-uuid", nil, 400)
		edge.call(t, "GET", "/internal/v1/employees/00000000-0000-4000-8000-000000000001", nil, 404)
	})
	baseline := edge.call(t, "GET", "/internal/v1/edge/BD/snapshot", nil, 200)
	startCursor, ok := baseline.data["next_after"].(float64)
	if !ok {
		t.Fatal("Snapshot is missing its event cursor")
	}
	registered := employee.call(t, "POST", "/api/v1/me/devices", map[string]string{"platform": "WEB_PWA", "public_key": freshKey(t)}, 201)
	keyID := field(t, registered, "key_id")
	t.Run("snapshot_factory_isolation", func(t *testing.T) {
		bd := edge.call(t, "GET", "/internal/v1/edge/BD/snapshot", nil, 200)
		la := edge.call(t, "GET", "/internal/v1/edge/LA/snapshot", nil, 200)
		if !hasItem(bd, "verification_keys", "key_id", keyID) || hasItem(la, "verification_keys", "key_id", keyID) {
			t.Fatal("Snapshot key missing or crosses factory")
		}
		access := edge.call(t, "GET", "/internal/v1/employees/"+code+"/access-status", nil, 200)
		if access.data["may_enter"] != true || field(t, access, "active_key_id") != keyID {
			t.Fatal("Registered key is not eligible for access")
		}
		edge.call(t, "GET", "/internal/v1/edge/UNKNOWN/snapshot", nil, 404)
	})
	t.Run("emergency_limit_usage_and_replay", func(t *testing.T) {
		r := employee.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 5}, 201)
		tokens, ok := r.data["tokens"].([]any)
		if !ok || len(tokens) != 5 {
			t.Fatal("Expected five tokens")
		}
		employee.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 1}, 429)
		raw, ok := tokens[0].(string)
		if !ok {
			t.Fatal("Token is not a string")
		}
		hash := sha256.Sum256([]byte(raw))
		encoded := base64.StdEncoding.EncodeToString(hash[:])
		usedAt := time.Now().UTC()
		usage := []map[string]any{{"token_hash": encoded, "used_at": usedAt}}
		edge.call(t, "POST", "/internal/v1/edge/LA/emergency-token-usage", usage, 403)
		edge.call(t, "POST", "/internal/v1/edge/BD/emergency-token-usage", usage, 204)
		edge.call(t, "POST", "/internal/v1/edge/BD/emergency-token-usage", usage, 204)
		snapshot := edge.call(t, "GET", "/internal/v1/edge/BD/snapshot", nil, 200)
		if hasItem(snapshot, "emergency_token_hashes", "token_hash", encoded) {
			t.Fatal("Used token remains in snapshot")
		}
		employee.call(t, "POST", "/api/v1/me/emergency-tokens", map[string]int{"count": 1}, 201)
		edge.call(t, "POST", "/internal/v1/edge/BD/emergency-token-usage", []any{}, 400)
		edge.call(t, "POST", "/internal/v1/edge/BD/emergency-token-usage", []map[string]any{{"token_hash": encoded, "used_at": usedAt.Add(time.Hour)}}, 400)
		edge.call(t, "POST", "/internal/v1/edge/BD/emergency-token-usage", []map[string]any{{"token_hash": "invalid", "used_at": usedAt}}, 400)
	})
	credentialID := ""
	t.Run("event_feed_and_validation", func(t *testing.T) {
		deadline := time.Now().Add(10 * time.Second)
		cursor := int64(startCursor)
		for time.Now().Before(deadline) {
			r := edge.call(t, "GET", "/internal/v1/edge/BD/events?after="+strconv.FormatInt(cursor, 10), nil, 200)
			items, ok := r.data["events"].([]any)
			if !ok {
				t.Fatal("Missing event array")
			}
			previous := float64(cursor)
			for _, item := range items {
				e, ok := item.(map[string]any)
				if !ok {
					t.Fatal("Invalid event")
				}
				seq, ok := e["feed_seq"].(float64)
				if !ok || seq <= previous {
					t.Fatal("Events are not ordered")
				}
				previous = seq
				cursor = int64(seq)
				p, _ := e["payload"].(map[string]any)
				if p["key_id"] == keyID {
					credentialID, _ = p["credential_id"].(string)
				}
			}
			if credentialID != "" {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if credentialID == "" {
			t.Fatal("Credential issuance event was not published")
		}
		la := edge.call(t, "GET", "/internal/v1/edge/LA/events?after="+strconv.FormatInt(int64(startCursor), 10), nil, 200)
		for _, item := range la.data["events"].([]any) {
			e := item.(map[string]any)
			p, _ := e["payload"].(map[string]any)
			if p["employee_id"] == id {
				t.Fatal("Event crosses factory")
			}
		}
		for _, query := range []string{"after=-1", "after=bad", "after=1&after=2", "unknown=1", "after=9223372036854775807"} {
			edge.call(t, "GET", "/internal/v1/edge/BD/events?"+query, nil, 400)
		}
	})
	t.Run("credential_revocation_and_audit", func(t *testing.T) {
		if credentialID == "" {
			t.Fatal("No credential ID from issuance event")
		}
		path := "/api/v1/qr-credentials/" + credentialID + "/revoke"
		employee.call(t, "POST", path, nil, 403)
		admin.call(t, "POST", path, nil, 204)
		admin.call(t, "POST", path, nil, 204)
		employee.call(t, "GET", "/api/v1/me/qr-credential", nil, 404)
		access := edge.call(t, "GET", "/internal/v1/employees/"+code+"/access-status", nil, 200)
		if access.data["may_enter"] != false {
			t.Fatal("Revoked credential still permits access")
		}
		snapshot := edge.call(t, "GET", "/internal/v1/edge/BD/snapshot", nil, 200)
		if hasItem(snapshot, "verification_keys", "key_id", keyID) {
			t.Fatal("Revoked key remains in snapshot")
		}
		for _, item := range snapshot.data["emergency_token_hashes"].([]any) {
			if item.(map[string]any)["employee_id"] == id {
				t.Fatal("Emergency token was not revoked with credential")
			}
		}
		audit := admin.call(t, "GET", "/api/v1/employees/"+id+"/audit?limit=100", nil, 200)
		if !hasItem(audit, "items", "action", "QR_CREDENTIAL.REVOKE") || !hasItem(audit, "items", "action", "EMERGENCY_TOKEN.USE") {
			t.Fatal("Missing revocation or usage audit")
		}
	})
}

func hasItem(r reply, array, key, value string) bool {
	items, _ := r.data[array].([]any)
	for _, item := range items {
		if object, ok := item.(map[string]any); ok && object[key] == value {
			return true
		}
	}
	return false
}
