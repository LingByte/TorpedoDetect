// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/types"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *Handlers) defaultSession() (*models.RadarSession, *goofish.Session, error) {
	if h.sessions == nil {
		return nil, nil, fmt.Errorf("session pool not initialized")
	}
	rows, err := h.sessions.ListSnapshots()
	if err != nil || len(rows) == 0 {
		return nil, nil, fmt.Errorf("no sessions configured")
	}
	row := rows[0]
	_, sess, err := h.sessions.Get(row.ID)
	if err != nil {
		return nil, nil, err
	}
	return &row, sess, nil
}

func sessionStatusJSON(id uint, row *models.RadarSession, st goofish.Status, poolAvailable bool) gin.H {
	now := time.Now()
	inCooldown := st.InCooldown
	if row != nil && row.InCooldown(now) {
		inCooldown = true
	}
	needVerify := st.NeedVerify
	verifyURL := st.VerifyURL
	loggedIn := st.LoggedIn
	enabled := rowEnabled(row)
	if row != nil {
		if row.NeedVerify {
			needVerify = true
		}
		if row.VerifyURL != "" {
			verifyURL = row.VerifyURL
		}
		if row.LoggedIn {
			loggedIn = true
		}
	}
	available := poolAvailable && enabled && loggedIn && !needVerify && !inCooldown
	return gin.H{
		"id":            fmt.Sprintf("%d", id),
		"name":          rowName(row),
		"available":     available,
		"enabled":       enabled,
		"loggedIn":      loggedIn,
		"userId":        st.Account.UserID,
		"nick":          st.Account.Nick,
		"profileDir":    st.ProfileDir,
		"headless":      st.Headless,
		"inCooldown":    inCooldown,
		"cooldownUntil": st.CooldownUntil,
		"needVerify":    needVerify,
		"verifyUrl":     verifyURL,
		"loginPending":  st.LoginPending,
		"loginError":    st.LoginError,
		"loginUrl":      st.LoginURL,
		"qrImage":       st.QRImage,
	}
}

func rowName(row *models.RadarSession) string {
	if row == nil {
		return ""
	}
	return row.Name
}

func rowEnabled(row *models.RadarSession) bool {
	if row == nil {
		return true
	}
	return row.Enabled
}

// ListSessions returns all pool sessions.
func (h *Handlers) ListSessions(c *gin.Context) {
	if h.sessions == nil {
		respgin.Success(c, response.NewPage([]gin.H{}, 0, 1, 20))
		return
	}
	rows, err := h.sessions.ListSnapshots()
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	out := make([]gin.H, 0, len(rows))
	for i := range rows {
		row := rows[i]
		_, sess, err := h.sessions.Get(row.ID)
		if err != nil {
			continue
		}
		st, _ := sess.Status(c.Request.Context())
		_, _ = h.sessions.RefreshLoginCache(row.ID)
		avail := h.sessions.SlotAvailable(row.ID)
		out = append(out, sessionStatusJSON(row.ID, &row, st, avail))
	}
	respgin.Success(c, response.NewPage(out, int64(len(out)), 1, len(out)+1))
}

// GetSession returns one session.
func (h *Handlers) GetSession(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	row, sess, err := h.sessions.Get(id)
	if err != nil {
		respgin.FailWithCode(c, response.CodeNotFound, "会话不存在", nil)
		return
	}
	st, err := sess.Status(c.Request.Context())
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	_, _ = h.sessions.RefreshLoginCache(id)
	respgin.Success(c, sessionStatusJSON(id, row, st, h.sessions.SlotAvailable(id)))
}

// CreateSession adds a new browser profile slot.
func (h *Handlers) CreateSession(c *gin.Context) {
	var body struct {
		Name string `json:"name"`
	}
	_ = c.ShouldBindJSON(&body)
	if h.sessions == nil {
		respgin.FailWithCode(c, response.CodeInternal, "session pool not initialized", nil)
		return
	}
	row, err := h.sessions.Create(body.Name)
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	if h.scans != nil {
		h.scans.SyncWorkers()
	}
	respgin.Success(c, gin.H{
		"id":         fmt.Sprintf("%d", row.ID),
		"name":       row.Name,
		"profileDir": row.ProfileDir,
		"enabled":    row.Enabled,
		"loggedIn":   false,
		"available":  false,
	})
}

// UpdateSession toggles enabled / renames.
func (h *Handlers) UpdateSession(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	var body struct {
		Name    *string `json:"name"`
		Enabled *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if body.Enabled != nil {
		if err := h.sessions.SetEnabled(id, *body.Enabled); err != nil {
			respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
			return
		}
		if h.scans != nil {
			h.scans.SyncWorkers()
		}
	}
	if body.Name != nil && h.db != nil {
		_ = h.db.Model(&models.RadarSession{}).Where("id = ?", id).Update("name", *body.Name).Error
	}
	row, sess, err := h.sessions.Get(id)
	if err != nil {
		respgin.FailWithCode(c, response.CodeNotFound, "会话不存在", nil)
		return
	}
	st, _ := sess.Status(c.Request.Context())
	respgin.Success(c, sessionStatusJSON(id, row, st, h.sessions.SlotAvailable(id)))
}

// LoginSession starts QR login for a pool session.
func (h *Handlers) LoginSession(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	row, sess, err := h.sessions.Get(id)
	if err != nil {
		respgin.FailWithCode(c, response.CodeNotFound, "会话不存在", nil)
		return
	}
	st, err := sess.StartLoginInteractive(3 * time.Minute)
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	respgin.Success(c, gin.H{
		"id":           fmt.Sprintf("%d", row.ID),
		"started":      true,
		"loginPending": st.LoginPending,
		"loginUrl":     st.LoginURL,
		"qrImage":      st.QRImage,
		"loggedIn":     st.LoggedIn,
		"userId":       st.Account.UserID,
		"nick":         st.Account.Nick,
		"profileDir":   st.ProfileDir,
		"hint":         "请使用闲鱼 App 扫描下方二维码",
	})
}

// ResumeSession clears need_verify after the user finishes captcha.
func (h *Handlers) ResumeSession(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if err := h.sessions.ResumeVerify(id); err != nil {
		if err == gorm.ErrRecordNotFound {
			respgin.FailWithCode(c, response.CodeNotFound, "会话不存在", nil)
			return
		}
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	row, sess, _ := h.sessions.Get(id)
	st, _ := sess.Status(c.Request.Context())
	respgin.Success(c, sessionStatusJSON(id, row, st, h.sessions.SlotAvailable(id)))
}

// DeleteSession removes a pool slot.
func (h *Handlers) DeleteSession(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if err := h.sessions.Delete(id, true); err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	if h.scans != nil {
		h.scans.SyncWorkers()
	}
	respgin.Success(c, gin.H{"deleted": true})
}
