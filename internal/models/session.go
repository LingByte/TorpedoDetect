// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
)

// SessionStatus 是 Session 在会话池中的可用态（库内字符串）。
type SessionStatus string

const (
	SessionStatusUnknown    SessionStatus = "unknown"     // 新建，尚未探活
	SessionStatusReady      SessionStatus = "ready"       // 已登录，可租借
	SessionStatusBusy       SessionStatus = "busy"        // 已被租借执行中
	SessionStatusNeedLogin  SessionStatus = "need_login"  // 未登录或登录失效
	SessionStatusNeedVerify SessionStatus = "need_verify" // 需人机验证（滑块等）
	SessionStatusCooldown   SessionStatus = "cooldown"    // 风控冷却中
	SessionStatusDisabled   SessionStatus = "disabled"    // 人工禁用
	SessionStatusError      SessionStatus = "error"       // 浏览器等基础设施异常
)

// Leaseable 是否可被会话池租出执行采集。
func (s SessionStatus) Leaseable() bool {
	return s == SessionStatusReady
}

// Session 对应 CONTEXT 中的 Session：本机 Profile 里的闲鱼登录态登记行。
// 认证本体仍在 ProfileDir（Chrome 用户数据 + sidecar），本表只记录池调度所需元数据与探活快照。
type Session struct {
	common.BaseModel

	// Name 控制台展示名；可与平台昵称不同。
	Name string `json:"name" gorm:"size:128;comment:展示名"`

	// ProfileDir 本机 Chrome 用户数据目录（相对仓库或绝对路径）；一会话一目录。
	ProfileDir string `json:"profileDir" gorm:"size:512;uniqueIndex;not null;comment:Chrome Profile 目录"`

	// Enabled 为 false 时永不参与租借（即使 Status=ready）。
	Enabled bool `json:"enabled" gorm:"not null;default:true;index;comment:是否启用"`

	// Status 池内可用态；租借/探活/风控会更新。
	Status SessionStatus `json:"status" gorm:"size:32;not null;default:unknown;index;comment:会话状态"`

	// Priority 越大越优先被租借；同优先按 LastUsedAt 更早优先（最少使用）。
	Priority int `json:"priority" gorm:"not null;default:0;comment:租借优先级"`

	// PlatformUserID / Nick 来自 Cookie（如 unb / tracknick）；未探活可为空。
	PlatformUserID string `json:"platformUserId,omitempty" gorm:"size:64;index;comment:闲鱼用户ID(unb)"`
	Nick           string `json:"nick,omitempty" gorm:"size:128;comment:闲鱼昵称"`

	// 风控快照（与 profile 内 goofish-risk.json 对齐，便于列表展示）
	NeedVerify    bool       `json:"needVerify" gorm:"not null;default:false;comment:是否待人机验证"`
	VerifyURL     string     `json:"verifyUrl,omitempty" gorm:"size:1024;comment:验证页URL"`
	CooldownUntil *time.Time `json:"cooldownUntil,omitempty" gorm:"comment:冷却截止时间"`

	// 最近一次探活
	LoggedIn     bool       `json:"loggedIn" gorm:"not null;default:false;comment:最近探活是否已登录"`
	BrowserOK    bool       `json:"browserOk" gorm:"not null;default:false;comment:最近探活浏览器是否可用"`
	LastHealthAt *time.Time `json:"lastHealthAt,omitempty" gorm:"comment:最近探活时间"`
	LastError    string     `json:"lastError,omitempty" gorm:"size:512;comment:最近错误摘要"`

	// 使用统计
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty" gorm:"index;comment:最近租借时间"`
	UseCount   int64      `json:"useCount" gorm:"not null;default:0;comment:累计租借次数"`

	// HeadlessOverride nil=跟随全局 radar.headless；非 nil 覆盖该会话。
	HeadlessOverride *bool `json:"headlessOverride,omitempty" gorm:"comment:是否覆盖全局无头设置"`
}

func (Session) TableName() string { return constants.TableSession }

// ApplyHealth 用 goofish session.Health 类字段刷新探活快照，并推导 Status（不改 Busy/Disabled）。
func (s *Session) ApplyHealth(loggedIn, browserOK, needVerify, inCooldown bool, verifyURL string, cooldownUntil time.Time, platformUserID, nick, errMsg string) {
	now := time.Now()
	s.LoggedIn = loggedIn
	s.BrowserOK = browserOK
	s.NeedVerify = needVerify
	s.VerifyURL = verifyURL
	s.LastHealthAt = &now
	s.LastError = trimErr(errMsg, 512)
	if platformUserID != "" {
		s.PlatformUserID = platformUserID
	}
	if nick != "" {
		s.Nick = nick
	}
	if !cooldownUntil.IsZero() {
		t := cooldownUntil
		s.CooldownUntil = &t
	} else if !inCooldown {
		s.CooldownUntil = nil
	}

	if s.Status == SessionStatusBusy || s.Status == SessionStatusDisabled {
		return
	}
	switch {
	case !browserOK:
		s.Status = SessionStatusError
	case needVerify:
		s.Status = SessionStatusNeedVerify
	case inCooldown || (s.CooldownUntil != nil && now.Before(*s.CooldownUntil)):
		s.Status = SessionStatusCooldown
	case !loggedIn:
		s.Status = SessionStatusNeedLogin
	default:
		s.Status = SessionStatusReady
	}
}

// MarkBusy 租借成功时调用。
func (s *Session) MarkBusy() {
	now := time.Now()
	s.Status = SessionStatusBusy
	s.LastUsedAt = &now
	s.UseCount++
}

// MarkReady 归还且仍可用时调用。
func (s *Session) MarkReady() {
	if s.Status == SessionStatusDisabled {
		return
	}
	s.Status = SessionStatusReady
}

func trimErr(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max]
}
