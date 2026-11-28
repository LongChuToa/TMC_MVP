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
	FactoryCode *string    `json:"factory_code,omitempty"`
	GrantedAt   *time.Time `json:"granted_at,omitempty"`
}
