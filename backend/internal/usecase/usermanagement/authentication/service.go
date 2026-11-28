package authentication

import (
	"context"
	"errors"
	"time"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
)


type Dependencies struct {
 Transactions port.UnitOfWork
 Passwords port.PasswordVerifier
 Tokens port.TokenIssuer
 IDs port.IDGenerator
 Secrets port.Secrets
 Clock port.Clock
}
type Service struct {
 transactions port.UnitOfWork
 passwords port.PasswordVerifier
 tokens port.TokenIssuer
 ids port.IDGenerator
 secrets port.Secrets
 clock port.Clock
 journal *workflow.Journal
}
func New(d Dependencies) *Service {
 return &Service{transactions:d.Transactions, passwords:d.Passwords, tokens:d.Tokens,
  ids:d.IDs, secrets:d.Secrets, clock:d.Clock, journal:workflow.NewJournal(d.IDs,d.Clock)}
}

func (s *Service) issue(ctx context.Context, r port.Repositories, accountID, familyID string, meta model.Metadata) (result model.SessionResult, tokenID string, err error) {
	now := s.clock.Now()
	access, err := s.tokens.Issue(accountID, now)
	if err != nil { return result, "", err }
	raw, hash, err := s.secrets.New()
	if err != nil { return result, "", err }
	tokenID, err = s.ids.New()
	if err != nil { return result, "", err }
	if familyID == "" { familyID = tokenID }
	session := &refreshtoken.RefreshToken{TokenID: tokenID, AccountID: accountID, FamilyID: familyID,
		TokenHash: hash, IssuedAt: now, ExpiresAt: now.Add(7*24*time.Hour)}
	if meta.UserAgent != "" { session.UserAgent = &meta.UserAgent }
	if meta.SourceIP != "" { session.SourceIP = &meta.SourceIP }
	if err = r.Sessions.Create(ctx, session); err != nil { return result, "", err }
	return model.SessionResult{AccessToken: access, RefreshToken: raw, ExpiresIn: 900}, tokenID, nil
}

func (s *Service) Login(ctx context.Context, input model.Login, meta model.Metadata) (result model.SessionResult, err error) {
	if !policy.Text(input.Username, 64, true) || !policy.Text(input.Password, 1024, true) { return result, fault.Validation("username and password are required.") }
	var outcome error
	err = s.transactions.Within(ctx, func(r port.Repositories) error {
		account, err := r.Accounts.LockByUsername(ctx, input.Username)
		if errors.Is(err, fault.Missing) {
			s.passwords.Verify("$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", input.Password)
			outcome = fault.Unauthenticated
			return nil
		}
		if err != nil { return err }
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil { return err }
		now := s.clock.Now()
		if account.Status == useraccount.StatusLocked && account.LockedUntil != nil && account.LockedUntil.After(now) { outcome = fault.AccountLocked; return nil }
		if account.Status == useraccount.StatusDisabled || e.Status == employee.StatusTerminated { outcome = fault.Unauthenticated; return nil }
		version := account.Version
		if account.Status == useraccount.StatusLocked { account.FailedLoginCount = 0 }
		valid := s.passwords.Verify(account.PasswordHash, input.Password)
		actor := model.Actor{AccountID: account.AccountID, EmployeeID: account.EmployeeID}
		if !valid {
			account.FailedLoginCount++
			account.Status, account.LockedUntil = useraccount.StatusActive, nil
			outcome = fault.Unauthenticated
			if account.FailedLoginCount >= 5 {
				until := now.Add(15*time.Minute)
				account.Status, account.LockedUntil, outcome = useraccount.StatusLocked, &until, fault.AccountLocked
			}
			if err = r.Accounts.Update(ctx, account, version); err != nil { return err }
			if account.Status == useraccount.StatusLocked {
				return s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.LOCK", "ACCOUNT", account.AccountID, &e.FactoryID,
					map[string]any{"status": "LOCKED", "failed_login_count": account.FailedLoginCount}, "Too many failed logins")
			}
			return nil
		}
		account.Status, account.FailedLoginCount, account.LockedUntil, account.LastLoginAt = useraccount.StatusActive, 0, nil, &now
		if err = r.Accounts.Update(ctx, account, version); err != nil { return err }
		result, _, err = s.issue(ctx, r, account.AccountID, "", meta)
		if err != nil { return err }
		return s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.LOGIN", "ACCOUNT", account.AccountID, &e.FactoryID, map[string]any{"status": "ACTIVE"}, "")
	})
	// Commit failed-attempt counters, lockouts and reuse revocations before reporting failures.
	if err == nil { err = outcome }
	return result, err
}

func (s *Service) Refresh(ctx context.Context, raw string, meta model.Metadata) (result model.SessionResult, err error) {
	if len(raw) != 43 { return result, fault.SessionExpired }
	var outcome error
	err = s.transactions.Within(ctx, func(r port.Repositories) error {
		session, err := r.Sessions.FindByHash(ctx, s.secrets.Hash(raw))
		if errors.Is(err, fault.Missing) { outcome = fault.SessionExpired; return nil }
		if err != nil { return err }
		now := s.clock.Now()
		if session.RevokedAt != nil {
			outcome = fault.SessionExpired
			if session.RevokeReason != nil && *session.RevokeReason == refreshtoken.RevokeReasonRotated {
				if err = r.Sessions.RevokeFamily(ctx, session.FamilyID, refreshtoken.RevokeReasonReuseDetected, now); err != nil { return err }
				return s.journal.Audit(ctx, r.Audit, model.Actor{AccountID: session.AccountID}, meta, "SESSION.REUSE", "ACCOUNT",
					session.AccountID, nil, map[string]any{"family_id": session.FamilyID}, "Refresh token reuse")
			}
			return nil
		}
		if !session.ExpiresAt.After(now) { outcome = fault.SessionExpired; return nil }
		account, err := r.Accounts.LockByID(ctx, session.AccountID)
		if err != nil { return err }
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil { return err }
		if account.Status != useraccount.StatusActive || e.Status == employee.StatusTerminated { outcome = fault.SessionExpired; return nil }
		var replacement string
		result, replacement, err = s.issue(ctx, r, account.AccountID, session.FamilyID, meta)
		if err != nil { return err }
		return r.Sessions.MarkRotated(ctx, session.TokenID, replacement, now)
	})
	if err == nil { err = outcome }
	return result, err
}

func (s *Service) Logout(ctx context.Context, raw string, meta model.Metadata) error {
	if raw == "" { return nil }
	if len(raw) != 43 { return fault.Validation("Invalid refresh token cookie.") }
	return s.transactions.Within(ctx, func(r port.Repositories) error {
		session, err := r.Sessions.FindByHash(ctx, s.secrets.Hash(raw))
		if errors.Is(err, fault.Missing) { return nil }
		if err != nil { return err }
		if err = r.Sessions.RevokeFamily(ctx, session.FamilyID, refreshtoken.RevokeReasonLogout, s.clock.Now()); err != nil { return err }
		return s.journal.Audit(ctx, r.Audit, model.Actor{AccountID: session.AccountID}, meta, "ACCOUNT.LOGOUT", "ACCOUNT", session.AccountID,
			nil, map[string]any{"family_id": session.FamilyID}, "")
	})
}
