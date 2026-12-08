package api

import (
	"path/filepath"
	"testing"
)

func filepathTemp(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "staging.json")
}
