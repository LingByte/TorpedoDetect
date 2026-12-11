package parse

import (
	"encoding/json"
	"strings"
)

// ExtractVerifyURL looks for punish / x5sec / captcha URLs in raw mtop JSON.
// Many risk responses only carry ret codes with no URL — empty is normal.
func ExtractVerifyURL(raw []byte) string {
	raw = UnwrapJSONString(raw)
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) == nil && len(env.Data) > 0 {
		dataBytes := UnwrapJSONString(env.Data)
		var data map[string]any
		if json.Unmarshal(dataBytes, &data) == nil {
			if u := firstString(data["url"], data["punishUrl"], data["redirectUrl"], data["result"]); u != "" && LooksLikeVerifyURL(u) {
				return u
			}
			// Nested common shapes.
			for _, key := range []string{"data", "result", "model", "content"} {
				if nested, ok := data[key].(map[string]any); ok {
					if u := firstString(nested["url"], nested["punishUrl"], nested["redirectUrl"]); u != "" && LooksLikeVerifyURL(u) {
						return u
					}
				}
			}
		}
	}
	return findURLInText(string(raw))
}

func findURLInText(s string) string {
	for _, marker := range []string{"https://", "http://"} {
		rest := s
		for {
			idx := strings.Index(rest, marker)
			if idx < 0 {
				break
			}
			chunk := rest[idx:]
			end := len(chunk)
			for i, r := range chunk {
				if r == '"' || r == '\'' || r == ' ' || r == '\\' || r == '<' || r == '>' || r == ')' || r == '}' || r == ',' {
					end = i
					break
				}
			}
			cand := strings.TrimRight(chunk[:end], ".,);]")
			if LooksLikeVerifyURL(cand) {
				return cand
			}
			rest = chunk[len(marker):]
		}
	}
	return ""
}

// LooksLikeVerifyURL reports captcha / punish style URLs.
func LooksLikeVerifyURL(u string) bool {
	l := strings.ToLower(strings.TrimSpace(u))
	if l == "" {
		return false
	}
	return strings.Contains(l, "punish") || strings.Contains(l, "x5sec") ||
		strings.Contains(l, "_____tmd_____") || strings.Contains(l, "captcha") ||
		strings.Contains(l, "bixi") || strings.Contains(l, "slide")
}
