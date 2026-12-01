package verification

import (
	"TMC_MVP/internal/infra/identifier"
	"TMC_MVP/internal/infra/security/qrsignature"
	"TMC_MVP/internal/usecase"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type testStore struct {
	key                     *usecase.QRVerificationKey
	claimError, commitError error
	replayed, committed     bool
	claims                  int
	last                    usecase.QRNonceClaim
	after                   func()
}

func (s *testStore) WithinKey(ctx context.Context, keyID string, fn func(*usecase.QRVerificationKey, usecase.QRNonceClaimer) error) error {
	if err := fn(s.key, s); err != nil {
		return err
	}
	if s.commitError != nil {
		return s.commitError
	}
	s.committed = true
	if s.after != nil {
		s.after()
	}
	return nil
}
func (s *testStore) Claim(ctx context.Context, c usecase.QRNonceClaim) (bool, error) {
	s.claims++
	s.last = c
	return !s.replayed, s.claimError
}

func fixture(t *testing.T) (string, *usecase.QRVerificationKey, ed25519.PrivateKey, time.Time) {
	t.Helper()
	data, err := os.ReadFile("../../../../docs/contracts/qr-v1-vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Payload    json.RawMessage `json:"payload"`
		Public     string          `json:"public_key_base64"`
		Seed       string          `json:"private_key_seed_hex"`
		Signing    string          `json:"signing_input_utf8"`
		SigningHex string          `json:"signing_input_hex"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	p, err := decodePayload(string(f.Payload))
	if err != nil {
		t.Fatal(err)
	}
	if string(p.signingBytes()) != f.Signing || hex.EncodeToString(p.signingBytes()) != f.SigningHex {
		t.Fatal("signing bytes differ from independent contract fixture")
	}
	public, err := base64.StdEncoding.DecodeString(f.Public)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := hex.DecodeString(f.Seed)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(p.IssuedAt+1, 0).UTC()
	key := &usecase.QRVerificationKey{KeyID: p.KeyID, EmployeeID: p.EmployeeID, FactoryCode: "BD", FactoryID: "f0000000-0000-4000-8000-000000000001",
		Algorithm: "ED25519", CredentialStatus: "ACTIVE", DeviceStatus: "ACTIVE", DeviceEmployeeID: p.EmployeeID,
		EmployeeStatus: "ACTIVE", PublicKey: public, TokenTTLSeconds: 30, NotAfter: now.Add(time.Hour)}
	return string(f.Payload), key, ed25519.NewKeyFromSeed(seed), now
}

func TestContractFixtureAndDecisions(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		change       func(*usecase.QRVerificationKey, *testStore, *testClock)
	}{
		{name: "accepted", reason: Accepted},
		{name: "missing key", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { s.key = nil }},
		{name: "wrong employee", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) {
			k.EmployeeID = "e0000000-0000-4000-8000-000000000007"
		}},
		{name: "wrong public key", reason: InvalidSignature, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.PublicKey = make([]byte, 32) }},
		{name: "invalid public key size", reason: InvalidSignature, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.PublicKey = nil }},
		{name: "future", reason: NotYetValid, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { c.now = c.now.Add(-2 * time.Second) }},
		{name: "expiry boundary", reason: Expired, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { c.now = c.now.Add(29 * time.Second) }},
		{name: "credential expiry boundary", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.NotAfter = c.now }},
		{name: "rotated", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.CredentialStatus = "ROTATED" }},
		{name: "revoked", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.CredentialStatus = "REVOKED" }},
		{name: "inactive device", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.DeviceStatus = "REVOKED" }},
		{name: "device owner mismatch", reason: KeyUnusable, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.DeviceEmployeeID = "other" }},
		{name: "on leave", reason: EmployeeNotEligible, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.EmployeeStatus = "ON_LEAVE" }},
		{name: "suspended", reason: EmployeeNotEligible, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.EmployeeStatus = "SUSPENDED" }},
		{name: "terminated", reason: EmployeeNotEligible, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.EmployeeStatus = "TERMINATED" }},
		{name: "wrong factory", reason: FactoryNotAllowed, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { k.FactoryCode = "LA" }},
		{name: "replay", reason: Replayed, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) { s.replayed = true }},
		{name: "expired during commit", reason: Expired, change: func(k *usecase.QRVerificationKey, s *testStore, c *testClock) {
			s.after = func() { c.now = c.now.Add(30 * time.Second) }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, key, _, now := fixture(t)
			clock := &testClock{now}
			store := &testStore{key: key}
			if tc.change != nil {
				tc.change(key, store, clock)
			}
			decision, err := New(Dependencies{Store: store, Signatures: qrsignature.Ed25519{}, IDs: identifier.UUID{}, Clock: clock}).Verify(context.Background(), usecase.QRVerificationRequest{QRGate: usecase.QRGate{FactoryCode: "BD", GateID: "bd-01"}, RawQR: raw})
			if err != nil || decision.Reason != tc.reason || decision.Allowed != (tc.reason == Accepted) {
				t.Fatalf("unexpected decision: %+v, %v", decision, err)
			}
			if tc.reason == Accepted && (decision.EmployeeID != key.EmployeeID || decision.KeyID != key.KeyID || decision.ValidUntil == nil || !store.committed) {
				t.Fatal("grant is incomplete")
			}
			if tc.reason != Accepted && (decision.ValidUntil != nil || decision.EmployeeID != "" || decision.KeyID != "") {
				t.Fatal("denial leaked grant fields")
			}
			if tc.reason != Accepted && tc.reason != Replayed && tc.name != "expired during commit" && store.claims != 0 {
				t.Fatal("invalid QR consumed nonce")
			}
		})
	}
}

func TestLifetimeAndTransactionFailure(t *testing.T) {
	raw, key, private, now := fixture(t)
	p, _ := decodePayload(raw)
	p.ExpiresAt++
	sig := base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, p.signingBytes()))
	raw = strings.Replace(raw, `1795743520`, `1795743521`, 1)
	original, _ := decodePayload(raw)
	raw = strings.Replace(raw, original.Signature, sig, 1)
	store := &testStore{key: key}
	clock := &testClock{now}
	request := usecase.QRVerificationRequest{QRGate: usecase.QRGate{FactoryCode: "BD", GateID: "bd-01"}, RawQR: raw}
	decision, err := New(Dependencies{Store: store, Signatures: qrsignature.Ed25519{}, IDs: identifier.UUID{}, Clock: clock}).Verify(context.Background(), request)
	if err != nil || decision.Reason != InvalidLifetime || store.claims != 0 {
		t.Fatalf("wrong TTL decision: %+v %v", decision, err)
	}
	for _, phase := range []string{"claim", "commit"} {
		t.Run(phase, func(t *testing.T) {
			raw, key, _, now := fixture(t)
			failure := errors.New("database failed")
			store := &testStore{key: key}
			if phase == "claim" {
				store.claimError = failure
			} else {
				store.commitError = failure
			}
			request.RawQR = raw
			result, err := New(Dependencies{Store: store, Signatures: qrsignature.Ed25519{}, IDs: identifier.UUID{}, Clock: &testClock{now}}).Verify(context.Background(), request)
			if !errors.Is(err, failure) || result.Allowed || result.VerificationID != "" || store.committed {
				t.Fatal("failed transaction exposed grant")
			}
		})
	}
}

func TestStrictPayloadParsing(t *testing.T) {
	raw, _, _, _ := fixture(t)
	for name, invalid := range map[string]string{
		"duplicate":      strings.Replace(raw, `"version": 1`, `"version": 1,"version":1`, 1),
		"unknown":        strings.Replace(raw, `"version": 1`, `"other":1,"version":1`, 1),
		"null":           strings.Replace(raw, `"version": 1`, `"version":null`, 1),
		"float":          strings.Replace(raw, `1795743490`, `1795743490.0`, 1),
		"exponent":       strings.Replace(raw, `1795743490`, `1795743490e0`, 1),
		"quoted number":  strings.Replace(raw, `1795743490`, `"1795743490"`, 1),
		"negative zero":  strings.Replace(raw, `1795743490`, `-0`, 1),
		"unsafe integer": strings.Replace(raw, `1795743490`, `9007199254740992`, 1),
		"padding":        strings.Replace(raw, `AAECAwQFBgcICQoLDA0ODw`, `AAECAwQFBgcICQoLDA0ODw==`, 1),
		"unused bits":    strings.Replace(raw, `AAECAwQFBgcICQoLDA0ODw`, `AAECAwQFBgcICQoLDA0ODx`, 1),
		"trailing":       raw + ` {}`,
		"oversize":       strings.Repeat(" ", MaxPayloadBytes) + raw,
		"invalid utf8":   "\xff" + raw,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodePayload(invalid); err == nil {
				t.Fatal("invalid QR accepted")
			}
		})
	}
	// Outer ordering/whitespace are not signing bytes; the independent fixture
	// remains valid after ordinary JSON serialization of the outer object.
	var outer map[string]any
	if err := json.Unmarshal([]byte(raw), &outer); err != nil {
		t.Fatal(err)
	}
	changed, _ := json.Marshal(outer)
	p, err := decodePayload(string(changed))
	if err != nil {
		t.Fatal(err)
	}
	_, key, _, _ := fixture(t)
	if !(qrsignature.Ed25519{}).Verify(key.PublicKey, p.signingBytes(), p.signature) {
		t.Fatal("outer reordering broke signature")
	}
}
