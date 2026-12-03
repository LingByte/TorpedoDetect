// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// PoolConfig configures browser sessions in the pool.
type PoolConfig struct {
	Headless           bool
	CallInterval       time.Duration
	DetailInterval     time.Duration
	ProfilesRoot       string // parent dir for new profiles
	ChromePath         string // optional; empty → detect / auto-download
	AutoDownloadChrome bool   // download Chrome for Testing when missing (default true in NewPool)
	ChromeCacheDir     string
}

// Lease is an acquired session for one scan job.
type Lease struct {
	ID      uint
	Session *Session
	release func()
}

// Release returns the session to the pool.
func (l *Lease) Release() {
	if l != nil && l.release != nil {
		l.release()
		l.release = nil
	}
}

type poolSlot struct {
	row     models.RadarSession
	session *Session
	busy    bool
}

// Pool manages multiple Goofish browser profiles with acquire/release.
type Pool struct {
	db  *gorm.DB
	cfg PoolConfig

	mu    sync.Mutex
	slots map[uint]*poolSlot
}

// NewPool loads (or migrates) sessions from DB and opens runtime slots.
// Headless Chrome is mandatory: resolves a binary via EnsureChrome (auto-download
// when ChromePath is empty). Failure returns ErrChromeRequired — do not start the service.
func NewPool(db *gorm.DB, cfg PoolConfig) (*Pool, error) {
	if db == nil {
		return nil, fmt.Errorf("%w: database required for session pool", ErrBrowser)
	}
	if cfg.ProfilesRoot == "" {
		cfg.ProfilesRoot = "data/goofish-profiles"
	}
	if cfg.CallInterval <= 0 {
		cfg.CallInterval = 800 * time.Millisecond
	}
	if cfg.DetailInterval <= 0 {
		cfg.DetailInterval = 8 * time.Second
	}
	// Product rule: never run without a usable headless Chrome.
	auto := cfg.AutoDownloadChrome
	if cfg.ChromePath == "" {
		auto = true
	}
	chromePath, err := EnsureChrome(context.Background(), ChromeEnsureOptions{
		Path:         cfg.ChromePath,
		CacheDir:     cfg.ChromeCacheDir,
		AutoDownload: auto,
	})
	if err != nil {
		return nil, err
	}
	cfg.ChromePath = chromePath
	cfg.AutoDownloadChrome = auto

	p := &Pool{db: db, cfg: cfg, slots: map[uint]*poolSlot{}}
	if err := p.reload(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Pool) reload() error {
	var rows []models.RadarSession
	if err := p.db.Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	// Close removed sessions.
	alive := map[uint]struct{}{}
	for i := range rows {
		row := rows[i]
		alive[row.ID] = struct{}{}
		if existing, ok := p.slots[row.ID]; ok {
			existing.row = row
			continue
		}
		sess, err := NewSession(SessionConfig{
			ProfileDir:         row.ProfileDir,
			Headless:           p.cfg.Headless,
			CallInterval:       p.cfg.CallInterval,
			DetailInterval:     p.cfg.DetailInterval,
			ChromePath:         p.cfg.ChromePath,
			AutoDownloadChrome: p.cfg.AutoDownloadChrome,
			ChromeCacheDir:     p.cfg.ChromeCacheDir,
		})
		if err != nil {
			return err
		}
		id := row.ID
		sess.SetStateChangeHook(func() { go p.persistSlot(id) })
		if row.CooldownUntil != nil {
			sess.ApplyPersistedState(*row.CooldownUntil, row.NeedVerify, row.VerifyURL)
		} else {
			sess.ApplyPersistedState(time.Time{}, row.NeedVerify, row.VerifyURL)
		}
		p.slots[row.ID] = &poolSlot{row: row, session: sess}
	}
	for id, slot := range p.slots {
		if _, ok := alive[id]; ok {
			continue
		}
		_ = slot.session.Close()
		delete(p.slots, id)
	}
	return nil
}

// Close shuts down all browser sessions.
func (p *Pool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var first error
	for id, slot := range p.slots {
		if err := slot.session.Close(); err != nil && first == nil {
			first = err
		}
		delete(p.slots, id)
	}
	return first
}

// CountEnabled returns how many enabled slots exist.
func (p *Pool) CountEnabled() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, s := range p.slots {
		if s.row.Enabled {
			n++
		}
	}
	return n
}

