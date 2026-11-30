package verification

import (
	"TMC_MVP/internal/infra/identifier"
	opaque "TMC_MVP/internal/infra/security"
	"TMC_MVP/internal/usecase"
	"context"
	"errors"
	"testing"
	"time"
)

type emergencyTestStore struct {
	token                     *usecase.EmergencyVerificationToken
	consumeError, commitError error
	replay, committed         bool
	consumes                  int
	after                     func()
}

func (s *emergencyTestStore) WithinEmergency(ctx context.Context, hash []byte, fn func(*usecase.EmergencyVerificationToken, usecase.EmergencyTokenConsumer) error) error {
	if err := fn(s.token, s); err != nil {
		return err
	}
	if s.commitError != nil {
		return s.commitError
	}
	s.committed = true
	if s.consumes > 0 && !s.replay {
		s.token.Status = "USED"
	}
	if s.after != nil {
		s.after()
	}
	return nil
}
func (s *emergencyTestStore) Consume(ctx context.Context, c usecase.EmergencyTokenConsumption) (bool, error) {
	s.consumes++
	return !s.replay, s.consumeError
}

func emergencyFixture(t *testing.T) (string, *usecase.EmergencyVerificationToken, *testClock) {
	t.Helper()
	raw, hash := (opaque.Opaque{}).New()
	now := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	return raw, &usecase.EmergencyVerificationToken{QRVerificationKey: usecase.QRVerificationKey{KeyID: "test-key-123", EmployeeID: "e0000000-0000-4000-8000-000000000001",
		DeviceEmployeeID: "e0000000-0000-4000-8000-000000000001", FactoryID: "f0000000-0000-4000-8000-000000000001", FactoryCode: "BD",
		CredentialStatus: "ACTIVE", DeviceStatus: "ACTIVE", EmployeeStatus: "ACTIVE", NotAfter: now.Add(48 * time.Hour)},
		TokenID: "b0000000-0000-4000-8000-000000000001", Status: "ISSUED", TokenHash: hash, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(24 * time.Hour)}, &testClock{now}
}

