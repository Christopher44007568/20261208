package officepaste

import (
	"strings"

	"github.com/example/office-paste-bridge/internal/sanitizer"
	"golang.org/x/net/html"
)

// DefaultChunkSize is the target maximum serialized size of one chunk.
// 64 KiB keeps each import step well under one frame on typical documents.
const DefaultChunkSize = 64 * 1024

// Chunk is one importable fragment of the sanitized document.
type Chunk struct {
	Index int    `json:"index"`
	HTML  string `json:"html"`
	Bytes int    `json:"bytes"`
}

// ChunkResult groups the rendered fragments with overall sanitizer stats.
type ChunkResult struct {
	Chunks      []Chunk         `json:"chunks"`
	Annotations []Annotation    `json:"annotations"`
	Stats       sanitizer.Stats `json:"stats"`
	Warnings    []string        `json:"warnings,omitempty"`
}

// Process parses, transforms, sanitizes and chunks one clipboard payload.
func Process(rawHTML string, chunkSize int) ChunkResult {
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}
	transformed := Parse(rawHTML)

	var topLevel []*html.Node
	for child := transformed.Root.FirstChild; child != nil; child = child.NextSibling {
		topLevel = append(topLevel, child)
	}
	sanitized := sanitizer.SanitizeNodes(topLevel)

	chunks := splitChunks(sanitized.Nodes(), chunkSize)
	stats := sanitized.Stats
	stats.Annotations = len(transformed.Annotations)
	return ChunkResult{
		Chunks:      chunks,
		Annotations: transformed.Annotations,
		Stats:       stats,
		Warnings:    transformed.Warnings,
	}
}

func splitChunks(nodes []*html.Node, chunkSize int) []Chunk {
	var chunks []Chunk
	var current []*html.Node
	currentBytes := 0
	index := 0

	flush := func() {
		if len(current) == 0 {
			return
		}
		var builder strings.Builder
		for _, node := range current {
			html.Render(&builder, node)
		}
		chunks = append(chunks, Chunk{
			Index: index,
			HTML:  builder.String(),
			Bytes: builder.Len(),
		})
		index++
		current = nil
		currentBytes = 0
	}

	for _, node := range nodes {
		var builder strings.Builder
		html.Render(&builder, node)
		size := builder.Len()

		// A single oversized node still forms its own chunk instead of being
		// split mid-element; the frontend yields again while rendering it.
		if currentBytes > 0 && currentBytes+size > chunkSize {
			flush()
		}
		current = append(current, node)
		currentBytes += size
		if currentBytes >= chunkSize {
			flush()
		}
	}
	flush()

	if chunks == nil {
		chunks = []Chunk{}
	}
	return chunks
}
