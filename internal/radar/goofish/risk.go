// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"encoding/json"
	"errors"
	"strings"
)

// RiskInfo carries optional captcha / punish URL extracted from mtop payloads.
type RiskInfo struct {
	VerifyURL string
}

// ExtractVerifyURL looks for punish / x5sec URLs in raw mtop JSON.
func ExtractVerifyURL(raw []byte) string {
	raw = unwrapJSONString(raw)
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil || len(env.Data) == 0 {
		// Fall back to scanning the whole blob.
		return findURLInText(string(raw))
	}
	var data map[string]any
	if json.Unmarshal(env.Data, &data) != nil {
		return findURLInText(string(raw))
	}
	if u := firstString(data["url"], data["punishUrl"], data["redirectUrl"]); u != "" && looksLikeVerifyURL(u) {
		return u
	}
	return findURLInText(string(raw))
}

func findURLInText(s string) string {
	const marker = "https://"
	for {
		idx := strings.Index(s, marker)
		if idx < 0 {
			return ""
		}
		rest := s[idx:]
		end := len(rest)
		for i, r := range rest {
			if r == '"' || r == '\'' || r == ' ' || r == '\\' || r == '<' || r == '>' || r == ')' {
				end = i
				break
			}
		}
		cand := strings.TrimRight(rest[:end], ".,);]")
		if looksLikeVerifyURL(cand) {
			return cand
		}
		s = rest[len(marker):]
	}
}

func looksLikeVerifyURL(u string) bool {
	l := strings.ToLower(u)
	return strings.Contains(l, "punish") || strings.Contains(l, "x5sec") ||
		strings.Contains(l, "_____tmd_____") || strings.Contains(l, "captcha")
}

// IsRiskErr reports captcha / rate-limit style errors.
func IsRiskErr(err error) bool {
	return errors.Is(err, ErrRiskControl) || errors.Is(err, ErrNeedCaptcha) || errors.Is(err, ErrRateLimited)
}
