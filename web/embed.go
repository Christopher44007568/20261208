package web

import "embed"

//go:embed index.html app.js diff-index.js styles.css
var Files embed.FS
