package oauth

import (
	"crypto/rand"
	"encoding/base64"
)

func newToken(prefix string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no safe way to continue without randomness
	}
	return prefix + "_" + base64.RawURLEncoding.EncodeToString(b)
}
