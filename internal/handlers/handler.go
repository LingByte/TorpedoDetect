// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"net/http"
	"time"

	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
)

// Health returns the overall health status.
func (h *Handlers) Health(c *gin.Context) {
	out := gin.H{
		"status":  "healthy",
		"uptime":  time.Since(h.startTime).String(),
		"env":     h.cfg.App.Environment,
		"version": h.info.Version,
	}
	if h.scans != nil {
		out["radar"] = h.scans.HealthSnapshot()
	}
	respgin.Success(c, out)
}

// Liveness is the Kubernetes liveness probe endpoint.
func (h *Handlers) Liveness(c *gin.Context) {
	respgin.Success(c, gin.H{"status": "alive"})
}

// Readiness is the Kubernetes readiness probe endpoint.
func (h *Handlers) Readiness(c *gin.Context) {
	ready := true
	detail := gin.H{"status": "ready"}
	if h.db != nil {
		sqlDB, err := h.db.DB()
		if err != nil || sqlDB.Ping() != nil {
			ready = false
			detail["database"] = "down"
		} else {
			detail["database"] = "up"
		}
	}
	if h.scans != nil {
		snap := h.scans.HealthSnapshot()
		detail["radar"] = snap
		if avail, ok := snap["hasAvailable"].(bool); ok && !avail {
			// Still ready to serve API; scanners may be cooling down.
			detail["scanCapacity"] = "degraded"
		}
	}
	if !ready {
		detail["status"] = "not_ready"
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": 503, "msg": "not ready", "data": detail})
		return
	}
	respgin.Success(c, detail)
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
