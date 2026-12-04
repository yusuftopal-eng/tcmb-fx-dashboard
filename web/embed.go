// Package web embeds the dashboard's static files into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var static embed.FS

// Files is the static site rooted at web/static.
var Files, _ = fs.Sub(static, "static")
