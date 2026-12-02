// Package web embeds the built sales UI so the binary serves it without any
// external assets.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// DistFS is the embedded build output.
func DistFS() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}
