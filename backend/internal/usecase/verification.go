package usecase

import (
	"context"
	"time"
)

// IQrVerification is M1's interface for M2. Only an explicit, unexpired Allowed
// decision may authorize a gate. An error never authorizes entry.
type IQrVerification interface {
	Verify(context.Context, QRVerificationRequest) (QRVerificationDecision, error)
	VerifyEmergency(context.Context, EmergencyVerificationRequest) (QRVerificationDecision, error)
}

type OpaqueTokenHasher interface{ Hash(string) []byte }

// Consume atomically marks an ISSUED, unexpired token used and persists its
// audit/outbox in the same transaction. Repeated consumption never grants entry.
type EmergencyTokenConsumer interface {
	Consume(context.Context, EmergencyTokenConsumption) (bool, error)
}

// WithinEmergency locks employee before token, sharing the lock order used by
// credential/status mutations. A missing hash is passed as nil. Errors roll back.
type EmergencyVerificationStore interface {
	WithinEmergency(context.Context, []byte, func(*EmergencyVerificationToken, EmergencyTokenConsumer) error) error
}

type QRSignatureVerifier interface {
	Verify(publicKey, message, signature []byte) bool
}

type QRNonceClaimer interface {
	Claim(context.Context, QRNonceClaim) (bool, error)
}

// WithinKey serializes with employee/credential mutations and commits the
// nonce claim with the state check. A missing key is passed as nil. Callback
// errors or commit failures must roll back and must never produce a grant.
type QRVerificationStore interface {
	WithinKey(context.Context, string, func(*QRVerificationKey, QRNonceClaimer) error) error
}

type QRNonceMaintenance interface {
	Prune(context.Context, time.Time) error
}
