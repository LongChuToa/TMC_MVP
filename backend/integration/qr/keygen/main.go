// keygen emits a public-only fixture for Swagger credential registration.
// The private key is discarded: this fixture cannot create signed QR codes.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot generate development public key")
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]string{
		"platform": "WEB_PWA", "public_key": base64.StdEncoding.EncodeToString(public), "model": "Swagger credential demo",
	})
}
