package accountrole

import "time"

// PermissionScope is the effective factory scope of an account permission.
type PermissionScope struct {
	AllFactories bool
	FactoryIDs   []string
}

func (s PermissionScope) Contains(factoryID string) bool {
	if s.AllFactories {
		return true
	}
	for _, id := range s.FactoryIDs {
		if id == factoryID {
			return true
		}
	}
	return false
}
func (s PermissionScope) Empty() bool { return !s.AllFactories && len(s.FactoryIDs) == 0 }

type AccountRole struct {
	AccountRoleID string
	AccountID     string
	RoleID        string
	FactoryID     *string
	GrantedBy     *string
	GrantedAt     time.Time
	RevokedBy     *string
	RevokedAt     *time.Time
}
