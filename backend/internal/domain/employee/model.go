package employee

import "time"

type Status string

const (
	StatusActive     Status = "ACTIVE"
	StatusOnLeave    Status = "ON_LEAVE"
	StatusSuspended  Status = "SUSPENDED"
	StatusTerminated Status = "TERMINATED"
)

type Employee struct {
	EmployeeID           string
	EmployeeCode         string
	FactoryID            string
	FullName             string
	WorkEmail            *string
	PhoneNumber          *string
	NationalIDCiphertext []byte
	NationalIDHash       []byte
	Department           *string
	JobTitle             *string
	ShiftCode            *string
	HRExternalID         *string
	Status               Status
	HiredOn              time.Time
	TerminatedOn         *time.Time
	Version              int
	CreatedAt            time.Time
	UpdatedAt            time.Time
	CreatedBy            *string
	UpdatedBy            *string
}
