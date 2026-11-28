package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/policy"
)


type Idempotency struct { cipher port.ResponseCipher; clock port.Clock }
func NewIdempotency(cipher port.ResponseCipher, clock port.Clock) *Idempotency {
 return &Idempotency{cipher: cipher, clock: clock}
}
func (i *Idempotency) Run(ctx context.Context, store port.ReplayRepository, actor model.Actor, meta model.Metadata, operation string, kind model.ResultKind, input, output any, mutate func() error) error {
	if meta.IdempotencyKey == "" { return mutate() }
	if !policy.Text(meta.IdempotencyKey, 100, true) { return fault.Validation("Invalid Idempotency-Key.") }
	canonical, err := json.Marshal(struct {
		Command any
		Payload json.RawMessage
	}{input, meta.Payload})
	if err != nil { return err }
	hash := sha256.Sum256(canonical)
	stored, err := store.Claim(ctx, actor.AccountID, meta.IdempotencyKey, operation, hash[:], i.clock.Now())
	if err != nil { return err }
	if stored != nil {
		plain, err := i.cipher.Open(stored)
		if err != nil { return err }
		return json.Unmarshal(plain, output)
	}
	if err = mutate(); err != nil { return err }
	plain, err := json.Marshal(output)
	if err != nil { return err }
	sealed, err := i.cipher.Seal(plain)
	if err != nil { return err }
	return store.Save(ctx, actor.AccountID, meta.IdempotencyKey, kind, sealed)
}
