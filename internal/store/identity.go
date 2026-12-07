package store

import (
	"crypto/sha256"
	"encoding/hex"
)

// DeriveRequestID produces a stable identity for a payload when the client
// does not supply an explicit X-Request-Id. Retrying the identical body keeps
// the same identity.
func DeriveRequestID(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "req_" + hex.EncodeToString(sum[:16])
}
