// Package webassets embeds the dependency-free bilingual editor frontend.
package webassets

import "embed"

// Assets contains index.html, styles.css and the js/ ESM modules. The frontend
// needs no build step; the Go binary serves the exact files reviewed here.
//
//go:embed index.html styles.css js
var Assets embed.FS
