package verification

import (
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
	"context"
	"strings"
	"time"
)

const (
	Accepted            = "QR_ACCEPTED"
	Malformed           = "QR_MALFORMED"
	InvalidSignature    = "QR_INVALID_SIGNATURE"
	InvalidLifetime     = "QR_INVALID_LIFETIME"
	NotYetValid         = "QR_NOT_YET_VALID"
	Expired             = "QR_EXPIRED"
	KeyUnusable         = "QR_KEY_UNUSABLE"
	EmployeeNotEligible = "EMPLOYEE_NOT_ELIGIBLE"
	FactoryNotAllowed   = "FACTORY_NOT_ALLOWED"
	Replayed            = "QR_REPLAYED"
)

type Service struct {
	store       usecase.QRVerificationStore
	signatures  usecase.QRSignatureVerifier
	ids         usecase.IDGenerator
	clock       usecase.Clock
	emergencies usecase.EmergencyVerificationStore
	hasher      usecase.OpaqueTokenHasher
}

type Dependencies struct {
	Store          usecase.QRVerificationStore
	Signatures     usecase.QRSignatureVerifier
	EmergencyStore usecase.EmergencyVerificationStore
	TokenHasher    usecase.OpaqueTokenHasher
	IDs            usecase.IDGenerator
	Clock          usecase.Clock
}

func New(d Dependencies) *Service {
	return &Service{store: d.Store, signatures: d.Signatures, ids: d.IDs, clock: d.Clock, emergencies: d.EmergencyStore, hasher: d.TokenHasher}
}

func (s *Service) Verify(ctx context.Context, input usecase.QRVerificationRequest) (usecase.QRVerificationDecision, error) {
	if !usecase.ValidFactoryCode(input.FactoryCode) || !gatePattern.MatchString(input.GateID) ||
		(input.RequestID != "" && !usecase.ValidUUID(input.RequestID)) {
		return usecase.QRVerificationDecision{}, fault.Validation("Invalid trusted gate context or request ID.")
	}
	id := s.ids.New()
	if input.RequestID == "" {
		input.RequestID = id
	}
	decision := usecase.QRVerificationDecision{Reason: Malformed, VerificationID: id, RequestID: input.RequestID, QRGate: input.QRGate}
	p, err := decodePayload(input.RawQR)
	if err != nil {
		return decision, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err = s.store.WithinKey(ctx, p.KeyID, func(key *usecase.QRVerificationKey, claims usecase.QRNonceClaimer) error {
		decision.Reason = KeyUnusable
		if key == nil || key.KeyID != p.KeyID || !strings.EqualFold(key.EmployeeID, p.EmployeeID) ||
			key.Algorithm != "ED25519" || key.CredentialStatus != "ACTIVE" || key.DeviceStatus != "ACTIVE" ||
			key.DeviceEmployeeID != key.EmployeeID || key.TokenTTLSeconds != 30 {
			return nil
		}
		if !s.signatures.Verify(key.PublicKey, p.signingBytes(), p.signature) {
			decision.Reason = InvalidSignature
			return nil
		}
		now := s.clock.Now().UTC()
		if p.ExpiresAt-p.IssuedAt != 30 {
			decision.Reason = InvalidLifetime
			return nil
		}
		if now.Before(time.Unix(p.IssuedAt, 0)) {
			decision.Reason = NotYetValid
			return nil
		}
		if !now.Before(time.Unix(p.ExpiresAt, 0)) {
			decision.Reason = Expired
			return nil
		}
		if !now.Before(key.NotAfter) {
			return nil
		}
		if key.EmployeeStatus != "ACTIVE" {
			decision.Reason = EmployeeNotEligible
			return nil
		}
		if key.FactoryCode != input.FactoryCode {
			decision.Reason = FactoryNotAllowed
			return nil
		}
		claimed, err := claims.Claim(ctx, usecase.QRNonceClaim{KeyID: p.KeyID, Nonce: p.nonce, EmployeeID: key.EmployeeID,
			FactoryID: key.FactoryID, GateID: input.GateID, VerificationID: id, RequestID: input.RequestID, ClaimedAt: now})
		if err != nil {
			return err
		}
		if !claimed {
			decision.Reason = Replayed
			return nil
		}
		until := time.Unix(p.ExpiresAt, 0).UTC()
		if key.NotAfter.Before(until) {
			until = key.NotAfter
		}
		decision.Allowed, decision.Reason = true, Accepted
		decision.EmployeeID, decision.KeyID, decision.ValidUntil = key.EmployeeID, p.KeyID, &until
		return nil
	})
	// Never leak a tentative grant if the transaction or commit failed.
	if err != nil {
		return usecase.QRVerificationDecision{}, err
	}
	if decision.Allowed && !s.clock.Now().Before(*decision.ValidUntil) {
		decision.Allowed, decision.Reason = false, Expired
		decision.EmployeeID, decision.KeyID, decision.ValidUntil = "", "", nil
	}
	return decision, nil
}

var _ usecase.IQrVerification = (*Service)(nil)
