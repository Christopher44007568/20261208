package main

// RenamePair describes one requested key rename.
type RenamePair struct {
	OldKey string `json:"oldKey"`
	NewKey string `json:"newKey"`
}

// RenameRequest is the payload shared by preview and apply.
type RenameRequest struct {
	Object   string       `json:"object"`
	Filter   string       `json:"filter"`
	Pairs    []RenamePair `json:"pairs"`
	Scenario string       `json:"scenario,omitempty"`
}

// Reference is one template usage of a key.
type Reference struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// LocaleHit describes a key occurrence inside one language file.
type LocaleHit struct {
	File  string `json:"file"`
	Value string `json:"value"`
}

// PairReport is the per-pair analysis result.
type PairReport struct {
	OldKey     string      `json:"oldKey"`
	NewKey     string      `json:"newKey"`
	Status     string      `json:"status"` // ok | conflict | duplicate | missing
	Locales    []LocaleHit `json:"locales"`
	References []Reference `json:"references"`
	Detail     string      `json:"detail,omitempty"`
}

// PreviewResponse is returned by /api/rename/preview.
type PreviewResponse struct {
	Object     string       `json:"object"`
	Filter     string       `json:"filter"`
	Pairs      []PairReport `json:"pairs"`
	Conflicts  []string     `json:"conflicts"`
	Duplicates []string     `json:"duplicates"`
	Missing    []string     `json:"missing"`
	CanApply   bool         `json:"canApply"`
}

// ApplyResponse is returned by /api/rename/apply.
type ApplyResponse struct {
	Applied    bool     `json:"applied"`
	RolledBack bool     `json:"rolledBack"`
	Updated    []string `json:"updated"`
	Failed     []string `json:"failed"`
	Message    string   `json:"message"`
	UndoToken  string   `json:"undoToken,omitempty"`
}

// UndoResponse is returned by /api/rename/undo.
type UndoResponse struct {
	Restored bool     `json:"restored"`
	Files    []string `json:"files"`
	Message  string   `json:"message"`
}

// SavedResult is a persisted apply/undo outcome for an object+filter.
type SavedResult struct {
	Object     string   `json:"object"`
	Filter     string   `json:"filter"`
	Action     string   `json:"action"` // apply | undo
	Applied    bool     `json:"applied"`
	RolledBack bool     `json:"rolledBack"`
	Updated    []string `json:"updated"`
	Failed     []string `json:"failed"`
	Message    string   `json:"message"`
	SavedAt    string   `json:"savedAt"`
}