// CountAvailable returns idle slots that can take a scan now.
func (p *Pool) CountAvailable() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.countAvailableUnlocked(time.Now())
}

func (p *Pool) countAvailableUnlocked(now time.Time) int {
	n := 0
	for _, s := range p.slots {
		if !s.busy && s.row.AvailableForScan(now) {
			n++
		}
	}
	return n
}

// HasAvailable reports whether any slot can take a scan now.
func (p *Pool) HasAvailable() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.countAvailableUnlocked(time.Now()) > 0
}

// SlotAvailable reports whether a specific slot can take a scan (not busy).
func (p *Pool) SlotAvailable(id uint) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	slot, ok := p.slots[id]
	if !ok {
		return false
	}
	now := time.Now()
	return !slot.busy && slot.row.AvailableForScan(now)
}

// Acquire picks an idle logged-in session not in cooldown/verify.
func (p *Pool) Acquire(ctx context.Context) (*Lease, error) {
	_ = ctx
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	var best *poolSlot
	for _, s := range p.slots {
		if s.busy || !s.row.AvailableForScan(now) {
			continue
		}
		if best == nil {
			best = s
			continue
		}
		// Prefer least recently used.
		if s.row.LastUsedAt == nil {
			best = s
			continue
		}
		if best.row.LastUsedAt != nil && s.row.LastUsedAt.Before(*best.row.LastUsedAt) {
			best = s
		}
	}
	if best == nil {
		if p.anyLoggedInUnlocked(now) {
			return nil, fmt.Errorf("%w: 所有会话均在冷却或待验证，请稍后再试", ErrRiskControl)
		}
		return nil, ErrNotLoggedIn
	}
	best.busy = true
	nowCopy := now
	best.row.LastUsedAt = &nowCopy
	_ = p.db.Model(&models.RadarSession{}).Where("id = ?", best.row.ID).Update("last_used_at", now).Error
	id := best.row.ID
	sess := best.session
	return &Lease{
		ID:      id,
		Session: sess,
		release: func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if slot, ok := p.slots[id]; ok {
				slot.busy = false
				p.syncRowFromSessionLocked(slot)
			}
		},
	}, nil
}

func (p *Pool) anyLoggedInUnlocked(now time.Time) bool {
	for _, s := range p.slots {
		if s.row.Enabled && s.row.LoggedIn {
			if s.row.NeedVerify || s.row.InCooldown(now) {
				return true
			}
		}
	}
	return false
}

// Get returns the runtime session for management APIs.
func (p *Pool) Get(id uint) (*models.RadarSession, *Session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	slot, ok := p.slots[id]
	if !ok {
		return nil, nil, gorm.ErrRecordNotFound
	}
	p.syncRowFromSessionLocked(slot)
	row := slot.row
	return &row, slot.session, nil
}

// ListSnapshots returns DB-backed session rows with live flags refreshed.
func (p *Pool) ListSnapshots() ([]models.RadarSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]models.RadarSession, 0, len(p.slots))
	for _, s := range p.slots {
		p.syncRowFromSessionLocked(s)
		out = append(out, s.row)
	}
	return out, nil
}

