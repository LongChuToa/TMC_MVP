package verification

import (
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
	"context"
	"crypto/hmac"
	"time"
)

const (
	EmergencyAccepted    = "EMERGENCY_TOKEN_ACCEPTED"
	EmergencyMalformed   = "EMERGENCY_TOKEN_MALFORMED"
	EmergencyUnusable    = "EMERGENCY_TOKEN_UNUSABLE"
	EmergencyNotYetValid = "EMERGENCY_TOKEN_NOT_YET_VALID"
	EmergencyExpired     = "EMERGENCY_TOKEN_EXPIRED"
	EmergencyReplayed    = "EMERGENCY_TOKEN_REPLAYED"
)

func (s *Service) VerifyEmergency(ctx context.Context, input usecase.EmergencyVerificationRequest) (usecase.QRVerificationDecision, error) {
	if !usecase.ValidFactoryCode(input.FactoryCode) || !gatePattern.MatchString(input.GateID) ||
		(input.RequestID != "" && !usecase.ValidUUID(input.RequestID)) {
		return usecase.QRVerificationDecision{}, fault.Validation("Invalid trusted gate context or request ID.")
	}
	id := s.ids.New()
	if input.RequestID == "" {
		input.RequestID = id
	}
	decision := usecase.QRVerificationDecision{Reason: EmergencyMalformed, VerificationID: id, RequestID: input.RequestID, QRGate: input.QRGate}
	// Issuance produces canonical base64url of 32 random bytes. Hash the original
	// token text exactly as the issuer does; never accept a caller-supplied hash.
	if len(input.RawToken) != 43 {
		return decision, nil
	}
	if _, err := canonicalURL(input.RawToken, 32); err != nil {
		return decision, nil
	}
	hash := s.hasher.Hash(input.RawToken)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err := s.emergencies.WithinEmergency(ctx, hash, func(token *usecase.EmergencyVerificationToken, consumer usecase.EmergencyTokenConsumer) error {
		decision.Reason = EmergencyUnusable
		if token == nil || len(hash) != 32 || !hmac.Equal(token.TokenHash, hash) {
			return nil
		}
		if token.Status == "USED" {
			decision.Reason = EmergencyReplayed
			return nil
		}
		if token.Status != "ISSUED" || !token.ValidUntil.After(token.ValidFrom) || token.ValidUntil.Sub(token.ValidFrom) > 72*time.Hour {
			return nil
		}
		now := s.clock.Now().UTC()
		if now.Before(token.ValidFrom) {
			decision.Reason = EmergencyNotYetValid
			return nil
		}
		if !now.Before(token.ValidUntil) {
			decision.Reason = EmergencyExpired
			return nil
		}
		if token.CredentialStatus != "ACTIVE" || token.DeviceStatus != "ACTIVE" || token.DeviceEmployeeID != token.EmployeeID || !now.Before(token.NotAfter) {
			decision.Reason = KeyUnusable
			return nil
		}
		if token.EmployeeStatus != "ACTIVE" {
			decision.Reason = EmployeeNotEligible
			return nil
		}
		if token.FactoryCode != input.FactoryCode {
			decision.Reason = FactoryNotAllowed
			return nil
		}
		consumed, err := consumer.Consume(ctx, usecase.EmergencyTokenConsumption{TokenID: token.TokenID, TokenHash: hash,
			EmployeeID: token.EmployeeID, FactoryID: token.FactoryID, GateID: input.GateID, VerificationID: id, RequestID: input.RequestID, UsedAt: now})
		if err != nil {
			return err
		}
		if !consumed {
			decision.Reason = EmergencyReplayed
			return nil
		}
		// The token may live for 72 hours, but a gate decision must be acted on
		// promptly and at most once, just like a Dynamic QR decision.
		until := now.Add(30 * time.Second)
		if token.ValidUntil.Before(until) {
			until = token.ValidUntil
		}
		if token.NotAfter.Before(until) {
			until = token.NotAfter
		}
		until = until.UTC()
		decision.Allowed, decision.Reason = true, EmergencyAccepted
		decision.EmployeeID, decision.KeyID, decision.ValidUntil = token.EmployeeID, token.KeyID, &until
		return nil
	})
	if err != nil {
		return usecase.QRVerificationDecision{}, err
	}
	if err := ctx.Err(); err != nil {
		return usecase.QRVerificationDecision{}, err
	}
	if decision.Allowed && !s.clock.Now().Before(*decision.ValidUntil) {
		decision.Allowed, decision.Reason = false, EmergencyExpired
		decision.EmployeeID, decision.KeyID, decision.ValidUntil = "", "", nil
	}
	return decision, nil
}
