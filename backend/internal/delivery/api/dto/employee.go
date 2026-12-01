package dto

import "time"

type EmployeeStatus string

const (
	EmployeeStatusActive     EmployeeStatus = "ACTIVE"
	EmployeeStatusOnLeave    EmployeeStatus = "ON_LEAVE"
	EmployeeStatusSuspended  EmployeeStatus = "SUSPENDED"
	EmployeeStatusTerminated EmployeeStatus = "TERMINATED"
)

type Employee struct {
	Username      string         `json:"username,omitempty"`
	AccountStatus string         `json:"account_status,omitempty"`
	LockedUntil   *time.Time     `json:"locked_until,omitempty"`
	AccountID     string         `json:"account_id,omitempty"`
	EmployeeID    string         `json:"employee_id,omitempty"`
	EmployeeCode  string         `json:"employee_code,omitempty"`
	FactoryCode   string         `json:"factory_code,omitempty"`
	FullName      string         `json:"full_name,omitempty"`
	Department    *string        `json:"department,omitempty"`
	JobTitle      *string        `json:"job_title,omitempty"`
	ShiftCode     *string        `json:"shift_code,omitempty"`
	HiredOn       string         `json:"hired_on,omitempty"`
	TerminatedOn  *string        `json:"terminated_on,omitempty"`
	Status        EmployeeStatus `json:"status,omitempty"`
	PhoneNumber   *string        `json:"phone_number,omitempty"`
	WorkEmail     *string        `json:"work_email,omitempty"`
	NationalID    *string        `json:"national_id,omitempty"`
	Version       *int           `json:"version,omitempty"`
}

type EmployeeIDParams struct {
	ID string `uri:"id" binding:"required,uuid"`
}

type ListEmployeesQuery struct {
	Factory string          `form:"factory" binding:"omitempty,min=2,max=8"`
	Status  *EmployeeStatus `form:"status" binding:"omitempty,oneof=ACTIVE ON_LEAVE SUSPENDED TERMINATED"`
	Query   string          `form:"q" binding:"omitempty,max=256"`
	Cursor  string          `form:"cursor" binding:"omitempty,max=20"`
	Limit   int             `form:"limit" binding:"min=1,max=100"`
}

type EmployeeCreateRequest struct {
	EmployeeCode string  `json:"employee_code" binding:"required"`
	FactoryCode  string  `json:"factory_code" binding:"required"`
	FullName     string  `json:"full_name" binding:"required"`
	HiredOn      string  `json:"hired_on" binding:"required,datetime=2006-01-02"`
	Username     string  `json:"username" binding:"required"`
	Password     string  `json:"password" binding:"required"`
	WorkEmail    *string `json:"work_email"`
	PhoneNumber  *string `json:"phone_number"`
	NationalID   *string `json:"national_id"`
	Department   *string `json:"department"`
	JobTitle     *string `json:"job_title"`
	ShiftCode    *string `json:"shift_code"`
	HRExternalID *string `json:"hr_external_id"`
}

// Map membership distinguishes an omitted field from an explicit JSON null.
type EmployeeUpdateRequest map[string]*string

type EmployeePage struct {
	Items      []Employee `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

type ChangeEmployeeStatusRequest struct {
	Status       EmployeeStatus `json:"status" binding:"required,oneof=ACTIVE ON_LEAVE SUSPENDED TERMINATED"`
	Reason       string         `json:"reason" binding:"required"`
	TerminatedOn *string        `json:"terminated_on,omitempty" binding:"omitempty,datetime=2006-01-02"`
}

type ChangeEmployeeStatusResponse struct {
	EmployeeID string           `json:"employee_id"`
	Status     EmployeeStatus   `json:"status"`
	Revoked    RevokedResources `json:"revoked"`
}

type RevokedResources struct {
	QRCredentials   int `json:"qr_credentials"`
	EmergencyTokens int `json:"emergency_tokens"`
}

type EmployeeAccessStatus struct {
	EmployeeCode   string         `json:"employee_code"`
	FactoryCode    string         `json:"factory_code"`
	EmployeeStatus EmployeeStatus `json:"employee_status"`
	ActiveKeyID    *string        `json:"active_key_id,omitempty"`
	MayEnter       bool           `json:"may_enter"`
}

type EmployeeBasic map[string]any
