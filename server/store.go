package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Store reads and writes locale files and templates under a data root.
type Store struct {
	Root         string
	LocalesDir   string
	TemplatesDir string
}

func NewStore(root string) *Store {
	return &Store{
		Root:         root,
		LocalesDir:   filepath.Join(root, "locales"),
		TemplatesDir: filepath.Join(root, "templates"),
	}
}

// LocaleFile is one language file with its flat key/value entries.
type LocaleFile struct {
	Name    string
	Path    string
	Entries map[string]string
	Order   []string
}

func (s *Store) ListLocaleFiles() ([]*LocaleFile, error) {
	matches, err := filepath.Glob(filepath.Join(s.LocalesDir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	var files []*LocaleFile
	for _, path := range matches {
		lf, err := s.LoadLocale(path)
		if err != nil {
			return nil, err
		}
		files = append(files, lf)
	}
	return files, nil
}

func (s *Store) LoadLocale(path string) (*LocaleFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lf := &LocaleFile{
		Name:    filepath.Base(path),
		Path:    path,
		Entries: map[string]string{},
	}
	if err := json.Unmarshal(raw, &lf.Entries); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, m := range regexp.MustCompile(`"([^"]+)"\s*:`).FindAllStringSubmatch(string(raw), -1) {
		lf.Order = append(lf.Order, m[1])
	}
	return lf, nil
}

func (s *Store) WriteLocale(lf *LocaleFile) error {
	var b strings.Builder
	b.WriteString("{\n")
	seen := map[string]bool{}
	keys := append([]string{}, lf.Order...)
	for k := range lf.Entries {
		if !contains(keys, k) {
			keys = append(keys, k)
		}
	}
	written := 0
	for _, k := range keys {
		v, ok := lf.Entries[k]
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(v)
		comma := ","
		written++
		if written == len(lf.Entries) {
			comma = ""
		}
		fmt.Fprintf(&b, "  %s: %s%s\n", kb, vb, comma)
	}
	b.WriteString("}\n")
	return os.WriteFile(lf.Path, []byte(b.String()), 0o644)
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

var templateCallRe = regexp.MustCompile(`\bt\(\s*['"]([A-Za-z0-9_.\-]+)['"]`)

// TemplateFile is one template with its raw content.
type TemplateFile struct {
	Name    string
	Path    string
	Content string
}

func (s *Store) ListTemplates() ([]*TemplateFile, error) {
	var out []*TemplateFile
	err := filepath.WalkDir(s.TemplatesDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(s.Root, path)
		out = append(out, &TemplateFile{Name: rel, Path: path, Content: string(raw)})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

// FindReferences locates every t('key') usage of key across templates.
func (s *Store) FindReferences(templates []*TemplateFile, key string) []Reference {
	var refs []Reference
	for _, tf := range templates {
		lines := strings.Split(tf.Content, "\n")
		for i, line := range lines {
			for _, m := range templateCallRe.FindAllStringSubmatch(line, -1) {
				if m[1] == key {
					refs = append(refs, Reference{
						File:    tf.Name,
						Line:    i + 1,
						Snippet: strings.TrimSpace(line),
					})
				}
			}
		}
	}
	return refs
}
