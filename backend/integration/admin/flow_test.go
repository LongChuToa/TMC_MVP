// These tests write only to an explicitly selected disposable development API.
package admin_test

import (
	"bytes"
	"crypto/rand"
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

	"github.com/joho/godotenv"
)

type client struct {
	url, token string
	cookies    map[string]*http.Cookie
	http       *http.Client
}

func (a *client) call(t *testing.T, method, path string, body any, want int, headers ...map[string]string) (map[string]any, http.Header) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, a.url+"/api/v1"+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	// Send Secure cookies explicitly over the disposable loopback HTTP API.
	// Browser cookie behavior is validated separately, not simulated by this helper.
	for _, cookie := range a.cookies {
		req.AddCookie(cookie)
	}
	if c := a.cookies["csrf_token"]; c != nil && (path == "/auth/refresh" || path == "/auth/logout") {
		req.Header.Set("X-CSRF-Token", c.Value)
	}
	for _, values := range headers {
		for key, value := range values {
			req.Header.Set(key, value)
		}
	}
	res, err := a.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: request failed", method, path)
	}
	defer res.Body.Close()
	for _, cookie := range res.Cookies() {
		if cookie.MaxAge < 0 {
			delete(a.cookies, cookie.Name)
		} else {
			a.cookies[cookie.Name] = cookie
		}
	}
	var payload any
	if res.StatusCode != 204 {
		if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&payload); err != nil {
			t.Fatalf("%s %s: invalid JSON", method, path)
		}
	}
	if res.StatusCode != want {
		// Do not log request/response bodies, passwords, cookies or tokens.
		t.Fatalf("%s %s: HTTP %d, want %d; request_id=%s", method, path, res.StatusCode, want, res.Header.Get("X-Request-Id"))
	}
	if array, ok := payload.([]any); ok {
		return map[string]any{"items": array}, res.Header
	}
	object, _ := payload.(map[string]any)
	return object, res.Header
}

func id(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value[:])
}

func text(t *testing.T, object map[string]any, key string) string {
	t.Helper()
	value, ok := object[key].(string)
	if !ok || value == "" {
		t.Fatalf("Missing string field %s", key)
	}
	return value
}

