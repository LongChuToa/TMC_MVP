package qrverification_test

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func liveClients(t *testing.T) (client, client, client, client, string) {
	t.Helper()
	base := strings.TrimRight(os.Getenv("TMC_QR_VERIFY_URL"), "/")
	if base == "" {
		t.Skip("Set TMC_QR_VERIFY_URL, TMC_QR_TLS_DIR and SEED_PASSWORD for a disposable TLS stack")
	}
	dir, password := os.Getenv("TMC_QR_TLS_DIR"), os.Getenv("SEED_PASSWORD")
	if dir == "" || password == "" {
		t.Fatal("TLS fixture directory and SEED_PASSWORD required")
	}
	public := tlsClient(t, base, dir, "")
	hr := public
	hr.token = public.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "binh.tran", "password": password}, 200, nil)["access_token"].(string)
	return public, hr, tlsClient(t, base, dir, "bd"), tlsClient(t, base, dir, "la"), password
}

func createEmployee(t *testing.T, hr client, factory, shift, password string) (map[string]any, string) {
	t.Helper()
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	username := "verify-" + suffix
	return hr.call(t, "POST", "/api/v1/employees", map[string]string{"employee_code": fmt.Sprintf("TMC-%s-%06d", factory, time.Now().UnixNano()%1000000),
		"factory_code": factory, "full_name": "Scoped filter integration", "hired_on": "2026-01-01", "username": username, "password": password, "shift_code": shift}, 201, nil), username
}

func TestDirectoryShiftFilter(t *testing.T) {
	public, hr, _, _, password := liveClients(t)
	shift := "T" + strconv.FormatInt(time.Now().UnixNano(), 36)
	a, username := createEmployee(t, hr, "BD", shift, password)
	b, _ := createEmployee(t, hr, "BD", shift, password)
	other, _ := createEmployee(t, hr, "BD", "OTHER-"+shift[:8], password)
	la, _ := createEmployee(t, hr, "LA", shift, password)
	admin := public
	admin.token = public.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "an.nguyen", "password": password}, 200, nil)["access_token"].(string)
	admin.call(t, "POST", "/api/v1/accounts/"+a["account_id"].(string)+"/roles", map[string]string{"role_code": "SUPERVISOR", "factory_code": "BD"}, 201, nil)
	scoped := public
	scoped.token = public.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, 200, nil)["access_token"].(string)
	path := "/api/v1/employees?shift_code=" + url.QueryEscape(shift)
	first := scoped.call(t, "GET", path+"&limit=1", nil, 200, nil)
	items := first["items"].([]any)
	if len(items) != 1 || first["next_cursor"] == nil {
		t.Fatal("filtered first page/cursor missing")
	}
	second := scoped.call(t, "GET", path+"&limit=1&cursor="+url.QueryEscape(first["next_cursor"].(string)), nil, 200, nil)
	last := second["items"].([]any)
	if len(last) != 1 || second["next_cursor"] != nil {
		t.Fatal("filtered second page incorrect")
	}
	ids := map[string]bool{}
	for _, item := range append(items, last...) {
		row := item.(map[string]any)
		if row["shift_code"] != shift || row["factory_code"] != "BD" {
			t.Fatal("shift/factory scope leaked")
		}
		ids[row["employee_id"].(string)] = true
	}
	if !ids[a["employee_id"].(string)] || !ids[b["employee_id"].(string)] || ids[la["employee_id"].(string)] || ids[other["employee_id"].(string)] {
		t.Fatal("unexpected employees in filtered pages")
	}
	if got := scoped.call(t, "GET", path+"&factory=LA", nil, 200, nil)["items"].([]any); len(got) != 0 {
		t.Fatal("explicit factory escaped permission scope")
	}
	if got := hr.call(t, "GET", path+"&factory=LA", nil, 200, nil)["items"].([]any); len(got) != 1 || got[0].(map[string]any)["employee_id"] != la["employee_id"] {
		t.Fatal("factory and shift did not intersect")
	}
	if got := hr.call(t, "GET", "/api/v1/employees?shift_code=missing-"+shift[:8], nil, 200, nil)["items"].([]any); len(got) != 0 {
		t.Fatal("unknown shift should be empty")
	}
	hr.call(t, "GET", "/api/v1/employees?shift_code="+strings.Repeat("x", 21), nil, 400, nil)
	hr.call(t, "GET", "/api/v1/employees?shift_code=A&shift_code=B", nil, 400, nil)
	t.Log("Shift filter, factory permission intersection, keyset pages and validation: passed")
}
