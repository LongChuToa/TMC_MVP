package port

import (
	"time"
)


type PasswordHasher interface { Hash(string) (string, error) }
type PasswordVerifier interface { Verify(string, string) bool }
type Passwords interface { PasswordHasher; PasswordVerifier }

type TokenIssuer interface { Issue(string, time.Time) (string, error) }
type TokenVerifier interface { Verify(string, time.Time) (string, error) }
type AccessTokens interface { TokenIssuer; TokenVerifier }

type NationalIDReader interface { Decrypt([]byte) (string, error) }
type NationalIDEncryptor interface { Encrypt(string) ([]byte, []byte, error) }
type NationalIDProtector interface {
 NationalIDReader
 NationalIDEncryptor
}
type ResponseCipher interface {
 Seal([]byte) ([]byte, error)
 Open([]byte) ([]byte, error)
}
type PersonalData interface { NationalIDProtector; ResponseCipher }

type IDGenerator interface { New() (string, error) }
type Identifiers interface {
 IDGenerator
 ForRequest(string, string, string, string) (string, error)
}
type Secrets interface { New() (string, []byte, error); Hash(string) []byte }
type Clock interface { Now() time.Time }
