package model

import (
	"TMC_MVP/internal/domain/employee"
)

type CreateEmployee struct {
	EmployeeCode, FactoryCode, FullName, HiredOn, Username, Password string
	WorkEmail, PhoneNumber, NationalID *string
	Department, JobTitle, ShiftCode, HRExternalID *string
}
type EmployeeProfile struct {
	AccountID, EmployeeID, EmployeeCode, FactoryCode, FullName string
	WorkEmail, PhoneNumber, NationalID *string
	Department, JobTitle, ShiftCode *string
	Status employee.Status
	HiredOn string
	TerminatedOn *string
	Version int
}
type EmployeePage struct { Items []EmployeeProfile; NextCursor *string }
type EmployeeQuery struct { Factory, Status, Query, Cursor string; Limit int }
type StatusChange struct { Status employee.Status; Reason string; TerminatedOn *string }
type Revocations struct { QRCredentials, EmergencyTokens int }
type StatusResult struct { EmployeeID string; Status employee.Status; Version int; Revoked Revocations }
