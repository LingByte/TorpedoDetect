// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	ginresp "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	gfsession "github.com/LingByte/TorpedoDetect/pkg/goofish/session"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ── request / response DTOs ──────────────────────────────────────────

type createSessionReq struct {
	// Name 可选别名；留空则扫码成功后用闲鱼昵称回填。
	Name   string `json:"name"`
	Remark string `json:"remark"`
}

const sessionPendingName = "待登录"

type updateSessionReq struct {
	Name             *string               `json:"name"`
	ProfileDir       *string               `json:"profileDir"`
	Enabled          *bool                 `json:"enabled"`
	Priority         *int                  `json:"priority"`
	Status           *models.SessionStatus `json:"status"`
	HeadlessOverride *bool                 `json:"headlessOverride"`
	Remark           *string               `json:"remark"`
}

type loginQRReq struct {
	TimeoutSec int `json:"timeoutSec"`
}

type loginQRResp struct {
	SessionID   string `json:"sessionId"`
	Status      string `json:"status"` // waiting_scan|scanned|confirming|confirmed|expired|failed|cancelled|idle
	Phase       string `json:"phase,omitempty"`
	QRPngBase64 string `json:"qrPngBase64,omitempty"`
	QRPath      string `json:"qrPath,omitempty"`
	TimeoutSec  int    `json:"timeoutSec"`
	ElapsedSec  int    `json:"elapsedSec,omitempty"`
	RemainSec   int    `json:"remainSec,omitempty"`
	Message     string `json:"message,omitempty"`
}

type sessionLoginJob struct {
	cancel       context.CancelFunc
	status       string // waiting_scan|scanned|confirming|confirmed|expired|failed|cancelled
	phase        string // passport raw: NEW|SCANNED|CONFIRMED|APPLYING|…
	errMsg       string
	qrPath       string
	qrPngBase64  string
	startedAt    time.Time
	timeoutSec   int
	prevStatus   models.SessionStatus
	prevLoggedIn bool
}

func qrPhaseToJob(phase string) (status, message string) {
	switch strings.ToUpper(strings.TrimSpace(phase)) {
	case "NEW", "":
		return "waiting_scan", "请用闲鱼 App 扫码"
	case "SCANED", "SCANNED":
		return "scanned", "已扫码，请在手机上确认登录"
	case "CONFIRMED":
		return "confirming", "手机已确认，正在完成登录…"
	case "APPLYING":
		return "confirming", "正在写入登录态…"
	case "EXPIRED":
		return "expired", "二维码已过期，请重新生成"
	default:
		return "waiting_scan", "扫码状态：" + phase
	}
}

func (h *Handlers) setLoginPhase(sessionID uint, phase string) {
	status, msg := qrPhaseToJob(phase)
	h.loginMu.Lock()
	defer h.loginMu.Unlock()
	job := h.logins[sessionID]
	if job == nil {
		return
	}
	// 终态不被中间态覆盖
	switch job.status {
	case "confirmed", "cancelled", "failed", "expired":
		return
	}
	job.phase = phase
	job.status = status
	job.errMsg = msg
}

func (job *sessionLoginJob) toResp(sessionID uint) loginQRResp {
	if job == nil {
		return loginQRResp{
			SessionID: strconv.FormatUint(uint64(sessionID), 10),
			Status:    "idle",
			Message:   "当前无进行中的扫码登录",
		}
	}
	elapsed := int(time.Since(job.startedAt).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}
	remain := job.timeoutSec - elapsed
	if remain < 0 {
		remain = 0
	}
	resp := loginQRResp{
		SessionID:  strconv.FormatUint(uint64(sessionID), 10),
		Status:     job.status,
		Phase:      job.phase,
		QRPath:     job.qrPath,
		TimeoutSec: job.timeoutSec,
		ElapsedSec: elapsed,
		RemainSec:  remain,
		Message:    job.errMsg,
	}
	if job.status == "waiting_scan" || job.status == "scanned" || job.status == "confirming" {
		resp.QRPngBase64 = job.qrPngBase64
		if resp.Message == "" {
			resp.Message = "请用闲鱼 App 扫码确认登录"
		}
	}
	return resp
}

