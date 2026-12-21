package traceid

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// New returns a request identifier suitable for logs and response headers.
func New() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err == nil {
		return hex.EncodeToString(value[:])
	}

	return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
}