func TestEmergencyDecisionsAndFailureAtomicity(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		change       func(*emergencyTestStore, *testClock)
		wantError    bool
	}{
		{name: "accept", reason: EmergencyAccepted},
		{name: "unknown", reason: EmergencyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token = nil }},
		{name: "wrong hash", reason: EmergencyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.TokenHash = make([]byte, 32) }},
		{name: "used", reason: EmergencyReplayed, change: func(s *emergencyTestStore, c *testClock) { s.token.Status = "USED" }},
		{name: "revoked", reason: EmergencyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.Status = "REVOKED" }},
		{name: "future", reason: EmergencyNotYetValid, change: func(s *emergencyTestStore, c *testClock) { s.token.ValidFrom = c.now.Add(time.Second) }},
		{name: "expired boundary", reason: EmergencyExpired, change: func(s *emergencyTestStore, c *testClock) { s.token.ValidUntil = c.now }},
		{name: "invalid lifetime", reason: EmergencyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.ValidUntil = s.token.ValidFrom.Add(73 * time.Hour) }},
		{name: "expired credential", reason: KeyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.NotAfter = c.now }},
		{name: "rotated credential", reason: KeyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.CredentialStatus = "ROTATED" }},
		{name: "revoked credential", reason: KeyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.CredentialStatus = "REVOKED" }},
		{name: "revoked device", reason: KeyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.DeviceStatus = "REVOKED" }},
		{name: "device owner mismatch", reason: KeyUnusable, change: func(s *emergencyTestStore, c *testClock) { s.token.DeviceEmployeeID = "other" }},
		{name: "employee on leave", reason: EmployeeNotEligible, change: func(s *emergencyTestStore, c *testClock) { s.token.EmployeeStatus = "ON_LEAVE" }},
		{name: "employee suspended", reason: EmployeeNotEligible, change: func(s *emergencyTestStore, c *testClock) { s.token.EmployeeStatus = "SUSPENDED" }},
		{name: "employee terminated", reason: EmployeeNotEligible, change: func(s *emergencyTestStore, c *testClock) { s.token.EmployeeStatus = "TERMINATED" }},
		{name: "wrong factory", reason: FactoryNotAllowed, change: func(s *emergencyTestStore, c *testClock) { s.token.FactoryCode = "LA" }},
		{name: "lost consumption race", reason: EmergencyReplayed, change: func(s *emergencyTestStore, c *testClock) { s.replay = true }},
		{name: "consume error", wantError: true, change: func(s *emergencyTestStore, c *testClock) { s.consumeError = errors.New("consume failed") }},
		{name: "commit error", wantError: true, change: func(s *emergencyTestStore, c *testClock) { s.commitError = errors.New("commit failed") }},
		{name: "expires while committing", reason: EmergencyExpired, change: func(s *emergencyTestStore, c *testClock) { s.after = func() { c.now = c.now.Add(31 * time.Second) } }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, token, clock := emergencyFixture(t)
			store := &emergencyTestStore{token: token}
			if tc.change != nil {
				tc.change(store, clock)
			}
			service := New(Dependencies{EmergencyStore: store, TokenHasher: opaque.Opaque{}, IDs: identifier.UUID{}, Clock: clock})
			result, err := service.VerifyEmergency(context.Background(), usecase.EmergencyVerificationRequest{QRGate: usecase.QRGate{FactoryCode: "BD", GateID: "bd-01"}, RawToken: raw})
			if tc.wantError {
				if err == nil || result.Allowed || result.VerificationID != "" || store.committed {
					t.Fatal("transaction failure exposed a grant")
				}
				return
			}
			if err != nil || result.Reason != tc.reason || result.Allowed != (tc.reason == EmergencyAccepted) {
				t.Fatalf("reason=%s allowed=%v error=%v", result.Reason, result.Allowed, err)
			}
			if result.Allowed {
				if result.EmployeeID != token.EmployeeID || result.KeyID != token.KeyID || result.ValidUntil == nil || !result.ValidUntil.Equal(clock.now.Add(30*time.Second)) || token.Status != "USED" {
					t.Fatal("incomplete committed grant")
				}
			}
			if !result.Allowed && (result.EmployeeID != "" || result.KeyID != "" || result.ValidUntil != nil) {
				t.Fatal("denial contains grant fields")
			}
			if !result.Allowed && tc.name != "lost consumption race" && tc.name != "expires while committing" && store.consumes != 0 {
				t.Fatal("invalid token was consumed")
			}
		})
	}
}

func TestEmergencyEncodingReplayAndGrantExpiry(t *testing.T) {
	raw, token, clock := emergencyFixture(t)
	for _, input := range []string{"", raw[:42], raw + "=", raw[:42] + "!", raw[:42] + "B"} {
		store := &emergencyTestStore{token: token}
		result, err := New(Dependencies{EmergencyStore: store, TokenHasher: opaque.Opaque{}, IDs: identifier.UUID{}, Clock: clock}).VerifyEmergency(context.Background(), usecase.EmergencyVerificationRequest{QRGate: usecase.QRGate{FactoryCode: "BD", GateID: "bd-01"}, RawToken: input})
		if err != nil || result.Reason != EmergencyMalformed || store.consumes != 0 || store.committed {
			t.Fatal("malformed token reached storage")
		}
	}
	store := &emergencyTestStore{token: token}
	token.ValidUntil = clock.now.Add(5 * time.Second)
	service := New(Dependencies{EmergencyStore: store, TokenHasher: opaque.Opaque{}, IDs: identifier.UUID{}, Clock: clock})
	req := usecase.EmergencyVerificationRequest{QRGate: usecase.QRGate{FactoryCode: "BD", GateID: "bd-01"}, RawToken: raw}
	result, err := service.VerifyEmergency(context.Background(), req)
	if err != nil || !result.Allowed || !result.ValidUntil.Equal(token.ValidUntil) {
		t.Fatal("grant outlives token")
	}
	result, err = service.VerifyEmergency(context.Background(), req)
	if err != nil || result.Allowed || result.Reason != EmergencyReplayed || store.consumes != 1 {
		t.Fatal("token granted twice")
	}
}
