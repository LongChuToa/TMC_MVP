package useraccount

import "time"

type Status string

const (
	StatusActive   Status = "ACTIVE"
	StatusLocked   Status = "LOCKED"
	StatusDisabled Status = "DISABLED"
)

type UserAccount struct {
	AccountID         string
	EmployeeID        string
	Username          string
	PasswordHash      string
	Status            Status
	FailedLoginCount  int
	LockedUntil       *time.Time
	MFAEnabled        bool
	LastLoginAt       *time.Time
	PasswordChangedAt time.Time
	Version           int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
