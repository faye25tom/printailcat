package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawAssets embed.FS

// Assets returns the built frontend dist filesystem for Wails and the Win7/headless web server.
var Assets fs.FS

func init() {
	sub, err := fs.Sub(rawAssets, "dist")
	if err == nil {
		Assets = sub
	} else {
		Assets = rawAssets
	}
}
