package web

import "embed"

// StaticFS contains the host page, embedded plugin frames, and browser logic.
//
//go:embed static
var StaticFS embed.FS
