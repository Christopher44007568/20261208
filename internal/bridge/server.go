// Package bridge exposes the Office paste pipeline over a local HTTP API.
// Every response carries the service version in both a header and the JSON
// body, so frontend logs and captured traffic can pinpoint build differences.
package bridge

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/example/office-paste-bridge/internal/officepaste"
)

// Version is the response/API version of the "Office paste content bridge".
// Bump it whenever the sanitization or chunk contract changes.
const Version = "1.0.0"

const versionHeader = "X-Office-Paste-Bridge-Version"

// maxPasteBytes caps a single paste payload at 16 MiB.
const maxPasteBytes = 16 << 20

// PasteRequest is the JSON body accepted by POST /api/paste.
type PasteRequest struct {
	HTML      string `json:"html"`
	ChunkSize int    `json:"chunkSize,omitempty"`
	Source    string `json:"source,omitempty"`
}

// PasteResponse mirrors the processed chunks plus the bridge version.
type PasteResponse struct {
	BridgeVersion string                   `json:"bridgeVersion"`
	Service       string                   `json:"service"`
	Source        string                   `json:"source,omitempty"`
	Chunks        []officepaste.Chunk      `json:"chunks"`
	ChunkCount    int                      `json:"chunkCount"`
	Annotations   []officepaste.Annotation `json:"annotations"`
	Stats         officepasteStats         `json:"stats"`
	Warnings      []string                 `json:"warnings,omitempty"`
}

type officepasteStats = struct {
	ElementsKept      int `json:"elementsKept"`
	ElementsDropped   int `json:"elementsDropped"`
	AttributesRemoved int `json:"attributesRemoved"`
	StyleDeclsKept    int `json:"styleDeclsKept"`
	StyleDeclsRemoved int `json:"styleDeclsRemoved"`
	CommentsRemoved   int `json:"commentsRemoved"`
	Headings          int `json:"headings"`
	Tables            int `json:"tables"`
	Images            int `json:"images"`
	ImagesBlocked     int `json:"imagesBlocked"`
	Annotations       int `json:"annotations"`
}

// NewMux builds the HTTP routes. Static is served at / when staticFS is set.
func NewMux(staticFS http.FileSystem) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", handleHealth)
	mux.HandleFunc("/api/version", handleVersion)
	mux.HandleFunc("/api/paste", handlePaste)
	if staticFS != nil {
		mux.Handle("/", http.FileServer(staticFS))
	}
	return withCommonHeaders(mux)
}

func withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(versionHeader, Version)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service":       "Office paste content bridge",
		"bridgeVersion": Version,
		"status":        "ok",
	})
}

func handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service":       "Office paste content bridge",
		"bridgeVersion": Version,
	})
}

func handlePaste(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}

	limited := io.LimitReader(r.Body, maxPasteBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot read body"})
		return
	}
	if len(body) > maxPasteBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "paste payload too large"})
		return
	}

	var request PasteRequest
	if err := json.Unmarshal(body, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	result := officepaste.Process(request.HTML, request.ChunkSize)
	response := PasteResponse{
		BridgeVersion: Version,
		Service:       "Office paste content bridge",
		Source:        request.Source,
		Chunks:        result.Chunks,
		ChunkCount:    len(result.Chunks),
		Annotations:   result.Annotations,
		Stats:         officepasteStats(result.Stats),
		Warnings:      result.Warnings,
	}
	if response.Annotations == nil {
		response.Annotations = []officepaste.Annotation{}
	}
	writeJSON(w, http.StatusOK, response)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
