// Package security preserves constructors used by cmd/server.
// Concrete adapters are organized by capability rather than by their consumers.
package security

import (
 "TMC_MVP/internal/infra/clock"
 "TMC_MVP/internal/infra/identifier"
 "TMC_MVP/internal/infra/security/password"
 "TMC_MVP/internal/infra/security/personaldata"
 "TMC_MVP/internal/infra/security/token"
)

type Passwords = password.Argon2id
type Tokens = token.JWT
type PersonalData = personaldata.AESGCM
type Identifiers = identifier.UUID
type Secrets = token.Opaque
type Clock = clock.System

func NewTokens(secret string) *Tokens { return token.New(secret) }
func NewPersonalData(encryptionKey,indexKey string) *PersonalData {
 return personaldata.New(encryptionKey,indexKey)
}