func TestAdminFlow(t *testing.T) {
	endpoint := strings.TrimRight(os.Getenv("ADMIN_INTEGRATION_URL"), "/")
	if endpoint == "" {
		t.Skip("Set ADMIN_INTEGRATION_URL and ADMIN_INTEGRATION_ENV_FILE for a disposable development stack")
	}
	// Require an explicit acknowledgement before creating employees or lockouts.
	if os.Getenv("ADMIN_INTEGRATION_DISPOSABLE") != "true" {
		t.Fatal("ADMIN_INTEGRATION_DISPOSABLE=true is required")
	}
	config, err := godotenv.Read(os.Getenv("ADMIN_INTEGRATION_ENV_FILE"))
	if err != nil || config["SEED_PASSWORD"] == "" {
		t.Fatal("A readable development env file with SEED_PASSWORD is required")
	}
	newClient := func() *client {
		return &client{url: endpoint, cookies: map[string]*http.Cookie{}, http: &http.Client{Timeout: 15 * time.Second}}
	}
	login := func(user, password string) *client {
		c := newClient()
		result, _ := c.call(t, "POST", "/auth/login", map[string]string{"username": user, "password": password}, 200)
		c.token = text(t, result, "access_token")
		return c
	}
	hr := login("binh.tran", config["SEED_PASSWORD"])
	admin := login("an.nguyen", config["SEED_PASSWORD"])
	defer hr.call(t, "POST", "/auth/logout", nil, 204)
	defer admin.call(t, "POST", "/auth/logout", nil, 204)
	principal, _ := admin.call(t, "GET", "/me/session", nil, 200)
	if principal["username"] != "an.nguyen" {
		t.Fatal("Wrong principal")
	}
	scopes, ok := principal["permissionFactories"].(map[string]any)
	if !ok {
		t.Fatal("Missing permission scopes")
	}
	if value, exists := scopes["role:assign"]; !exists || value != nil {
		t.Fatal("Expected global role assignment")
	}

	// CSRF remains mandatory, cookies rotate, and logout revokes the session.
	session := login("binh.tran", config["SEED_PASSWORD"])
	oldCookie := session.cookies["refresh_token"].Value
	if !session.cookies["refresh_token"].Secure || !session.cookies["refresh_token"].HttpOnly {
		t.Fatal("Refresh cookie flags weakened")
	}
	session.call(t, "POST", "/auth/refresh", nil, 403, map[string]string{"X-CSRF-Token": ""})
	refreshed, _ := session.call(t, "POST", "/auth/refresh", nil, 200)
	session.token = text(t, refreshed, "access_token")
	if session.cookies["refresh_token"].Value == oldCookie {
		t.Fatal("Refresh cookie did not rotate")
	}
	session.call(t, "POST", "/auth/logout", nil, 204)
	if len(session.cookies) != 0 {
		t.Fatal("Logout did not clear cookies")
	}
	session.call(t, "POST", "/auth/refresh", nil, 401)

	password := "Integration-" + id(t)
	username := "admin-check-" + id(t)
	var number [4]byte
	if _, err := rand.Read(number[:]); err != nil {
		t.Fatal(err)
	}
	code := fmt.Sprintf("TMC-BD-%06d", binary.BigEndian.Uint32(number[:])%900000+100000)
	body := map[string]any{"employee_code": code, "factory_code": "BD", "full_name": "Admin integration employee",
		"hired_on": "2026-01-01", "username": username, "password": password,
		"work_email": username + "@example.invalid", "phone_number": "0900000000", "national_id": id(t), "shift_code": "SHIFT_A"}
	key := map[string]string{"Idempotency-Key": id(t)}
	created, _ := hr.call(t, "POST", "/employees", body, 201, key)
	replayed, _ := hr.call(t, "POST", "/employees", body, 201, key)
	employeeID, accountID := text(t, created, "employee_id"), text(t, created, "account_id")
	if replayed["employee_id"] != employeeID {
		t.Fatal("Create replay changed employee")
	}
	duplicate := map[string]any{}
	for k, v := range body {
		duplicate[k] = v
	}
	duplicate["employee_code"] = fmt.Sprintf("TMC-BD-%06d", binary.BigEndian.Uint32(number[:])%900000+100001)
	duplicate["work_email"] = "other-" + username + "@example.invalid"
	delete(duplicate, "national_id")
	hr.call(t, "POST", "/employees", duplicate, 409, map[string]string{"Idempotency-Key": id(t)})
	worker := login(username, password)
	defer worker.call(t, "POST", "/auth/logout", nil, 204)
	worker.call(t, "GET", "/employees", nil, 403)
	hr.call(t, "GET", "/accounts/"+accountID+"/roles", nil, 403)

	path := "/employees/" + employeeID
	profile, etag := hr.call(t, "GET", path, nil, 200)
	if _, found := profile["account_status"]; found {
		t.Fatal("HR received account administration fields")
	}
	adminProfile, _ := admin.call(t, "GET", path, nil, 200)
	if adminProfile["account_id"] != accountID || adminProfile["username"] != username || adminProfile["account_status"] != "ACTIVE" {
		t.Fatal("Missing account administration fields")
	}
	if _, found := adminProfile["national_id"]; found {
		t.Fatal("SYS_ADMIN received PII without permission")
	}
	if adminProfile["full_name"] != body["full_name"] {
		t.Fatal("Directory full name missing")
	}
	updated, updatedHeaders := hr.call(t, "PATCH", path, map[string]any{"national_id": nil, "department": "Integration"}, 200, map[string]string{"If-Match": etag.Get("ETag")})
	if _, found := updated["national_id"]; found {
		t.Fatal("National ID was not cleared")
	}
	hr.call(t, "PATCH", path, map[string]any{"department": "stale"}, 409, map[string]string{"If-Match": etag.Get("ETag")})
	for _, status := range []string{"ON_LEAVE", "ACTIVE"} {
		result, _ := hr.call(t, "POST", path+"/status", map[string]string{"status": status, "reason": "Integration verification"}, 200,
			map[string]string{"If-Match": updatedHeaders.Get("ETag"), "Idempotency-Key": id(t)})
		revoked, ok := result["revoked"].(map[string]any)
		if !ok || revoked["qr_credentials"] != float64(0) || revoked["emergency_tokens"] != float64(0) {
			t.Fatal("Zero revocation counts missing")
		}
		_, updatedHeaders = hr.call(t, "GET", path, nil, 200)
	}

	rolesPath := "/accounts/" + accountID + "/roles"
	grant, _ := admin.call(t, "POST", rolesPath, map[string]string{"role_code": "SUPERVISOR", "factory_code": "BD"}, 201, map[string]string{"Idempotency-Key": id(t)})
	grants, _ := admin.call(t, "GET", rolesPath, nil, 200)
	if len(grants["items"].([]any)) != 2 {
		t.Fatal("Expected default employee and supervisor grants")
	}
	workerPrincipal, _ := worker.call(t, "GET", "/me/session", nil, 200)
	workerScopes := workerPrincipal["permissionFactories"].(map[string]any)
	readFactories, ok := workerScopes["employee:read"].([]any)
	if !ok || len(readFactories) != 1 || readFactories[0] != "BD" {
		t.Fatal("Wrong effective directory scope")
	}
	directory, _ := worker.call(t, "GET", "/employees?limit=100", nil, 200)
	for _, item := range directory["items"].([]any) {
		if item.(map[string]any)["factory_code"] != "BD" {
			t.Fatal("Factory scope leaked")
		}
	}
	otherFactory, _ := worker.call(t, "GET", "/employees?factory=LA", nil, 200)
	if len(otherFactory["items"].([]any)) != 0 {
		t.Fatal("Cross-factory query leaked employees")
	}
	admin.call(t, "DELETE", rolesPath+"/"+text(t, grant, "grant_id"), nil, 204)
	worker.call(t, "GET", "/employees", nil, 403)
	grants, _ = admin.call(t, "GET", rolesPath, nil, 200)
	foundRevocation := false
	for _, item := range grants["items"].([]any) {
		if item.(map[string]any)["grant_id"] == grant["grant_id"] {
			foundRevocation = item.(map[string]any)["revoked_at"] != nil
		}
	}
	if !foundRevocation {
		t.Fatal("Revoked grant missing from history")
	}
	// Scoped administrators cannot read global grants or assign outside their scope.
	scopedAdmin, _ := admin.call(t, "POST", rolesPath, map[string]string{"role_code": "SYS_ADMIN", "factory_code": "BD"}, 201, map[string]string{"Idempotency-Key": id(t)})
	visibleGrants, _ := worker.call(t, "GET", rolesPath, nil, 200)
	for _, item := range visibleGrants["items"].([]any) {
		if item.(map[string]any)["factory_code"] != "BD" {
			t.Fatal("Scoped administrator received a global or cross-factory grant")
		}
	}
	worker.call(t, "POST", rolesPath, map[string]string{"role_code": "SUPERVISOR"}, 403, map[string]string{"Idempotency-Key": id(t)})
	worker.call(t, "POST", rolesPath, map[string]string{"role_code": "SUPERVISOR", "factory_code": "LA"}, 403, map[string]string{"Idempotency-Key": id(t)})
	laDirectory, _ := admin.call(t, "GET", "/employees?factory=LA", nil, 200)
	laEmployee := laDirectory["items"].([]any)[0].(map[string]any)
	worker.call(t, "GET", "/accounts/"+text(t, laEmployee, "account_id")+"/roles", nil, 403)
	admin.call(t, "DELETE", rolesPath+"/"+text(t, scopedAdmin, "grant_id"), nil, 204)

	// Lock and unlock only the employee created by this test.
	for attempt := 1; attempt <= 5; attempt++ {
		want := 401
		if attempt == 5 {
			want = 423
		}
		newClient().call(t, "POST", "/auth/login", map[string]string{"username": username, "password": "wrong-password"}, want)
	}
	locked, _ := admin.call(t, "GET", path, nil, 200)
	if locked["account_status"] != "LOCKED" || locked["locked_until"] == nil {
		t.Fatal("Account lock data missing")
	}
	unlockPath := "/accounts/" + accountID + "/unlock"
	hr.call(t, "POST", unlockPath, nil, 403)
	admin.call(t, "POST", unlockPath, nil, 204, map[string]string{"Idempotency-Key": id(t)})
	unlocked, _ := admin.call(t, "GET", path, nil, 200)
	if unlocked["account_status"] != "ACTIVE" {
		t.Fatal("Unlock did not activate account")
	}
	audit, _ := admin.call(t, "GET", path+"/audit", nil, 200)
	if len(audit["items"].([]any)) == 0 {
		t.Fatal("Employee audit missing")
	}
	hr.call(t, "GET", path+"/audit", nil, 403)
}
