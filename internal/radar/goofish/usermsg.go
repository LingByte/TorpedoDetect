// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"errors"
	"strings"
)

// UserMessage turns collector/session errors into short Chinese copy for UI / ScanRun.
func UserMessage(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, ErrNotLoggedIn):
		return "尚未登录闲鱼，请先到「会话」页扫码登录后再扫描"
	case errors.Is(err, ErrSessionExpired):
		return "闲鱼登录已失效，请到「会话」页重新扫码登录"
	case errors.Is(err, ErrRiskControl):
		return "闲鱼触发风控（访问过于频繁），请稍后再试；如出现验证码请先在浏览器完成验证"
	case errors.Is(err, ErrNeedCaptcha):
		return "闲鱼需要人工验证，请先在浏览器完成验证后再扫描"
	case errors.Is(err, ErrRateLimited):
		return "闲鱼请求过于频繁，请稍后再试"
	case errors.Is(err, ErrTimeout):
		return "闲鱼接口超时或限流，请稍后再试，避免连续频繁扫描"
	case errors.Is(err, ErrBrowser):
		return "浏览器会话异常，可尝试在「会话」页清除后重新登录"
	case errors.Is(err, ErrBizFail):
		return "闲鱼返回业务错误，请稍后重试"
	}
	return FriendlyScanMessage(err.Error())
}

// FriendlyScanMessage rewrites known English / raw mtop ret strings for display
// (also covers messages already persisted on ScanRun rows).
func FriendlyScanMessage(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(s, "session missing"), strings.Contains(s, "open login window"),
		strings.Contains(s, "ErrNotLoggedIn"), strings.Contains(s, "尚未登录"):
		return "尚未登录闲鱼，请先到「会话」页扫码登录后再扫描"
	case strings.Contains(s, "session expired"), strings.Contains(s, "请login again"),
		strings.Contains(s, "FAIL_SYS_SESSION_EXPIRED"):
		return "闲鱼登录已失效，请到「会话」页重新扫码登录"
	case strings.Contains(s, "RGV587"), strings.Contains(s, "被挤爆"),
		strings.Contains(s, "USER_VALIDATE"), strings.Contains(s, "risk control"):
		return "闲鱼触发风控（访问过于频繁），请稍后再试；如出现验证码请先在浏览器完成验证"
	case strings.Contains(s, "TIMEOUT"), strings.Contains(lower, "api timeout"),
		strings.Contains(s, "接口超时"):
		return "闲鱼接口超时或限流，请稍后再试，避免连续频繁扫描"
	case strings.Contains(s, "human verification"), strings.Contains(s, "captcha"):
		return "闲鱼需要人工验证，请先在浏览器完成验证后再扫描"
	case strings.Contains(s, "traffic limited"), strings.Contains(s, "rate limit"):
		return "闲鱼请求过于频繁，请稍后再试"
	case strings.Contains(s, "browser session"), strings.Contains(s, "chrome failed"):
		return "浏览器会话异常，可尝试在「会话」页清除后重新登录"
	case strings.Contains(s, "正在扫描中"):
		return s
	default:
		return s
	}
}
