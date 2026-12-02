// Copyright (c) 2026 lingbyte. All rights reserved.

// Package web embeds the Vite production build (web/dist) for single-binary serving.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// DistFS returns the embedded web/dist filesystem rooted at ".".
func DistFS() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}

// IndexHTML reads the embedded SPA shell.
func IndexHTML() ([]byte, error) {
	return distFS.ReadFile("dist/index.html")
}
