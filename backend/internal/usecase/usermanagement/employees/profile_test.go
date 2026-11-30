package employees

import (
	"context"
	"errors"
	"testing"
	"time"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/factory"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase/usermanagement/port"
)

const profileAccountID = "a0000000-0000-4000-8000-000000000001"
const profileEmployeeID = "e0000000-0000-4000-8000-000000000001"
const profileFactoryID = "f0000000-0000-4000-8000-000000000001"

type profileTransactions struct {
	repositories port.Repositories
	called       bool
}

func (u *profileTransactions) Within(ctx context.Context, fn func(port.Repositories) error) error {
	u.called = true
	return fn(u.repositories)
}

type profileAccess struct {
	port.AccessReader
	err error
	t   *testing.T
}

func (r profileAccess) UsableEmployeeID(_ context.Context, accountID string) (string, error) {
	r.t.Helper()
	if accountID != profileAccountID {
		r.t.Fatal("Profile used an account other than the authenticated account")
	}
	return profileEmployeeID, r.err
}

type profileEmployees struct {
	port.EmployeeRepository
	profile *employee.Employee
	t       *testing.T
}

func (r profileEmployees) FindByID(_ context.Context, employeeID string) (*employee.Employee, error) {
	r.t.Helper()
	if employeeID != profileEmployeeID {
		r.t.Fatal("Profile did not use the employee resolved from the authenticated account")
	}
	return r.profile, nil
}

type profileGrants struct {
	accountrole.Repository
	self, pii bool
	t         *testing.T
}

func (r profileGrants) HasPermission(_ context.Context, accountID, code string, factoryID *string) (bool, error) {
	r.t.Helper()
	if accountID != profileAccountID || factoryID == nil || *factoryID != profileFactoryID {
		r.t.Fatal("Profile permission check used the wrong account or factory scope")
	}
	switch code {
	case "profile:read_self":
		return r.self, nil
	case "employee:read_pii":
		return r.pii, nil
	default:
		r.t.Fatalf("Self profile unexpectedly requires permission %s", code)
		return false, nil
	}
}

type profileFactories struct{ factory.Repository }

func (profileFactories) FindByID(context.Context, string) (*factory.Factory, error) {
	return &factory.Factory{FactoryID: profileFactoryID, Code: "BD"}, nil
}

type profilePII struct {
	port.NationalIDProtector
	decryptions int
}

func (p *profilePII) Decrypt([]byte) (string, error) {
	p.decryptions++
	return "test-national-id", nil
}

func TestGetSelfAuthorizationAndPII(t *testing.T) {
	for _, test := range []struct {
		name      string
		accountID string
		accessErr error
		self, pii bool
		wantErr   error
	}{
		{name: "employee without directory permission", accountID: profileAccountID, self: true},
		{name: "PII requires its existing scoped permission", accountID: profileAccountID, self: true, pii: true},
		{name: "missing self permission", accountID: profileAccountID, wantErr: fault.Denied},
		{name: "unusable account", accountID: profileAccountID, accessErr: fault.Unauthenticated, self: true, wantErr: fault.Unauthenticated},
		{name: "invalid account", accountID: "invalid", self: true, wantErr: fault.Unauthenticated},
	} {
		t.Run(test.name, func(t *testing.T) {
			email, phone := "employee@example.test", "0123456789"
			pii := &profilePII{}
			transactions := &profileTransactions{repositories: port.Repositories{
				Access: profileAccess{err: test.accessErr, t: t},
				Employees: profileEmployees{t: t, profile: &employee.Employee{
					EmployeeID: profileEmployeeID, EmployeeCode: "TMC-BD-0001", FactoryID: profileFactoryID,
					FullName: "Test Employee", HiredOn: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
					Status: employee.StatusActive, Version: 3, WorkEmail: &email, PhoneNumber: &phone,
					NationalIDCiphertext: []byte("encrypted fixture"),
				}},
				Grants: profileGrants{self: test.self, pii: test.pii, t: t}, Factories: profileFactories{},
			}}
			service := New(Dependencies{Transactions: transactions, NationalIDs: pii})
			result, err := service.GetSelf(context.Background(), test.accountID)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("GetSelf error = %v, want %v", err, test.wantErr)
			}
			if test.accountID == "invalid" && transactions.called {
				t.Fatal("Invalid identity reached the database")
			}
			if err != nil {
				if pii.decryptions != 0 {
					t.Fatal("Denied request decrypted PII")
				}
				return
			}
			if result.EmployeeID != profileEmployeeID || result.Version != 3 {
				t.Fatal("Wrong self identity or version")
			}
			if test.pii {
				if result.WorkEmail == nil || *result.WorkEmail != email || result.PhoneNumber == nil || *result.PhoneNumber != phone || result.NationalID == nil || *result.NationalID != "test-national-id" || pii.decryptions != 1 {
					t.Fatal("Permitted PII was not projected")
				}
			} else if result.WorkEmail != nil || result.PhoneNumber != nil || result.NationalID != nil || pii.decryptions != 0 {
				t.Fatal("Self permission exposed PII without employee:read_pii")
			}
		})
	}
}
