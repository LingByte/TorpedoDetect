package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const riskStateFile = "goofish-risk.json"

type riskState struct {
	NeedVerify    bool      `json:"needVerify"`
	VerifyURL     string    `json:"verifyURL,omitempty"`
	CooldownUntil time.Time `json:"cooldownUntil,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (s *Session) riskStatePath() string {
	return filepath.Join(s.cfg.ProfileDir, riskStateFile)
}

func (s *Session) loadRiskStateLocked() {
	raw, err := os.ReadFile(s.riskStatePath())
	if err != nil {
		return
	}
	var st riskState
	if json.Unmarshal(raw, &st) != nil {
		return
	}
	s.needVerify = st.NeedVerify
	s.verifyURL = st.VerifyURL
	s.cooldownUntil = st.CooldownUntil
}

func (s *Session) saveRiskStateLocked() {
	st := riskState{
		NeedVerify:    s.needVerify,
		VerifyURL:     s.verifyURL,
		CooldownUntil: s.cooldownUntil,
		UpdatedAt:     time.Now(),
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.riskStatePath(), raw, 0o600)
}

func (s *Session) clearRiskStateFile() {
	_ = os.Remove(s.riskStatePath())
}
