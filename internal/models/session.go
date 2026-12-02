// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// RadarSession is one Goofish browser profile slot in the session pool.
type RadarSession struct {
	common.BaseModel
	Name          string     `json:"name" gorm:"size:100;not null"`
	ProfileDir    string     `json:"profileDir" gorm:"size:500;not null;uniqueIndex"`
	Enabled       bool       `json:"enabled" gorm:"default:true;not null;index"`
	LoggedIn      bool       `json:"loggedIn" gorm:"default:false;not null"`
	Nick          string     `json:"nick,omitempty" gorm:"size:100"`
	UserID        string     `json:"userId,omitempty" gorm:"size:64"`
	CooldownUntil *time.Time `json:"cooldownUntil,omitempty" gorm:"index"`
	NeedVerify    bool       `json:"needVerify" gorm:"default:false;not null"`
	VerifyURL     string     `json:"verifyUrl,omitempty" gorm:"size:2000"`
	LastError     string     `json:"lastError,omitempty" gorm:"size:1000"`
	LastUsedAt    *time.Time `json:"lastUsedAt,omitempty"`
}

func (RadarSession) TableName() string { return constants.TableSessions }

// InCooldown reports whether cooldown is still active.
func (s *RadarSession) InCooldown(now time.Time) bool {
	return s.CooldownUntil != nil && now.Before(*s.CooldownUntil)
}

// AvailableForScan is true when enabled, logged in, not verifying, not cooling down.
func (s *RadarSession) AvailableForScan(now time.Time) bool {
	return s.Enabled && s.LoggedIn && !s.NeedVerify && !s.InCooldown(now)
}

// List returns paginated sessions.
func (RadarSession) List(db *gorm.DB, page, size int) ([]RadarSession, int64, error) {
	q := db.Model(&RadarSession{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []RadarSession
	err := q.Order("id ASC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// FindByID loads a session.
func (RadarSession) FindByID(db *gorm.DB, id uint) (*RadarSession, error) {
	var row RadarSession
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// EnsureDefaultSession migrates legacy single profileDir into one DB row if empty.
func EnsureDefaultSession(db *gorm.DB, name, profileDir string) (*RadarSession, error) {
	if db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if profileDir == "" {
		profileDir = "data/goofish-profile"
	}
	var count int64
	if err := db.Model(&RadarSession{}).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		var row RadarSession
		if err := db.Order("id ASC").First(&row).Error; err != nil {
			return nil, err
		}
		return &row, nil
	}
	if name == "" {
		name = "默认会话"
	}
	row := &RadarSession{
		Name:       name,
		ProfileDir: filepath.Clean(profileDir),
		Enabled:    true,
	}
	if err := db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}
