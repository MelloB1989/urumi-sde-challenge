package utils

import (
	"crypto/rand"
	"encoding/base32"
	"strings"
)

func GenerateK8sID() string {
	b := make([]byte, 5)
	rand.Read(b)

	id := strings.ToLower(base32.StdEncoding.
		WithPadding(base32.NoPadding).
		EncodeToString(b))

	id = strings.TrimRight(id, "=")

	return id
}