// ── CRUD ─────────────────────────────────────────────────────────────

// ListSessions GET /api/v1/sessions
func (h *Handlers) ListSessions(c *gin.Context) {
	if h.db == nil {
		ginresp.WriteError(c, response.New(response.CodeServiceUnavail, "database not configured"))
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	q := h.db.Model(&models.Session{})
	if v := c.Query("status"); v != "" {
		q = q.Where("status = ?", v)
	}
	if v := c.Query("enabled"); v != "" {
		q = q.Where("enabled = ?", v == "1" || strings.EqualFold(v, "true"))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	var rows []models.Session
	if err := q.Order("updated_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total, "page": page, "size": size})
}

// CreateSession POST /api/v1/sessions
// Body 可为空：自动分配 Profile 目录；展示名可在扫码成功后用闲鱼昵称回填。
func (h *Handlers) CreateSession(c *gin.Context) {
	if h.db == nil {
		ginresp.WriteError(c, response.New(response.CodeServiceUnavail, "database not configured"))
		return
	}
	var req createSessionReq
	_ = c.ShouldBindJSON(&req)

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = sessionPendingName
	}
	profileDir := h.nextProfileDir()

	row := models.Session{
		Name:       name,
		ProfileDir: profileDir,
		Enabled:    true,
		Status:     models.SessionStatusNeedLogin,
	}
	row.Remark = strings.TrimSpace(req.Remark)

	if err := h.db.Create(&row).Error; err != nil {
		if isUniqueViolation(err) {
			// 极低概率路径冲突：再试一次
			row.ProfileDir = h.nextProfileDir()
			if err2 := h.db.Create(&row).Error; err2 != nil {
				ginresp.WriteError(c, err2)
				return
			}
		} else {
			ginresp.WriteError(c, err)
			return
		}
	}
	ginresp.Created(c, row)
}

// GetSession GET /api/v1/sessions/:id
func (h *Handlers) GetSession(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

// UpdateSession PATCH /api/v1/sessions/:id
func (h *Handlers) UpdateSession(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	var req updateSessionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid JSON body"))
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" {
			ginresp.WriteError(c, response.New(response.CodeValidation, "name cannot be empty"))
			return
		}
		updates["name"] = n
	}
	if req.ProfileDir != nil {
		p := strings.TrimSpace(*req.ProfileDir)
		if p == "" {
			ginresp.WriteError(c, response.New(response.CodeValidation, "profileDir cannot be empty"))
			return
		}
		updates["profile_dir"] = p
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.Remark != nil {
		updates["remark"] = strings.TrimSpace(*req.Remark)
	}
	if req.HeadlessOverride != nil {
		updates["headless_override"] = *req.HeadlessOverride
	}
	if len(updates) == 0 {
		ginresp.Success(c, row)
		return
	}
	if err := h.db.Model(row).Updates(updates).Error; err != nil {
		if isUniqueViolation(err) {
			ginresp.WriteError(c, response.New(response.CodeDuplicate, "profileDir already exists"))
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	if err := h.db.First(row, row.ID).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

// DeleteSession DELETE /api/v1/sessions/:id
func (h *Handlers) DeleteSession(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	h.cancelLogin(row.ID)
	if err := h.db.Delete(row).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.NoContent(c)
}

// ── QR login ─────────────────────────────────────────────────────────

// StartSessionQRLogin POST /api/v1/sessions/:id/login/qr
// Returns QR PNG immediately; waits for App confirm in background and updates the Session row.
func (h *Handlers) StartSessionQRLogin(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	var req loginQRReq
	_ = c.ShouldBindJSON(&req)
	timeoutSec := req.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 180
	}
	if timeoutSec > 600 {
		timeoutSec = 600
	}

	h.loginMu.Lock()
	if h.logins == nil {
		h.logins = map[uint]*sessionLoginJob{}
	}
	if job, ok := h.logins[row.ID]; ok && job.status == "waiting_scan" {
		h.loginMu.Unlock()
		ginresp.WriteError(c, response.New(response.CodeConflict, "扫码登录进行中，请先等待或取消"))
		return
	}
	h.loginMu.Unlock()

	headless := true
	if h.cfg != nil {
		headless = h.cfg.Radar.Headless
	}
	if row.HeadlessOverride != nil {
		headless = *row.HeadlessOverride
	}

	gs, err := gfsession.New(gfsession.Config{
		ProfileDir: row.ProfileDir,
		Headless:   headless,
	})
	if err != nil {
		ginresp.WriteError(c, response.Wrap(response.CodeInternal, "打开浏览器 Profile 失败", err))
		return
	}

	qr, err := gs.StartQRLogin(c.Request.Context(), "")
	if err != nil {
		_ = gs.Close()
		ginresp.WriteError(c, response.Wrap(response.CodeProviderError, err.Error(), err))
		return
	}

	qrB64 := base64.StdEncoding.EncodeToString(qr.PNG)
	ctx, cancel := context.WithCancel(context.Background())
	job := &sessionLoginJob{
		cancel:       cancel,
		status:       "waiting_scan",
		phase:        "NEW",
		errMsg:       "请用闲鱼 App 扫码",
		qrPath:       qr.Path,
		qrPngBase64:  qrB64,
		startedAt:    time.Now(),
		timeoutSec:   timeoutSec,
		prevStatus:   row.Status,
		prevLoggedIn: row.LoggedIn,
	}
	h.loginMu.Lock()
	h.logins[row.ID] = job
	h.loginMu.Unlock()

	// 等待扫码期间不改登录态；仅清掉上次错误提示
	_ = h.db.Model(row).Update("last_error", "").Error

	sessionID := row.ID
	go h.runQRWait(ctx, sessionID, gs, qr, time.Duration(timeoutSec)*time.Second)

	ginresp.Success(c, job.toResp(sessionID))
}

// GetSessionQRLogin GET /api/v1/sessions/:id/login/qr
func (h *Handlers) GetSessionQRLogin(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	h.loginMu.Lock()
	job := h.logins[row.ID]
	resp := job.toResp(row.ID)
	h.loginMu.Unlock()
	ginresp.Success(c, resp)
}

// CancelSessionQRLogin POST /api/v1/sessions/:id/login/qr/cancel
func (h *Handlers) CancelSessionQRLogin(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	h.cancelLogin(row.ID)
	ginresp.Success(c, loginQRResp{
		SessionID: strconv.FormatUint(uint64(row.ID), 10),
		Status:    "cancelled",
		Message:   "已取消扫码登录",
	})
}

type healthCheckResp struct {
	SessionID string `json:"sessionId"`
	Status    string `json:"status"` // checking | done | failed | idle
	Message   string `json:"message,omitempty"`
}

type sessionHealthJob struct {
	status    string
	errMsg    string
	startedAt time.Time
}

// StartSessionHealth POST /api/v1/sessions/:id/health
// 异步探活：立即返回 checking，后台更新 Session 行。
func (h *Handlers) StartSessionHealth(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}

	h.healthMu.Lock()
	if h.healths == nil {
		h.healths = map[uint]*sessionHealthJob{}
	}
	if job, ok := h.healths[row.ID]; ok && job.status == "checking" {
		h.healthMu.Unlock()
		ginresp.Success(c, healthCheckResp{
			SessionID: strconv.FormatUint(uint64(row.ID), 10),
			Status:    "checking",
			Message:   "探活进行中",
		})
		return
	}
	h.healths[row.ID] = &sessionHealthJob{status: "checking", startedAt: time.Now()}
	h.healthMu.Unlock()

	sessionID := row.ID
	profileDir := row.ProfileDir
	headless := true
	if h.cfg != nil {
		headless = h.cfg.Radar.Headless
	}
	if row.HeadlessOverride != nil {
		headless = *row.HeadlessOverride
	}

	go h.runHealthCheck(sessionID, profileDir, headless)

	ginresp.Success(c, healthCheckResp{
		SessionID: strconv.FormatUint(uint64(sessionID), 10),
		Status:    "checking",
		Message:   "探活已开始",
	})
}

// GetSessionHealth GET /api/v1/sessions/:id/health
func (h *Handlers) GetSessionHealth(c *gin.Context) {
	row, err := h.loadSession(c)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	h.healthMu.Lock()
	job := h.healths[row.ID]
	h.healthMu.Unlock()
	if job == nil {
		ginresp.Success(c, healthCheckResp{
			SessionID: strconv.FormatUint(uint64(row.ID), 10),
			Status:    "idle",
			Message:   "当前无进行中的探活",
		})
		return
	}
	ginresp.Success(c, healthCheckResp{
		SessionID: strconv.FormatUint(uint64(row.ID), 10),
		Status:    job.status,
		Message:   job.errMsg,
	})
}

func (h *Handlers) runHealthCheck(sessionID uint, profileDir string, headless bool) {
	set := func(status, msg string) {
		h.healthMu.Lock()
		if h.healths == nil {
			h.healths = map[uint]*sessionHealthJob{}
		}
		h.healths[sessionID] = &sessionHealthJob{
			status:    status,
			errMsg:    msg,
			startedAt: time.Now(),
		}
		h.healthMu.Unlock()
	}

	gs, err := gfsession.New(gfsession.Config{
		ProfileDir: profileDir,
		Headless:   headless,
	})
	if err != nil {
		set("failed", "打开浏览器 Profile 失败: "+err.Error())
		return
	}
	defer gs.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	health, herr := gs.CheckHealth(ctx)
	var row models.Session
	if dbErr := h.db.First(&row, sessionID).Error; dbErr != nil {
		set("failed", dbErr.Error())
		return
	}
	row.ApplyHealth(
		health.LoggedIn,
		health.BrowserOK,
		health.NeedVerify,
		health.InCooldown,
		health.VerifyURL,
		health.CooldownUntil,
		health.Account.UserID,
		health.Account.Nick,
		firstNonEmpty(health.Error, errString(herr)),
	)
	if err := h.db.Save(&row).Error; err != nil {
		set("failed", err.Error())
		return
	}
	if herr != nil && !health.BrowserOK {
		set("failed", firstNonEmpty(health.Error, herr.Error()))
		return
	}
	set("done", "")
}

// ── helpers ──────────────────────────────────────────────────────────

func (h *Handlers) loadSession(c *gin.Context) (*models.Session, error) {
	if h.db == nil {
		return nil, response.New(response.CodeServiceUnavail, "database not configured")
	}
	id, err := parseSessionID(c.Param("id"))
	if err != nil {
		return nil, err
	}
	var row models.Session
	if err := h.db.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.New(response.CodeNotFound, "session not found")
		}
		return nil, err
	}
	return &row, nil
}

func (h *Handlers) runQRWait(ctx context.Context, sessionID uint, gs *gfsession.Session, qr *gfsession.QRLogin, timeout time.Duration) {
	defer gs.Close()
	defer qr.CleanupPNG()

	acc, err := qr.WaitNotify(ctx, timeout, func(phase string) {
		h.setLoginPhase(sessionID, phase)
	})

	h.loginMu.Lock()
	job := h.logins[sessionID]
	prevStatus := models.SessionStatusNeedLogin
	prevLoggedIn := false
	if job != nil {
		prevStatus = job.prevStatus
		prevLoggedIn = job.prevLoggedIn
		job.qrPngBase64 = ""
		switch {
		case err == nil:
			job.status = "confirmed"
			job.phase = "CONFIRMED"
			job.errMsg = "登录成功"
		case errors.Is(err, context.Canceled):
			job.status = "cancelled"
			job.errMsg = "已取消"
		case strings.Contains(err.Error(), "过期"):
			job.status = "expired"
			job.phase = "EXPIRED"
			job.errMsg = err.Error()
		case strings.Contains(err.Error(), "超时"):
			job.status = "expired"
			job.errMsg = err.Error()
		default:
			job.status = "failed"
			job.errMsg = err.Error()
		}
	}
	h.loginMu.Unlock()

	var row models.Session
	if dbErr := h.db.First(&row, sessionID).Error; dbErr != nil {
		return
	}
	if err != nil {
		h.restoreSessionAfterQRAbort(&row, prevStatus, prevLoggedIn, err)
		return
	}

	now := time.Now()
	row.LoggedIn = true
	row.BrowserOK = true
	row.PlatformUserID = acc.UserID
	row.Nick = acc.Nick
	row.Status = models.SessionStatusReady
	row.LastHealthAt = &now
	row.LastError = ""
	row.NeedVerify = false
	row.VerifyURL = ""
	// 未设别名时，用闲鱼昵称（或用户 ID）作为展示名
	if row.Name == "" || row.Name == sessionPendingName {
		switch {
		case strings.TrimSpace(acc.Nick) != "":
			row.Name = acc.Nick
		case strings.TrimSpace(acc.UserID) != "":
			row.Name = acc.UserID
		}
	}
	_ = h.db.Save(&row).Error
}

// restoreSessionAfterQRAbort 取消/超时/失败时：若原本已登录则保持登录态，不把 context canceled 写成 last_error。
func (h *Handlers) restoreSessionAfterQRAbort(row *models.Session, prevStatus models.SessionStatus, prevLoggedIn bool, err error) {
	canceled := errors.Is(err, context.Canceled)
	if prevLoggedIn || prevStatus == models.SessionStatusReady {
		status := prevStatus
		if status == "" || status == models.SessionStatusUnknown {
			status = models.SessionStatusReady
		}
		updates := map[string]any{
			"status":    status,
			"logged_in": true,
		}
		if canceled {
			updates["last_error"] = ""
		} else {
			updates["last_error"] = "扫码未完成（仍保持原登录态）"
		}
		_ = h.db.Model(row).Updates(updates).Error
		return
	}

	if canceled {
		_ = h.db.Model(row).Updates(map[string]any{
			"status":     models.SessionStatusNeedLogin,
			"logged_in":  false,
			"last_error": "",
		}).Error
		return
	}

	msg := err.Error()
	if len(msg) > 512 {
		msg = msg[:512]
	}
	_ = h.db.Model(row).Updates(map[string]any{
		"status":     models.SessionStatusNeedLogin,
		"logged_in":  false,
		"last_error": msg,
	}).Error
}

func (h *Handlers) cancelLogin(id uint) {
	h.loginMu.Lock()
	defer h.loginMu.Unlock()
	if h.logins == nil {
		return
	}
	if job, ok := h.logins[id]; ok && job != nil {
		if job.cancel != nil {
			job.cancel()
		}
		job.status = "cancelled"
		job.qrPngBase64 = ""
		if job.qrPath != "" {
			_ = os.Remove(job.qrPath)
		}
	}
}

func parseSessionID(raw string) (uint, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, response.New(response.CodeValidation, "invalid session id")
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n == 0 {
		return 0, response.New(response.CodeValidation, "invalid session id")
	}
	return uint(n), nil
}

func (h *Handlers) nextProfileDir() string {
	base := "data/goofish-profiles"
	if h.cfg != nil && strings.TrimSpace(h.cfg.Radar.ProfileDir) != "" {
		parent := filepath.Dir(h.cfg.Radar.ProfileDir)
		if parent != "." && parent != "" {
			base = parent
		}
	}
	return filepath.Join(base, "session-"+strconv.FormatInt(time.Now().UnixNano(), 10))
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
