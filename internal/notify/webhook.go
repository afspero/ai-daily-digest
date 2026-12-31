package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

func buildDigestMarkdown(cfg config.Config, digest model.DailyDigest, maxChars int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## 📰 %s · %s %s\n", cfg.Site.Title, digest.Date, digest.Weekday)
	fmt.Fprintf(&b, "> 论文 **%d** 篇 · 行业 **%d** 条 · 连通信源 **%d/%d**\n\n",
		len(digest.Papers), len(digest.IndustryItems), digest.OKSources, digest.TotalSources)

	// 论文日报精华
	b.WriteString("### 📚 论文日报精选\n")
	if digest.PaperOverview != "" {
		fmt.Fprintf(&b, "**今日主线**：%s\n\n", digest.PaperOverview)
	}
	for i, p := range digest.PaperMustReads {
		if i >= 4 {
			break
		}
		heat := ""
		if p.HeatBadge != "" {
			heat = " · 🔥" + p.HeatBadge
		}
		fmt.Fprintf(&b, "%d. **[%s] [%s](%s)**%s\n", i+1, p.Direction, p.TitleZH, p.PrimaryURL, heat)
		if p.Method != "" {
			fmt.Fprintf(&b, "   - %s\n", truncateText(p.Method, 95))
		}
		if p.Takeaway != "" {
			fmt.Fprintf(&b, "   - 💡 %s\n", truncateText(p.Takeaway, 75))
		}
	}

	b.WriteString("\n### ⚡ 行业日报重磅\n")
	if digest.IndustryTake != "" {
		fmt.Fprintf(&b, "**30秒主线**：%s\n\n", digest.IndustryTake)
	}
	for i, it := range digest.IndustryTopPicks {
		if i >= 4 {
			break
		}
		res := ""
		if it.ResonanceCount >= 2 {
			res = fmt.Sprintf(" · 🔥%d源共振", it.ResonanceCount)
		}
		fmt.Fprintf(&b, "%d. **[%s] [%s](%s)** (%s%s)\n", i+1, it.Category, it.Headline, it.PrimaryURL, it.PrimarySource, res)
		if it.OneLiner != "" {
			fmt.Fprintf(&b, "   - %s\n", truncateText(it.OneLiner, 95))
		}
		if it.EditorNote != "" {
			fmt.Fprintf(&b, "   - 💡 %s\n", truncateText(it.EditorNote, 75))
		}
	}

	if len(digest.IndustryInsights) > 0 {
		b.WriteString("\n### 🔭 今日趋势判断\n")
		for i, ins := range digest.IndustryInsights {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- **%s**：%s\n", ins.Title, truncateText(ins.Body, 110))
		}
	}

	if cfg.Site.BaseURL != "" && !strings.Contains(cfg.Site.BaseURL, "your-username") {
		archiveURL := strings.TrimRight(cfg.Site.BaseURL, "/") + "/#/" + digest.Date
		fmt.Fprintf(&b, "\n👉 [查看完整双轨日报与历史检索](%s)\n", archiveURL)
	}

	out := b.String()
	if maxChars > 0 {
		runes := []rune(out)
		if len(runes) > maxChars {
			return string(runes[:maxChars-20]) + "\n\n…（内容过长，请点链接查看完整版）"
		}
	}
	return out
}

// SendFeishu 发送飞书自定义机器人交互卡片（支持可选签名校验）。
func SendFeishu(ctx context.Context, cfg config.Config, digest model.DailyDigest) error {
	fc := cfg.Notify.Feishu
	if !fc.Enabled || strings.TrimSpace(fc.WebhookURL) == "" {
		return nil
	}
	md := buildDigestMarkdown(cfg, digest, 8000)

	payload := map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"header": map[string]any{
				"template": "blue",
				"title": map[string]any{
					"tag":     "plain_text",
					"content": fmt.Sprintf("%s · %s %s", cfg.Site.Title, digest.Date, digest.Weekday),
				},
			},
			"elements": []any{
				map[string]any{
					"tag":     "markdown",
					"content": md,
				},
			},
		},
	}

	if strings.TrimSpace(fc.Secret) != "" {
		ts := fmt.Sprintf("%d", time.Now().Unix())
		signStr := ts + "\n" + fc.Secret
		mac := hmac.New(sha256.New, []byte(signStr))
		payload["timestamp"] = ts
		payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}

	return postJSON(ctx, fc.WebhookURL, payload)
}

// SendDingTalk 发送钉钉机器人 Markdown 消息（支持可选 HMAC-SHA256 加签）。
func SendDingTalk(ctx context.Context, cfg config.Config, digest model.DailyDigest) error {
	dc := cfg.Notify.DingTalk
	if !dc.Enabled || strings.TrimSpace(dc.WebhookURL) == "" {
		return nil
	}
	endpoint := dc.WebhookURL
	if strings.TrimSpace(dc.Secret) != "" {
		ts := fmt.Sprintf("%d", time.Now().UnixMilli())
		stringToSign := ts + "\n" + dc.Secret
		mac := hmac.New(sha256.New, []byte(dc.Secret))
		_, _ = mac.Write([]byte(stringToSign))
		sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		sep := "?"
		if strings.Contains(endpoint, "?") {
			sep = "&"
		}
		endpoint = fmt.Sprintf("%s%stimestamp=%s&sign=%s", endpoint, sep, ts, sign)
	}

	md := buildDigestMarkdown(cfg, digest, 4000)
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"title": fmt.Sprintf("%s · %s", cfg.Site.Title, digest.Date),
			"text":  md,
		},
	}
	return postJSON(ctx, endpoint, payload)
}

// SendWeCom 发送企业微信群机器人 Markdown 消息（4096 字节限制内）。
func SendWeCom(ctx context.Context, cfg config.Config, digest model.DailyDigest) error {
	wc := cfg.Notify.WeCom
	if !wc.Enabled || strings.TrimSpace(wc.WebhookURL) == "" {
		return nil
	}
	md := buildDigestMarkdown(cfg, digest, 1300) // 中文 UTF-8 约 3 字节/字，保证不超过 4096 字节上限
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"content": md,
		},
	}
	return postJSON(ctx, wc.WebhookURL, payload)
}

func postJSON(ctx context.Context, endpoint string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Webhook HTTP %d: %s", resp.StatusCode, string(respBody))
	}
	// 检查常见国内机器人 200 OK 但业务错误码非 0 的情况
	var check struct {
		ErrCode int    `json:"errcode"`
		Code    int    `json:"code"`
		ErrMsg  string `json:"errmsg"`
		Msg     string `json:"msg"`
	}
	if json.Unmarshal(respBody, &check) == nil {
		if check.ErrCode != 0 {
			return fmt.Errorf("Webhook 业务错误(%d): %s", check.ErrCode, check.ErrMsg)
		}
		if check.Code != 0 {
			return fmt.Errorf("Webhook 业务错误(%d): %s", check.Code, check.Msg)
		}
	}
	return nil
}

func truncateText(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}
