package web

import "embed"

// Files contains the dependency-free browser console.
//
//go:embed index.html styles.css app.js popover-core.js
var Files embed.FS
