package dto

import "time"

type GrantRoleRequest struct {
	RoleCode    string  `json:"role_code" binding:"required"`
	FactoryCode *string `json:"factory_code,omitempty"`
}

type RoleGrant struct {
	GrantID     string     `json:"grant_id,omitempty"`
	AccountID   string     `json:"account_id,omitempty"`
	RoleCode    string     `json:"role_code,omitempty"`
	FactoryCode *string    `json:"factory_code"`
	GrantedAt   *time.Time `json:"granted_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

type Principal struct {
	AccountID           string              `json:"accountId"`
	EmployeeID          string              `json:"employeeId"`
	Username            string              `json:"username"`
	DisplayName         string              `json:"displayName"`
	Permissions         []string            `json:"permissions"`
	PermissionFactories map[string][]string `json:"permissionFactories"`
	FactoryScope        *string             `json:"factoryScope"`
	Roles               []RoleGrant         `json:"roles"`
}