// Create adds a new profile slot.
func (p *Pool) Create(name string) (*models.RadarSession, error) {
	if name == "" {
		name = "会话"
	}
	row := &models.RadarSession{
		Name:       name,
		ProfileDir: "", // filled after ID
		Enabled:    true,
	}
	if err := p.db.Create(row).Error; err != nil {
		return nil, err
	}
	dir := filepath.Join(p.cfg.ProfilesRoot, fmt.Sprintf("%d", row.ID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		_ = p.db.Delete(row).Error
		return nil, err
	}
	row.ProfileDir = dir
	if err := p.db.Save(row).Error; err != nil {
		return nil, err
	}
	if err := p.reload(); err != nil {
		return nil, err
	}
	return row, nil
}

// Delete removes a session slot and optionally the profile directory.
func (p *Pool) Delete(id uint, removeProfile bool) error {
	p.mu.Lock()
	slot, ok := p.slots[id]
	if ok {
		if slot.busy {
			p.mu.Unlock()
			return fmt.Errorf("会话正在使用中，请稍后再删")
		}
		_ = slot.session.Close()
		delete(p.slots, id)
	}
	p.mu.Unlock()
	var row models.RadarSession
	if err := p.db.First(&row, id).Error; err != nil {
		return err
	}
	dir := row.ProfileDir
	if err := p.db.Delete(&row).Error; err != nil {
		return err
	}
	if removeProfile && dir != "" {
		clearProfileLocks(dir)
		_ = os.RemoveAll(dir)
	}
	return nil
}

// SetEnabled toggles a session.
func (p *Pool) SetEnabled(id uint, enabled bool) error {
	if err := p.db.Model(&models.RadarSession{}).Where("id = ?", id).Update("enabled", enabled).Error; err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if slot, ok := p.slots[id]; ok {
		slot.row.Enabled = enabled
	}
	return nil
}

// ResumeVerify clears need_verify after the user finishes captcha.
func (p *Pool) ResumeVerify(id uint) error {
	_, sess, err := p.Get(id)
	if err != nil {
		return err
	}
	sess.ClearVerify()
	p.persistSlot(id)
	return nil
}

// RefreshLoginCache updates LoggedIn/nick from live Status.
func (p *Pool) RefreshLoginCache(id uint) (Status, error) {
	row, sess, err := p.Get(id)
	if err != nil {
		return Status{}, err
	}
	st, err := sess.Status(context.Background())
	if err != nil {
		return st, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if slot, ok := p.slots[id]; ok {
		slot.row.LoggedIn = st.LoggedIn
		slot.row.Nick = st.Account.Nick
		slot.row.UserID = st.Account.UserID
		slot.row.NeedVerify = st.NeedVerify
		slot.row.VerifyURL = st.VerifyURL
		if st.InCooldown {
			cu := st.CooldownUntil
			slot.row.CooldownUntil = &cu
		}
		_ = p.db.Model(&models.RadarSession{}).Where("id = ?", id).Updates(map[string]any{
			"logged_in":   slot.row.LoggedIn,
			"nick":        slot.row.Nick,
			"user_id":     slot.row.UserID,
			"need_verify": slot.row.NeedVerify,
			"verify_url":  slot.row.VerifyURL,
		}).Error
		*row = slot.row
	}
	return st, nil
}

func (p *Pool) persistSlot(id uint) {
	p.mu.Lock()
	slot, ok := p.slots[id]
	p.mu.Unlock()
	if !ok || slot.session == nil {
		return
	}
	cu := slot.session.CooldownUntil()
	need := slot.session.NeedVerify()
	vurl := slot.session.VerifyURL()
	var cooldown *time.Time
	if !cu.IsZero() {
		cooldown = &cu
	}
	err := p.db.Model(&models.RadarSession{}).Where("id = ?", id).Updates(map[string]any{
		"cooldown_until": cooldown,
		"need_verify":    need,
		"verify_url":     vurl,
	}).Error
	if err != nil && logger.Lg != nil {
		logger.Lg.Warn("persist session slot failed", zap.Uint("id", id), zap.Error(err))
	}
	p.mu.Lock()
	if s, ok := p.slots[id]; ok {
		s.row.CooldownUntil = cooldown
		s.row.NeedVerify = need
		s.row.VerifyURL = vurl
	}
	p.mu.Unlock()
}

func (p *Pool) syncRowFromSessionLocked(slot *poolSlot) {
	if slot == nil || slot.session == nil {
		return
	}
	cu := slot.session.CooldownUntil()
	if !cu.IsZero() {
		slot.row.CooldownUntil = &cu
	} else {
		slot.row.CooldownUntil = nil
	}
	slot.row.NeedVerify = slot.session.NeedVerify()
	slot.row.VerifyURL = slot.session.VerifyURL()
}

// MarkSlotRisk applies risk to a leased session and persists.
func (p *Pool) MarkSlotRisk(id uint, d time.Duration, verifyURL, lastErr string) {
	p.mu.Lock()
	slot, ok := p.slots[id]
	p.mu.Unlock()
	if !ok {
		return
	}
	slot.session.MarkRisk(d, verifyURL)
	if lastErr != "" {
		_ = p.db.Model(&models.RadarSession{}).Where("id = ?", id).Update("last_error", lastErr).Error
	}
	p.persistSlot(id)
}
