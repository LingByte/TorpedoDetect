package goofish

import (
	"errors"
	"fmt"
	"strings"
)

// UserMessage turns collector/session errors into short Chinese copy for CLI / UI.
func UserMessage(err error) string {
	if err == nil {
		return ""
	}
	var re *RiskError
	if errors.As(err, &re) && re != nil {
		base := UserMessage(re.Unwrap())
		if re.VerifyURL != "" {
			return base + "\n验证链接: " + re.VerifyURL
		}
		return base
	}
	switch {
	case errors.Is(err, ErrNotLoggedIn):
		return "尚未登录闲鱼，请先 -login 扫码登录"
	case errors.Is(err, ErrSessionExpired):
		return "闲鱼登录已失效，请重新 -login"
	case errors.Is(err, ErrRiskControl):
		return "闲鱼触发风控（访问过频）。可 -verify 打开可见浏览器完成验证，再 -clear-risk；多数风控包不含独立验证链接"
	case errors.Is(err, ErrNeedCaptcha):
		return "闲鱼需要人工验证。有链接则打开链接；没有则 -verify 用同一 profile 打开可见窗口完成滑块，再 -clear-risk"
	case errors.Is(err, ErrRateLimited):
		return "闲鱼请求过于频繁，请稍后再试"
	case errors.Is(err, ErrTimeout):
		return "闲鱼接口超时，请稍后再试，避免连续频繁请求"
	case errors.Is(err, ErrBrowser):
		return "浏览器会话异常，可关掉占用 profile 的 Chrome 后重试，或重新 -login"
	case errors.Is(err, ErrBizFail):
		return "闲鱼返回业务错误，请稍后重试"
	case errors.Is(err, ErrChromeRequired):
		return "未找到可用 Chrome，请安装或去掉 -no-download 允许自动下载"
	}
	return FriendlyMessage(err.Error())
}

// FriendlyMessage rewrites known English / raw mtop strings for display.
func FriendlyMessage(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "not logged in"), strings.Contains(s, "尚未登录"):
		return "尚未登录闲鱼，请先 -login 扫码登录"
	case strings.Contains(s, "RGV587"), strings.Contains(lower, "risk control"),
		strings.Contains(s, "USER_VALIDATE"):
		return "闲鱼触发风控，请稍后再试或完成验证后 -clear-risk"
	case strings.Contains(lower, "human verification"), strings.Contains(lower, "captcha"):
		return "闲鱼需要人工验证，完成后请 -clear-risk"
	case strings.Contains(s, "TIMEOUT"), strings.Contains(s, "接口超时"):
		return "闲鱼接口超时，请稍后再试"
	case strings.Contains(lower, "chrome failed"), strings.Contains(lower, "browser session"):
		return "浏览器会话异常，请重试或重新登录"
	default:
		return s
	}
}

// RiskError wraps a risk/captcha sentinel with an optional verify URL.
type RiskError struct {
	Err       error
	VerifyURL string
}

func (e *RiskError) Error() string {
	if e == nil || e.Err == nil {
		return "goofish: risk"
	}
	if e.VerifyURL == "" {
		return e.Err.Error()
	}
	return fmt.Sprintf("%s (verify=%s)", e.Err.Error(), e.VerifyURL)
}

func (e *RiskError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// WrapRisk attaches verifyURL when err is a risk-class error.
func WrapRisk(err error, verifyURL string) error {
	if err == nil {
		return nil
	}
	if !IsRiskErr(err) {
		return err
	}
	var existing *RiskError
	if errors.As(err, &existing) && existing != nil {
		if verifyURL != "" && existing.VerifyURL == "" {
			existing.VerifyURL = verifyURL
		}
		return existing
	}
	return &RiskError{Err: err, VerifyURL: verifyURL}
}

// RiskVerifyURL extracts verify URL from a RiskError chain.
func RiskVerifyURL(err error) string {
	var re *RiskError
	if errors.As(err, &re) && re != nil {
		return re.VerifyURL
	}
	return ""
}
