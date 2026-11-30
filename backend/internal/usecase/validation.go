package usecase

import (
	"encoding/base64"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
)

// Binary keys and hashes use standard, padded base64, as specified by the API.
func Decode32(value string) ([]byte, error) {
	data, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil || len(data) != 32 || base64.StdEncoding.EncodeToString(data) != value {
		return nil, fault.Validation("Expected a base64-encoded 32-byte value.")
	}
	return data, nil
}

var (
	uuidPattern    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	codePattern    = regexp.MustCompile(`^TMC-[A-Z]{2}-[0-9]{4,6}$`)
	factoryPattern = regexp.MustCompile(`^[A-Z]{2,8}$`)
	rolePattern    = regexp.MustCompile(`^[A-Z][A-Z_]{1,39}$`)
)

func ValidUUID(value string) bool         { return uuidPattern.MatchString(value) }
func ValidEmployeeCode(value string) bool { return codePattern.MatchString(value) }
func Text(value string, max int, required bool) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max &&
		!strings.ContainsRune(value, '\x00') && (!required || strings.TrimSpace(value) != "")
}
func Optional(value *string, max int) bool { return value == nil || Text(*value, max, false) }
func ParseDate(value string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil || parsed.Year() < 1 || parsed.Format("2006-01-02") != value {
		return time.Time{}, fault.Validation("Expected a valid date in YYYY-MM-DD format.")
	}
	return parsed, nil
}
func ValidateProfile(e *employee.Employee, nationalID *string) error {
	if !Text(e.FullName, 150, true) || !Optional(e.Department, 100) || !Optional(e.JobTitle, 100) ||
		!Optional(e.ShiftCode, 20) || !Optional(e.HRExternalID, 50) || !Optional(e.PhoneNumber, 20) || !Optional(nationalID, 256) {
		return fault.Validation("Invalid employee profile fields.")
	}
	if e.WorkEmail != nil {
		address, err := mail.ParseAddress(*e.WorkEmail)
		if err != nil || address.Address != *e.WorkEmail || !Text(*e.WorkEmail, 254, true) {
			return fault.Validation("Invalid work_email.")
		}
	}
	return nil
}
func ValidStatus(status employee.Status) bool {
	switch status {
	case employee.StatusActive, employee.StatusOnLeave, employee.StatusSuspended, employee.StatusTerminated:
		return true
	}
	return false
}
func CanTransition(from, to employee.Status) bool {
	switch from {
	case employee.StatusActive:
		return to == employee.StatusOnLeave || to == employee.StatusSuspended || to == employee.StatusTerminated
	case employee.StatusOnLeave:
		return to == employee.StatusActive || to == employee.StatusSuspended || to == employee.StatusTerminated
	case employee.StatusSuspended:
		return to == employee.StatusActive || to == employee.StatusTerminated
	}
	return false
}

func ValidFactoryCode(value string) bool { return factoryPattern.MatchString(value) }
func ValidRoleCode(value string) bool    { return rolePattern.MatchString(value) }

func applyEmployeePatch(e *employee.Employee, patch map[string]*string) (*string, map[string]any, error) {
	var nationalID *string
	changes := map[string]any{}
	for name, value := range patch {
		switch name {
		case "full_name":
			if value == nil {
				return nil, nil, fault.Validation("full_name cannot be null.")
			}
			e.FullName = *value
		case "work_email":
			e.WorkEmail = value
		case "phone_number":
			e.PhoneNumber = value
		case "national_id":
			nationalID = value
		case "department":
			e.Department = value
		case "job_title":
			e.JobTitle = value
		case "shift_code":
			e.ShiftCode = value
		case "hr_external_id":
			e.HRExternalID = value
		default:
			return nil, nil, fault.Validation("Unknown or immutable profile field: " + name)
		}
		switch name {
		case "full_name", "work_email", "phone_number", "national_id", "hr_external_id":
			changes[name] = "***masked***"
		default:
			changes[name] = map[string]any{"to": value}
		}
	}
	if err := ValidateProfile(e, nationalID); err != nil {
		return nil, nil, err
	}
	return nationalID, changes, nil
}
