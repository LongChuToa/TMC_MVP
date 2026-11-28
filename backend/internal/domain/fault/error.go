package fault

type Kind uint8

const (
	Invalid Kind = iota + 1
	Unauthorized
	Forbidden
	NotFound
	Conflict
	Locked
	Unprocessable
	Unavailable
	RateLimited
	Gone
)

// Error describes a failure without depending on a transport or database.
type Error struct {
	Kind    Kind
	Code    string
	Message string
}

func (e *Error) Error() string                  { return e.Message }
func New(kind Kind, code, message string) error { return &Error{kind, code, message} }
func Validation(message string) error           { return New(Invalid, "VALIDATION_FAILED", message) }

var (
	Missing         = &Error{NotFound, "NOT_FOUND", "Resource not found."}
	Stale           = &Error{Conflict, "VERSION_CONFLICT", "Resource version does not match."}
	Denied          = &Error{Forbidden, "FORBIDDEN", "Insufficient permission."}
	Unauthenticated = &Error{Unauthorized, "UNAUTHORIZED", "Invalid credentials or access token."}
	SessionExpired  = &Error{Unauthorized, "SESSION_EXPIRED", "Session is invalid or expired."}
	AccountLocked   = &Error{Locked, "ACCOUNT_LOCKED", "Account is temporarily locked."}
)
