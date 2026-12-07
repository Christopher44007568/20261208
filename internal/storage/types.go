package storage

import "time"

// Status is the record lifecycle state.
type Status string

const (
	// StatusSanitized means cleaning finished and the result is written back,
	// but the user has not confirmed release yet. The record MUST NOT be
	// treated as a successful foreignObject cleaning.
	StatusSanitized Status = "sanitized_pending_confirmation"
	// StatusConfirmed means the user released the cleaned SVG to the canvas.
	StatusConfirmed Status = "confirmed"
	// StatusCanceled means the user refused release; the canvas shows a
	// placeholder again.
	StatusCanceled Status = "canceled"
	// StatusRejected means the input failed structural validation.
	StatusRejected Status = "rejected"
)

// Record is the persisted per-upload document.
type Record struct {
	ID string `json:"id"`
	// OriginalName is the file name supplied at import time. It is never used
	// as an identity key, so re-importing the same name creates a new record
	// whenever the content differs.
	OriginalName string `json:"originalName"`
	// ContentHash is the SHA-256 of the raw upload, the true version identity.
	ContentHash string `json:"contentHash"`
	// Size of the raw upload in bytes.
	Size   int    `json:"size"`
	Status Status `json:"status"`
	// Findings captured by the sanitizer.
	FindingsJSON string `json:"findingsJson,omitempty"`
	// HasForeignObject mirrors the sanitizer result.
	HasForeignObject bool `json:"hasForeignObject"`
	// Rejected records carry the structural reason.
	RejectReason string `json:"rejectReason,omitempty"`
	// RawPath is the read-only original file on disk.
	RawPath string `json:"rawPath"`
	// CleanPath is the cleaned SVG; empty for rejected uploads.
	CleanPath string    `json:"cleanPath,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Sentinel errors let the API layer distinguish "no record" from a service
// fault without leaking storage internals.
var (
	// ErrNotFound means no record exists for the given identity.
	ErrNotFound = storageError("record not found")
	// ErrFault means the storage backend itself failed.
	ErrFault = storageError("storage service fault")
	// ErrConflict means the requested status transition is not allowed.
	ErrConflict = storageError("illegal status transition")
)

type storageError string

func (e storageError) Error() string { return string(e) }

// Store is the persistence boundary.
type Store interface {
	Create(rec Record) (Record, error)
	Get(id string) (Record, error)
	List() ([]Record, error)
	Update(rec Record) (Record, error)
}
