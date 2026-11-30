package main

import (
	"TMC_MVP/internal/domain/employee"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/seeding"
)

func text(value string) *string { return &value }

// These development identities match the legacy SQL fixture. Passwords and
// ciphertext are supplied by the application adapters, never copied from SQL.
func fixtureUsers() []seeding.Fixture {
	return []seeding.Fixture{
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0001", FactoryCode: "BD", FullName: "Nguyễn Văn An",
				HiredOn: "2019-03-01", Username: "an.nguyen", HRExternalID: text("HR-000001"),
				WorkEmail: text("an.nguyen@tmc.vn"), PhoneNumber: text("0901000001"),
				Department: text("IT"), JobTitle: text("System Administrator"), ShiftCode: text("OFFICE"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
			Roles: []seeding.Role{{Code: "SYS_ADMIN"}},
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0002", FactoryCode: "BD", FullName: "Trần Thị Bình",
				HiredOn: "2020-06-15", Username: "binh.tran", HRExternalID: text("HR-000002"),
				WorkEmail: text("binh.tran@tmc.vn"), PhoneNumber: text("0901000002"), NationalID: text("000000000002"),
				Department: text("Human Resources"), JobTitle: text("HR Specialist"), ShiftCode: text("OFFICE"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
			Roles: []seeding.Role{{Code: "HR_STAFF"}},
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0003", FactoryCode: "BD", FullName: "Ngô Thị Kim",
				HiredOn: "2015-01-05", Username: "kim.ngo", HRExternalID: text("HR-000003"),
				WorkEmail: text("kim.ngo@tmc.vn"), PhoneNumber: text("0901000003"),
				Department: text("Board"), JobTitle: text("Deputy Director"), ShiftCode: text("OFFICE"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
			Roles: []seeding.Role{{Code: "EXECUTIVE"}},
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0413", FactoryCode: "BD", FullName: "Phạm Thị Dung",
				HiredOn: "2018-09-10", Username: "tmc-bd-0413", HRExternalID: text("HR-000413"),
				WorkEmail: text("dung.pham@tmc.vn"), PhoneNumber: text("0901000413"),
				Department: text("Production"), JobTitle: text("Line Supervisor"), ShiftCode: text("SHIFT_A"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
			Roles: []seeding.Role{{Code: "SUPERVISOR", FactoryCode: text("BD")}},
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0050", FactoryCode: "BD", FullName: "Hoàng Văn Em",
				HiredOn: "2021-02-01", Username: "tmc-bd-0050", HRExternalID: text("HR-000050"),
				PhoneNumber: text("0901000050"), Department: text("Security"),
				JobTitle: text("Security Guard"), ShiftCode: text("SHIFT_B"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
			Roles: []seeding.Role{{Code: "SECURITY_GUARD", FactoryCode: text("BD")}},
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0412", FactoryCode: "BD", FullName: "Lê Văn Cường",
				HiredOn: "2022-04-18", Username: "tmc-bd-0412", HRExternalID: text("HR-000412"),
				PhoneNumber: text("0901000412"), NationalID: text("000000000006"),
				Department: text("Production"), JobTitle: text("Machine Operator"), ShiftCode: text("SHIFT_A"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-LA-0001", FactoryCode: "LA", FullName: "Võ Thị Phương",
				HiredOn: "2023-01-09", Username: "tmc-la-0001", HRExternalID: text("HR-100001"),
				PhoneNumber: text("0902000001"), Department: text("Packaging"),
				JobTitle: text("Packaging Operator"), ShiftCode: text("SHIFT_A"),
			},
			EmployeeStatus: employee.StatusActive, AccountStatus: useraccount.StatusActive,
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-LA-0002", FactoryCode: "LA", FullName: "Đặng Văn Giang",
				HiredOn: "2021-11-22", Username: "tmc-la-0002", HRExternalID: text("HR-100002"),
				PhoneNumber: text("0902000002"), Department: text("Warehouse"),
				JobTitle: text("Forklift Driver"), ShiftCode: text("SHIFT_C"),
			},
			EmployeeStatus: employee.StatusOnLeave, AccountStatus: useraccount.StatusLocked,
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-LA-0003", FactoryCode: "LA", FullName: "Bùi Thị Hà",
				HiredOn: "2024-05-06", Username: "tmc-la-0003", HRExternalID: text("HR-100003"),
				PhoneNumber: text("0902000003"), Department: text("Packaging"),
				JobTitle: text("Quality Inspector"), ShiftCode: text("SHIFT_B"),
			},
			EmployeeStatus: employee.StatusSuspended, AccountStatus: useraccount.StatusActive,
		},
		{
			Employee: model.CreateEmployee{
				EmployeeCode: "TMC-BD-0099", FactoryCode: "BD", FullName: "Đỗ Văn Inh",
				HiredOn: "2020-08-03", Username: "tmc-bd-0099", HRExternalID: text("HR-000099"),
				PhoneNumber: text("0901000099"), Department: text("Production"),
				JobTitle: text("Machine Operator"), ShiftCode: text("SHIFT_B"),
			},
			EmployeeStatus: employee.StatusTerminated, AccountStatus: useraccount.StatusDisabled,
			TerminatedOn: text("2026-10-31"),
		},
	}
}
