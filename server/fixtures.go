package main

import (
	"io/fs"
	"os"
	"path/filepath"
)

// resetFixtures restores locales/templates from the pristine copies so the
// mock scenarios stay deterministic across repeated apply/undo cycles.
func resetFixtures() error {
	pristine := filepath.Join("data", ".pristine")
	for _, sub := range []string{"locales", "templates"} {
		dst := filepath.Join("data", sub)
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		if err := copyDir(filepath.Join(pristine, sub), dst); err != nil {
			return err
		}
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
}
