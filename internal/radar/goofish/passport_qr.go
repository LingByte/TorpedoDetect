// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/skip2/go-qrcode"
	"go.uber.org/zap"
	"golang.org/x/net/publicsuffix"
)

const (
	passportHost  = "https://passport.goofish.com"
	miniLoginURL  = passportHost + "/mini_login.htm"
	qrGenerateURL = passportHost + "/newlogin/qrcode/generate.do"
	qrQueryURL    = passportHost + "/newlogin/qrcode/query.do"
	loginTokenURL = passportHost + "/login_token/login.do"
	mmstatURL     = "https://log.mmstat.com/eg.js"
)

type passportQRSession struct {
	client *http.Client
	csrf   string
	hsiz   string
	cna    string
	t      string
	ck     string
	ua     string
}

func newHTTPClient() (*http.Client, error) {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout: 30 * time.Second,
		Jar:     jar,
	}, nil
}

func passportHeaders() http.Header {
	h := make(http.Header)
	h.Set("User-Agent", desktopUA)
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	h.Set("sec-ch-ua", `"Google Chrome";v="124", "Chromium";v="124", "Not.A/Brand";v="99"`)
	h.Set("sec-ch-ua-mobile", "?0")
	h.Set("sec-ch-ua-platform", `"macOS"`)
	h.Set("sec-fetch-dest", "empty")
	h.Set("sec-fetch-mode", "cors")
	h.Set("sec-fetch-site", "same-origin")
	h.Set("Referer", passportHost+"/mini_login.htm")
	h.Set("Origin", passportHost)
	return h
}

// passportStartQR boots passport cookies + generates a QR payload (no Chrome).
func passportStartQR(ctx context.Context) (dataURL string, sess *passportQRSession, err error) {
	client, err := newHTTPClient()
	if err != nil {
		return "", nil, err
	}
	sess = &passportQRSession{client: client, ua: desktopUA}

	if err := sess.warmCookies(ctx); err != nil {
		logWarn("passport warm cookies", zap.Error(err))
	}
	if err := sess.loadMiniLogin(ctx); err != nil {
		return "", nil, err
	}
	content, t, ck, err := sess.generateQR(ctx)
	if err != nil {
		return "", nil, err
	}
	sess.t, sess.ck = t, ck
	png, err := qrcode.Encode(content, qrcode.Medium, 280)
	if err != nil {
		return "", nil, fmt.Errorf("encode qr: %w", err)
	}
	dataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	logInfo("passport QR generated",
		zap.Int("pngBytes", len(png)),
		zap.String("t", t),
		zap.Bool("hasCsrf", sess.csrf != ""),
		zap.Bool("hasHsiz", sess.hsiz != ""),
		zap.Bool("hasCna", sess.cna != ""),
	)
	return dataURL, sess, nil
}

func logInfo(msg string, fields ...zap.Field) {
	if logger.Lg != nil {
		logger.Lg.Info(msg, fields...)
	}
}

func logWarn(msg string, fields ...zap.Field) {
	if logger.Lg != nil {
		logger.Lg.Warn(msg, fields...)
	}
}

func (s *passportQRSession) warmCookies(ctx context.Context) error {
	// cna from mmstat
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mmstatURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", desktopUA)
	resp, err := s.client.Do(req)
	if err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if cna := cookieVal(s.client, "https://log.mmstat.com", "cna"); cna != "" {
			setCookie(s.client, "https://www.goofish.com", &http.Cookie{Name: "cna", Value: cna, Path: "/", Domain: ".goofish.com"})
			s.cna = cna
		}
	}

	// mtop warm to mint cookie2 / _m_h5_tk
	for _, api := range []string{
		"mtop.taobao.idlehome.home.webpc.feed",
		"mtop.gaia.nodejs.gaia.idle.data.gw.v2.index.get",
	} {
		u := fmt.Sprintf("https://h5api.m.goofish.com/h5/%s/1.0/", api)
		q := url.Values{
			"jsv":           {"2.7.2"},
			"appKey":        {"34839810"},
			"t":             {fmt.Sprintf("%d", time.Now().UnixMilli())},
			"sign":          {""},
			"v":             {"1.0"},
			"type":          {"originaljson"},
			"dataType":      {"json"},
			"timeout":       {"20000"},
			"api":           {api},
			"sessionOption": {"AutoLoginOnly"},
			"spm_cnt":       {"a21ybx.home.0.0"},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u+"?"+q.Encode(), strings.NewReader("data=%7B%7D"))
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", desktopUA)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Referer", homeURL)
		req.Header.Set("Origin", "https://www.goofish.com")
		resp, err := s.client.Do(req)
		if err != nil {
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	s.refreshIDsFromJar()
	return nil
}

