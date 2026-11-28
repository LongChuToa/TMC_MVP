package identifier

import (
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
)

type UUID struct{}

func uuid(data []byte) string {
	s := hex.EncodeToString(data[:16])
	return s[:8]+"-"+s[8:12]+"-"+s[12:16]+"-"+s[16:20]+"-"+s[20:]
}
func (UUID) New() (string, error) {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil { return "", err }
	data[6], data[8] = data[6]&0x0f|0x40, data[8]&0x3f|0x80
	return uuid(data[:]), nil
}
func (g UUID) ForRequest(accountID, key, operation, label string) (string, error) {
	if key == "" { return g.New() }
	digest := sha256.Sum256([]byte(accountID+"\x00"+key+"\x00"+operation+"\x00"+label))
	digest[6], digest[8] = digest[6]&0x0f|0x80, digest[8]&0x3f|0x80
	return uuid(digest[:]), nil
}
