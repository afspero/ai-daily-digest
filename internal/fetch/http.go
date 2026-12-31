package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var (
	reCDATA       = regexp.MustCompile(`<!\[CDATA\[([\s\S]*?)\]\]>`)
	reHTMLTags    = regexp.MustCompile(`<[^>]+>`)
	reWhitespace  = regexp.MustCompile(`\s+`)
	reButtonArrow = regexp.MustCompile(`\s*[（(【\[]?\s*(?:(?:点击|点此|戳)\s*)?(?:(?:查看|阅读|展开)\s*)?(?:原文|全文|更多|详情)(?:链接)?\s*[）)】\]]?\s*[>》›»→]+`)
	reButtonEnd   = regexp.MustCompile(`\s*[（(【\[]?\s*(?:(?:点击|点此|戳)\s*)?(?:查看|阅读|展开)\s*(?:原文|全文|更多|详情)(?:链接)?\s*[）)】\]]?\s*[…。.]*\s*$`)
	reEnButton    = regexp.MustCompile(`(?i)\s*(?:Read more|Continue reading|Read the full (?:story|article))\s*(?:[»›>→]+|[.…]*\s*$)`)
	reEllipsisTag = regexp.MustCompile(`\s*\[(?:…|\.\.\.)\]\s*$`)
	reArxivID     = regexp.MustCompile(`(?i)(?:arxiv\.org/(?:abs|pdf)/|papers/)(\d{4}\.\d{4,5})(?:v\d+)?`)
	reArxivPlain  = regexp.MustCompile(`\b(\d{4}\.\d{4,5})(?:v\d+)?\b`)
	reGitHubURL   = regexp.MustCompile(`https?://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)
)

// HTTPError 表示非 2xx HTTP 状态码错误。
type HTTPError struct {
	Code int
	URL  string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("HTTP %d (%s)", e.Code, e.URL)
}

// SafeClient 提供带 SSRF 防护与大小上限的安全直连 HTTP 客户端。
type SafeClient struct {
	client *http.Client
}

// NewSafeClient 创建带超时与 SSRF 拦截的客户端。
func NewSafeClient(timeout time.Duration) *SafeClient {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// 若配置了系统代理（常见如 127.0.0.1:7890），DialContext 连的是代理自身，
			// 目标站点的 SSRF 校验已在 FetchText / CheckRedirect 的 assertPublicURL 中完成。
			if !hasEnvProxy() {
				host, _, err := net.SplitHostPort(addr)
				if err != nil {
					host = addr
				}
				if err := assertPublicHost(ctx, host); err != nil {
					return nil, err
				}
			}
			return dialer.DialContext(ctx, network, addr)
		},
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}
	c := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("重定向次数过多")
			}
			return assertPublicURL(req.Context(), req.URL.String())
		},
	}
	return &SafeClient{client: c}
}

func hasEnvProxy() bool {
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			return true
		}
	}
	return false
}

func assertPublicURL(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("无效 URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("不支持的协议: %s", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("URL 缺少主机名")
	}
	return assertPublicHost(ctx, host)
}

func assertPublicHost(ctx context.Context, host string) error {
	lower := strings.ToLower(strings.TrimSpace(host))
	if lower == "localhost" || lower == "localhost.localdomain" {
		return errors.New("SSRF 防护拦截本地回环地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("SSRF 防护拦截非公网地址: %s", host)
		}
		return nil
	}
	// 如果系统配置了 HTTP 代理，不强制本地 DNS 拦截，仅检查主机名规则
	if proxyURL, _ := http.ProxyFromEnvironment(&http.Request{URL: &url.URL{Scheme: "https", Host: host}}); proxyURL != nil {
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("DNS 解析失败 (%s): %w", host, err)
	}
	for _, ipAddr := range ips {
		if isBlockedIP(ipAddr.IP) {
			return fmt.Errorf("SSRF 防护拦截非公网地址: %s -> %s", host, ipAddr.IP.String())
		}
	}
	return nil
}

var fakeIPNet = func() *net.IPNet {
	_, n, _ := net.ParseCIDR("198.18.0.0/15")
	return n
}()

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	// 放行透明代理常见 Fake-IP 网段 (198.18.0.0/15)
	if fakeIPNet != nil && fakeIPNet.Contains(ip) {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// FetchText 拉取文本内容（上限 4MB）。
func (s *SafeClient) FetchText(ctx context.Context, rawURL string, headers map[string]string) (string, error) {
	if err := assertPublicURL(ctx, rawURL); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &HTTPError{Code: resp.StatusCode, URL: rawURL}
	}
	limited := io.LimitReader(resp.Body, 4*1024*1024)
	body, err := io.ReadAll(limited)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// FetchJSON 拉取并反序列化 JSON。
func (s *SafeClient) FetchJSON(ctx context.Context, rawURL string, dst any) error {
	text, err := s.FetchText(ctx, rawURL, map[string]string{"Accept": "application/json, */*"})
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), dst)
}

// TranslateError 将底层网络错误转换为可读中文描述。
func TranslateError(err error) string {
	if err == nil {
		return ""
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch {
		case he.Code == 401 || he.Code == 403:
			return fmt.Sprintf("HTTP %d: 平台限制未登录读取", he.Code)
		case he.Code == 404:
			return "HTTP 404: 目标日期或接口尚未生成"
		case he.Code == 412 || he.Code == 418:
			return fmt.Sprintf("HTTP %d: 触发站点反爬拦截", he.Code)
		case he.Code == 429:
			return "HTTP 429: 请求频繁触发限流"
		case he.Code >= 500:
			return fmt.Sprintf("HTTP %d: 源站服务端异常", he.Code)
		default:
			return fmt.Sprintf("HTTP %d", he.Code)
		}
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded") {
		return "请求超时（网络较慢或海外源需代理）"
	}
	if len([]rune(msg)) > 120 {
		return string([]rune(msg)[:120])
	}
	return msg
}

// DecodeHTMLText 清除 CDATA、HTML 标签并反转义实体。
func DecodeHTMLText(raw string) string {
	if raw == "" {
		return ""
	}
	s := reCDATA.ReplaceAllString(raw, "$1")
	s = html.UnescapeString(s)
	s = reHTMLTags.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = reWhitespace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// CleanSummary 清洗摘要尾部的按钮文案并在标点处优雅截断。
func CleanSummary(raw string, maxRunes int) string {
	text := DecodeHTMLText(raw)
	text = reButtonArrow.ReplaceAllString(text, " ")
	text = reEnButton.ReplaceAllString(text, " ")
	text = reEllipsisTag.ReplaceAllString(text, "")
	text = reButtonEnd.ReplaceAllString(text, "")
	text = strings.TrimSpace(reWhitespace.ReplaceAllString(text, " "))
	if maxRunes <= 0 {
		return text
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	cut := string(runes[:maxRunes])
	minCut := int(float64(maxRunes) * 0.55)
	for _, sep := range []string{"。", "；", "！", "？", ". ", "; "} {
		if idx := strings.LastIndex(cut, sep); idx >= 0 {
			if len([]rune(cut[:idx])) >= minCut {
				return strings.TrimSpace(cut[:idx+len(sep)])
			}
		}
	}
	return strings.TrimRight(cut, "，、,. ") + "…"
}

// NormalizeURL 归一化 URL 并剥离常见追踪参数。
func NormalizeURL(raw string, base string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return ""
	}
	u, err := url.Parse(val)
	if err != nil {
		return ""
	}
	if base != "" {
		if bu, berr := url.Parse(base); berr == nil {
			u = bu.ResolveReference(u)
		}
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return ""
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	if u.Path != "/" {
		u.Path = strings.TrimRight(u.Path, "/")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || strings.HasPrefix(lk, "spm") ||
			strings.HasPrefix(lk, "scm") || lk == "from" || lk == "hmsr" || lk == "ref" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// ParseISODate 尝试解析常见 RSS / ISO / RFC 时间并转为 UTC RFC3339。
func ParseISODate(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return ""
	}
	beijing := time.FixedZone("CST", 8*3600)
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2006-01-02",
	}
	for _, layout := range layouts {
		var t time.Time
		var err error
		if layout == "2006-01-02 15:04:05" || layout == "2006-01-02" {
			t, err = time.ParseInLocation(layout, val, beijing)
		} else {
			t, err = time.Parse(layout, val)
		}
		if err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

// ExtractArxivID 从 URL 或文本中提取规范化的 arXiv 编号（不含版本号 vN）。
func ExtractArxivID(inputs ...string) string {
	for _, s := range inputs {
		if m := reArxivID.FindStringSubmatch(s); len(m) > 1 {
			return m[1]
		}
	}
	for _, s := range inputs {
		if strings.Contains(strings.ToLower(s), "arxiv") {
			if m := reArxivPlain.FindStringSubmatch(s); len(m) > 1 {
				return m[1]
			}
		}
	}
	return ""
}

// ExtractGitHubURL 从摘要中提取首个 GitHub 仓库链接。
func ExtractGitHubURL(text string) string {
	m := reGitHubURL.FindString(text)
	if m == "" {
		return ""
	}
	return strings.TrimRight(m, ".,;:)】]")
}
