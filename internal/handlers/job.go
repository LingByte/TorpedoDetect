// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/idgen"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	ginresp "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/gin-gonic/gin"
)

type createJobReq struct {
	ID          string            `json:"id"`
	Pool        string            `json:"pool"`
	Kind        string            `json:"kind"`
	Payload     json.RawMessage   `json:"payload"`
	Status      workpool.Status   `json:"status"`
	Priority    int               `json:"priority"`
	MaxAttempts int               `json:"maxAttempts"`
	Meta        map[string]string `json:"meta"`
	RunAt       *time.Time        `json:"runAt"`
}

type updateJobReq struct {
	Kind        *string            `json:"kind"`
	Payload     *json.RawMessage   `json:"payload"`
	Status      *workpool.Status   `json:"status"`
	Priority    *int               `json:"priority"`
	MaxAttempts *int               `json:"maxAttempts"`
	LastError   *string            `json:"lastError"`
	Result      *json.RawMessage   `json:"result"`
	Meta        *map[string]string `json:"meta"`
	ScheduledAt *time.Time         `json:"scheduledAt"`
}

type jobListResp struct {
	List  []*workpool.Job `json:"list"`
	Total int64           `json:"total"`
}

func (h *Handlers) requireJobs() error {
	if h.jobs == nil {
		return response.New(response.CodeServiceUnavail, "job store not configured")
	}
	return nil
}

// ListJobs GET /api/v1/jobs
func (h *Handlers) ListJobs(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	page := queryInt(c, "page", 0)
	size := queryInt(c, "size", 0)
	limit := queryInt(c, "limit", 0)
	offset := queryInt(c, "offset", 0)
	if page > 0 {
		if size <= 0 {
			size = 20
		}
		if size > 200 {
			size = 200
		}
		limit = size
		offset = (page - 1) * size
	} else {
		if limit <= 0 {
			limit = 20
		}
		if limit > 200 {
			limit = 200
		}
	}
	q := workpool.ListQuery{
		Pool:   strings.TrimSpace(c.Query("pool")),
		Kind:   strings.TrimSpace(c.Query("kind")),
		Limit:  limit,
		Offset: offset,
	}
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				q.Statuses = append(q.Statuses, workpool.Status(p))
			}
		}
	}
	total, err := h.jobs.Count(c.Request.Context(), q)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	list, err := h.jobs.List(c.Request.Context(), q)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, jobListResp{List: list, Total: total})
}

// CreateJob POST /api/v1/jobs
func (h *Handlers) CreateJob(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	var req createJobReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid JSON body"))
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "kind is required"))
		return
	}
	pool := strings.TrimSpace(req.Pool)
	if pool == "" {
		pool = "default"
	}
	now := time.Now()
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = idgen.UUIDv4()
	}
	maxAttempts := req.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	status := req.Status
	if status == "" {
		status = workpool.StatusPending
	}
	scheduled := now
	if req.RunAt != nil && !req.RunAt.IsZero() {
		scheduled = *req.RunAt
	}
	job := &workpool.Job{
		ID:          id,
		Pool:        pool,
		Kind:        kind,
		Payload:     req.Payload,
		Status:      status,
		Attempts:    0,
		MaxAttempts: maxAttempts,
		Priority:    req.Priority,
		ScheduledAt: scheduled,
		CreatedAt:   now,
		UpdatedAt:   now,
		Meta:        req.Meta,
	}
	if err := h.jobs.Save(c.Request.Context(), job); err != nil {
		if errors.Is(err, workpool.ErrDuplicate) {
			ginresp.WriteError(c, response.New(response.CodeDuplicate, "job id already exists"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Created(c, job)
}

// GetJob GET /api/v1/jobs/:id
func (h *Handlers) GetJob(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	job, err := h.jobs.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, workpool.ErrNotFound) {
			ginresp.WriteError(c, response.New(response.CodeNotFound, "job not found"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, job)
}

// UpdateJob PATCH /api/v1/jobs/:id
func (h *Handlers) UpdateJob(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	job, err := h.jobs.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, workpool.ErrNotFound) {
			ginresp.WriteError(c, response.New(response.CodeNotFound, "job not found"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	var req updateJobReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid JSON body"))
		return
	}
	if req.Kind != nil {
		k := strings.TrimSpace(*req.Kind)
		if k == "" {
			ginresp.WriteError(c, response.New(response.CodeValidation, "kind cannot be empty"))
			return
		}
		job.Kind = k
	}
	if req.Payload != nil {
		job.Payload = *req.Payload
	}
	if req.Status != nil {
		job.Status = *req.Status
	}
	if req.Priority != nil {
		job.Priority = *req.Priority
	}
	if req.MaxAttempts != nil {
		job.MaxAttempts = *req.MaxAttempts
	}
	if req.LastError != nil {
		job.LastError = *req.LastError
	}
	if req.Result != nil {
		job.Result = *req.Result
	}
	if req.Meta != nil {
		job.Meta = *req.Meta
	}
	if req.ScheduledAt != nil {
		job.ScheduledAt = *req.ScheduledAt
	}
	job.UpdatedAt = time.Now()
	if err := h.jobs.Update(c.Request.Context(), job); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, job)
}

// DeleteJob DELETE /api/v1/jobs/:id
func (h *Handlers) DeleteJob(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	if err := h.jobs.Delete(c.Request.Context(), c.Param("id")); err != nil {
		if errors.Is(err, workpool.ErrNotFound) {
			ginresp.WriteError(c, response.New(response.CodeNotFound, "job not found"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	ginresp.NoContent(c)
}

// DeleteJobsByStatus DELETE /api/v1/jobs/by-status?pool=&status=succeeded,dead
func (h *Handlers) DeleteJobsByStatus(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	raw := strings.TrimSpace(c.Query("status"))
	if raw == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "status is required"))
		return
	}
	var statuses []workpool.Status
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			statuses = append(statuses, workpool.Status(p))
		}
	}
	n, err := h.jobs.DeleteByStatus(c.Request.Context(), strings.TrimSpace(c.Query("pool")), statuses...)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"deleted": n})
}

// ListJobLogs GET /api/v1/jobs/:id/logs
func (h *Handlers) ListJobLogs(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	id := c.Param("id")
	if _, err := h.jobs.Get(c.Request.Context(), id); err != nil {
		if errors.Is(err, workpool.ErrNotFound) {
			ginresp.WriteError(c, response.New(response.CodeNotFound, "job not found"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	logs, err := h.jobs.ListLogs(c.Request.Context(), id, queryInt(c, "limit", 0))
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, logs)
}

// DeleteJobLogs DELETE /api/v1/jobs/:id/logs
func (h *Handlers) DeleteJobLogs(c *gin.Context) {
	if err := h.requireJobs(); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	id := c.Param("id")
	if _, err := h.jobs.Get(c.Request.Context(), id); err != nil {
		if errors.Is(err, workpool.ErrNotFound) {
			ginresp.WriteError(c, response.New(response.CodeNotFound, "job not found"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	if err := h.jobs.DeleteLogs(c.Request.Context(), id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.NoContent(c)
}

func queryInt(c *gin.Context, key string, def int) int {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}
