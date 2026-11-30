package role

import "time"

type Role struct {
	RoleID      string
	Code        string
	Name        string
	Description *string
	IsSystem    bool
	CreatedAt   time.Time
}
