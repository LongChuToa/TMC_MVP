package model

import (
	"TMC_MVP/internal/domain/employee"
)

type BasicEmployee struct {
	EmployeeID, EmployeeCode, FullName, FactoryCode string
	Department, JobTitle, ShiftCode *string
	Status employee.Status
	Version int
}
type AccessStatus struct {
	EmployeeCode, FactoryCode string
	EmployeeStatus employee.Status
	ActiveKeyID *string
	MayEnter bool
}
