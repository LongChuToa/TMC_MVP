package model

import (
	"time"
)

type GrantRole struct { RoleCode string; FactoryCode *string }
type RoleGrant struct { GrantID, AccountID, RoleCode string; FactoryCode *string; GrantedAt time.Time }