func (s *passportQRSession) loadMiniLogin(ctx context.Context) error {
	q := url.Values{
		"lang":           {"zh_cn"},
		"appName":        {"xianyu"},
		"appEntrance":    {"web"},
		"styleType":      {"vertical"},
		"bizParams":      {""},
		"notLoadSsoView": {"false"},
		"notKeepLogin":   {"false"},
		"isMobile":       {"false"},
		"qrCodeFirst":    {"false"},
		"stie":           {"77"},
		"rnd":            {fmt.Sprintf("0.%d", time.Now().UnixNano()%1e15)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, miniLoginURL+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	h := passportHeaders()
	h.Set("Referer", homeURL)
	h.Set("sec-fetch-dest", "iframe")
	h.Set("sec-fetch-mode", "navigate")
	h.Set("sec-fetch-site", "same-site")
	req.Header = h
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("mini_login: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	s.refreshIDsFromJar()
	if s.csrf == "" {
		return fmt.Errorf("mini_login: missing XSRF-TOKEN (status=%d body=%s)", resp.StatusCode, truncate(string(body), 160))
	}
	return nil
}

func (s *passportQRSession) refreshIDsFromJar() {
	if v := cookieVal(s.client, passportHost, "XSRF-TOKEN"); v != "" {
		s.csrf = v
	}
	if v := cookieVal(s.client, "https://www.goofish.com", "cookie2"); v != "" {
		s.hsiz = v
	}
	if v := cookieVal(s.client, "https://www.goofish.com", "cna"); v != "" {
		s.cna = v
	}
	if s.cna == "" {
		if v := cookieVal(s.client, "https://log.mmstat.com", "cna"); v != "" {
			s.cna = v
		}
	}
}

func (s *passportQRSession) generateQR(ctx context.Context) (codeContent, t, ck string, err error) {
	q := url.Values{
		"appName":     {"xianyu"},
		"fromSite":    {"77"},
		"appEntrance": {"web"},
		"_csrf_token": {s.csrf},
		"umidToken":   {""},
		"hsiz":        {s.hsiz},
		"bizParams":   {"taobaoBizLoginFrom=web&renderRefer=" + url.QueryEscape(homeURL)},
		"mainPage":    {"false"},
		"isMobile":    {"false"},
		"lang":        {"zh_CN"},
		"returnUrl":   {""},
		"umidTag":     {"SERVER"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qrGenerateURL+"?"+q.Encode(), nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header = passportHeaders()
	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("generate.do: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", "", err
	}
	var parsed struct {
		Content struct {
			Success bool `json:"success"`
			Data    struct {
				CodeContent string      `json:"codeContent"`
				T           json.Number `json:"t"`
				CK          string      `json:"ck"`
			} `json:"data"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", "", fmt.Errorf("generate.do json: %w (%s)", err, truncate(string(body), 200))
	}
	if !parsed.Content.Success || parsed.Content.Data.CodeContent == "" {
		return "", "", "", fmt.Errorf("generate.do failed: %s", truncate(string(body), 300))
	}
	// Keep exact decimal string — float formatting (1.79e+12) makes query.do return HTML 500.
	t = parsed.Content.Data.T.String()
	if t == "" {
		return "", "", "", fmt.Errorf("generate.do missing t")
	}
	ck = parsed.Content.Data.CK
	return parsed.Content.Data.CodeContent, t, ck, nil
}

type qrPollResult struct {
	Status            string
	Token             string
	IframeRedirect    bool
	IframeRedirectURL string
	Cookies           []*http.Cookie
}

func (s *passportQRSession) queryForm() url.Values {
	return url.Values{
		"appName":         {"xianyu"},
		"fromSite":        {"77"},
		"appEntrance":     {"web"},
		"_csrf_token":     {s.csrf},
		"umidToken":       {""},
		"hsiz":            {s.hsiz},
		"bizParams":       {"taobaoBizLoginFrom=web&renderRefer=" + url.QueryEscape(homeURL)},
		"mainPage":        {"false"},
		"isMobile":        {"false"},
		"lang":            {"zh_CN"},
		"returnUrl":       {""},
		"umidTag":         {"SERVER"},
		"navlanguage":     {"zh-CN"},
		"navUserAgent":    {s.ua},
		"navPlatform":     {"MacIntel"},
		"isIframe":        {"true"},
		"documentReferer": {homeURL},
		"defaultView":     {"sms"},
		"deviceId":        {s.cna},
		"t":               {s.t},
		"ck":              {s.ck},
	}
}

func (s *passportQRSession) poll(ctx context.Context) (qrPollResult, error) {
	s.refreshIDsFromJar()
	form := s.queryForm()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, qrQueryURL+"?appName=xianyu&fromSite=77", strings.NewReader(form.Encode()))
	if err != nil {
		return qrPollResult{}, err
	}
	req.Header = passportHeaders()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		return qrPollResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return qrPollResult{}, err
	}
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 {
		return qrPollResult{}, fmt.Errorf("query.do empty body status=%d", resp.StatusCode)
	}
	if trim[0] == '<' {
		return qrPollResult{}, fmt.Errorf("query.do HTML status=%d body=%s", resp.StatusCode, truncate(string(trim), 180))
	}

	var parsed struct {
		Content struct {
			Data struct {
				QRCodeStatus      string `json:"qrCodeStatus"`
				IframeRedirect    bool   `json:"iframeRedirect"`
				IframeRedirectURL string `json:"iframeRedirectUrl"`
				Token             string `json:"token"`
				LgToken           string `json:"lgToken"`
			} `json:"data"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return qrPollResult{}, fmt.Errorf("query.do json: %w body=%s", err, truncate(string(body), 180))
	}
	token := parsed.Content.Data.Token
	if token == "" {
		token = parsed.Content.Data.LgToken
	}
	out := qrPollResult{
		Status:            parsed.Content.Data.QRCodeStatus,
		Token:             token,
		IframeRedirect:    parsed.Content.Data.IframeRedirect,
		IframeRedirectURL: parsed.Content.Data.IframeRedirectURL,
		Cookies:           resp.Cookies(),
	}
	for _, host := range []string{passportHost, "https://www.goofish.com", "https://goofish.com"} {
		u, _ := url.Parse(host)
		out.Cookies = append(out.Cookies, s.client.Jar.Cookies(u)...)
	}
	return out, nil
}

func (s *passportQRSession) completeLogin(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	q := url.Values{
		"token":    {token},
		"subFlow":  {"DIALOG_CHECK_LOGIN_RPC"},
		"nextCode": {"0018"},
		"bizScene": {"qrcode"},
		"confirm":  {"true"},
	}
	form := url.Values{"deviceId": {s.cna}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginTokenURL+"?"+q.Encode(), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header = passportHeaders()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	logInfo("passport login_token done",
		zap.Int("status", resp.StatusCode),
		zap.String("body", truncate(string(body), 120)),
	)
	return nil
}

func (s *passportQRSession) followRedirect(ctx context.Context, rawURL string) error {
	if rawURL == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", desktopUA)
	req.Header.Set("Referer", passportHost+"/mini_login.htm")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (s *passportQRSession) allCookies() []*http.Cookie {
	var out []*http.Cookie
	for _, host := range []string{passportHost, "https://www.goofish.com", "https://goofish.com", "https://h5api.m.goofish.com"} {
		u, _ := url.Parse(host)
		out = append(out, s.client.Jar.Cookies(u)...)
	}
	return out
}

func cookieVal(client *http.Client, host, name string) string {
	u, err := url.Parse(host)
	if err != nil || client.Jar == nil {
		return ""
	}
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func setCookie(client *http.Client, host string, c *http.Cookie) {
	u, err := url.Parse(host)
	if err != nil || client.Jar == nil {
		return
	}
	client.Jar.SetCookies(u, []*http.Cookie{c})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
