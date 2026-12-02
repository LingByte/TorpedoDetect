// Copyright (c) 2026 lingbyte. All rights reserved.

package webui

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Mount serves the embedded SPA after API routes are registered.
// Static assets are served from root; unknown non-API GET paths fall back to index.html.
func Mount(r *gin.Engine, dist fs.FS, indexHTML []byte) {
	if dist == nil || len(indexHTML) == 0 {
		return
	}

	fileServer := http.FileServer(http.FS(dist))
	r.GET("/assets/*filepath", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		fileServer.ServeHTTP(c.Writer, c.Request)
	})
	r.GET("/favicon.svg", serveFile(dist, "favicon.svg"))
	r.GET("/icons.svg", serveFile(dist, "icons.svg"))
	r.GET("/vite.svg", serveFile(dist, "vite.svg"))

	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api") ||
			strings.HasPrefix(path, "/docs") ||
			strings.HasPrefix(path, "/openapi") ||
			strings.HasPrefix(path, "/health") ||
			strings.HasPrefix(path, "/live") ||
			strings.HasPrefix(path, "/ready") ||
			strings.HasPrefix(path, "/schemas") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Status(http.StatusMethodNotAllowed)
			return
		}
		if isStaticAssetPath(path) {
			c.Header("Cache-Control", "no-store")
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
	})
}

func serveFile(dist fs.FS, name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, err := fs.ReadFile(dist, name)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		ct := "application/octet-stream"
		switch {
		case strings.HasSuffix(name, ".svg"):
			ct = "image/svg+xml"
		case strings.HasSuffix(name, ".png"):
			ct = "image/png"
		case strings.HasSuffix(name, ".ico"):
			ct = "image/x-icon"
		}
		c.Data(http.StatusOK, ct, data)
	}
}

func isStaticAssetPath(path string) bool {
	path = strings.ToLower(path)
	if strings.HasPrefix(path, "/assets/") {
		return true
	}
	switch {
	case strings.HasSuffix(path, ".js"),
		strings.HasSuffix(path, ".mjs"),
		strings.HasSuffix(path, ".css"),
		strings.HasSuffix(path, ".map"),
		strings.HasSuffix(path, ".wasm"),
		strings.HasSuffix(path, ".woff"),
		strings.HasSuffix(path, ".woff2"):
		return true
	default:
		return false
	}
}
