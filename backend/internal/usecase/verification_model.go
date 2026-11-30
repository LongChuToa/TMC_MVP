package usecase

import "time"

// QRGate is trusted caller context supplied by M2 or an authenticated adapter.
type QRGate struct {
	FactoryCode string `json:"factory_code"`
	GateID      string `json:"gate_id"`
}

type QRVerificationRequest struct {
	QRGate
	RawQR     string
	RequestID string
}

type EmergencyVerificationRequest struct {
	QRGate
	RawToken  string
	RequestID string
}

type QRVerificationDecision struct {
	Allowed        bool   `json:"allowed"`
	Reason         string `json:"reason"`
	VerificationID string `json:"verification_id"`
	RequestID      string `json:"request_id"`
	QRGate
	EmployeeID string     `json:"employee_id,omitempty"`
	KeyID      string     `json:"key_id,omitempty"`
	ValidUntil *time.Time `json:"valid_until,omitempty"`
}

// QRVerificationKey contains only the state needed for an access decision.
type QRVerificationKey struct {
	KeyID, EmployeeID, FactoryID, FactoryCode                                   string
	Algorithm, CredentialStatus, DeviceStatus, DeviceEmployeeID, EmployeeStatus string
	PublicKey                                                                   []byte
	TokenTTLSeconds                                                             int
	NotAfter                                                                    time.Time
}

// EmergencyVerificationToken joins token state with its current credential,
// device and employee. The verifier never trusts identity supplied by a scan.
type EmergencyVerificationToken struct {
	QRVerificationKey
	TokenID, CredentialID, Status string
	TokenHash                     []byte
	ValidFrom, ValidUntil         time.Time
}

type EmergencyTokenConsumption struct {
	TokenID, EmployeeID, FactoryID, GateID, VerificationID, RequestID string
	TokenHash                                                         []byte
	UsedAt                                                            time.Time
}

type QRNonceClaim struct {
	KeyID                                                    string
	Nonce                                                    []byte
	EmployeeID, FactoryID, GateID, VerificationID, RequestID string
	ClaimedAt                                                time.Time
}
