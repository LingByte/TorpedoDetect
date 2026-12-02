// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"time"

	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
)

// Health returns the overall health status.
func (h *Handlers) Health(c *gin.Context) {
	respgin.Success(c, gin.H{
		"status":  "healthy",
		"uptime":  time.Since(h.startTime).String(),
		"env":     h.cfg.App.Environment,
		"version": h.info.Version,
	})
}

// Liveness is the Kubernetes liveness probe endpoint.
func (h *Handlers) Liveness(c *gin.Context) {
	respgin.Success(c, gin.H{"status": "alive"})
}

// Readiness is the Kubernetes readiness probe endpoint.
func (h *Handlers) Readiness(c *gin.Context) {
	respgin.Success(c, gin.H{"status": "ready"})
}

// Version returns build and version metadata.
func (h *Handlers) Version(c *gin.Context) {
	respgin.Success(c, gin.H{
		"name":      h.info.Name,
		"version":   h.info.Version,
		"buildTime": h.info.BuildTime,
		"gitCommit": h.info.GitCommit,
	})
}
