package dto

type AuditPage struct {
	Items      []Object `json:"items,omitempty"`
	NextCursor *string  `json:"next_cursor,omitempty"`
}
