package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

const periodEmailHTMLTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Report.Title}}</title>
</head>
<body style="margin:0;padding:0;background-color:#f4f5f7;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;color:#1c1917;line-height:1.68;">
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background-color:#f4f5f7;padding:20px 10px;">
<tr><td align="center">
<table role="presentation" width="680" cellspacing="0" cellpadding="0" style="max-width:680px;width:100%;background-color:#ffffff;border-radius:12px;overflow:hidden;border:1px solid #e5e7eb;">
  <tr>
    <td style="background:linear-gradient(135deg,#0f172a 0%,#1e3a8a 100%);padding:26px 28px;color:#f8fafc;">
      <div style="font-size:11px;letter-spacing:2px;text-transform:uppercase;color:#93c5fd;margin-bottom:6px;">{{.KindBadge}} · {{.Report.PeriodID}}（{{.Report.StartDate}} ~ {{.Report.EndDate}}）</div>
      <div style="font-size:21px;font-weight:700;margin-bottom:8px;">{{.Report.Title}}</div>
      <div style="font-size:13px;color:#cbd5e1;">
        汇总 <strong>{{.Report.Stats.DaysCovered}}</strong> 天精选 · 二次筛选论文 <strong>{{len .Report.TopPapers}}</strong>/{{.Report.Stats.TotalPoolPapers}} 篇 · 行业 <strong>{{len .Report.TopIndustry}}</strong>/{{.Report.Stats.TotalPoolIndustry}} 条
      </div>
    </td>
  </tr>

  <tr>
    <td style="padding:24px 28px 12px;">
      {{if .Report.ExecutiveSummary}}
      <div style="background:#f8fafc;border:1px solid #e2e8f0;border-left:4px solid #1d4ed8;border-radius:8px;padding:14px 16px;font-size:14px;color:#1e293b;margin-bottom:20px;">
        <strong>周期复盘总评：</strong>{{.Report.ExecutiveSummary}}
      </div>
      {{end}}

      {{if .Report.MacroTrends}}
      <div style="font-size:16px;font-weight:700;margin:0 0 10px;">🔭 跨日宏观趋势复盘</div>
      <ul style="margin:0 0 22px;padding-left:18px;font-size:13.5px;color:#334155;">
        {{range .Report.MacroTrends}}
        <li style="margin-bottom:10px;"><strong>{{.Title}}：</strong>{{.Body}} {{range .EvidenceIDs}}<span style="color:#1d4ed8;font-size:12px;">[{{.}}]</span> {{end}}</li>
        {{end}}
      </ul>
      {{end}}

      {{if .Report.TopPapers}}
      <div style="font-size:16px;font-weight:700;border-left:4px solid #1d4ed8;padding-left:10px;margin:18px 0 12px;">📚 本期精选论文（Top {{len .Report.TopPapers}}）</div>
      {{range .Report.TopPapers}}
      <div style="border:1px solid #e5e7eb;border-radius:8px;padding:12px 15px;margin-bottom:10px;background:#fafafa;">
        <div style="font-size:12px;color:#1d4ed8;font-weight:600;margin-bottom:4px;">
          [{{.ID}}] {{.Direction}}{{if .SubDirection}} · {{.SubDirection}}{{end}}{{if .DigestDate}} · <span style="color:#64748b;">{{.DigestDate}}</span>{{end}}
        </div>
        <div style="font-size:14.5px;font-weight:700;margin-bottom:4px;"><a href="{{.PrimaryURL}}" style="color:#0f172a;text-decoration:none;">{{.TitleZH}}</a></div>
        {{if .Method}}<div style="font-size:13px;color:#475569;margin-bottom:4px;">{{.Method}}</div>{{end}}
        {{if .Takeaway}}<div style="font-size:12.5px;color:#1d4ed8;">💡 {{.Takeaway}}</div>{{end}}
      </div>
      {{end}}
      {{end}}

      {{if .Report.TopIndustry}}
      <div style="font-size:16px;font-weight:700;border-left:4px solid #c2410c;padding-left:10px;margin:22px 0 12px;">⚡ 本期关键行业事件（Top {{len .Report.TopIndustry}}）</div>
      {{range .Report.TopIndustry}}
      <div style="border:1px solid #e5e7eb;border-radius:8px;padding:12px 15px;margin-bottom:10px;background:#fafafa;">
        <div style="font-size:12px;color:#c2410c;font-weight:600;margin-bottom:4px;">
          [{{.ID}}] {{.Category}} · {{.PrimarySource}}{{if .DigestDate}} · <span style="color:#64748b;">{{.DigestDate}}</span>{{end}}{{if gt .ResonanceCount 1}} · 🔥{{.ResonanceCount}}源{{end}}
        </div>
        <div style="font-size:14.5px;font-weight:700;margin-bottom:4px;"><a href="{{.PrimaryURL}}" style="color:#0f172a;text-decoration:none;">{{.Headline}}</a></div>
        <div style="font-size:13px;color:#475569;">{{.OneLiner}}</div>
        {{if .EditorNote}}<div style="font-size:12.5px;color:#9a3412;margin-top:5px;">💡 {{.EditorNote}}</div>{{end}}
      </div>
      {{end}}
      {{end}}
    </td>
  </tr>

  <tr>
    <td style="background:#f8fafc;border-top:1px solid #e5e7eb;padding:14px 28px;font-size:12px;color:#64748b;text-align:center;">
      生成时间：{{.Report.UpdateTime}} · 引擎：{{.Report.CuratedBy}}
    </td>
  </tr>
</table>
</td></tr>
</table>
</body>
</html>`

// RenderPeriodEmailHTML 渲染周报或月报 HTML 邮件。
func RenderPeriodEmailHTML(cfg config.Config, report model.PeriodReport) (string, error) {
	tpl, err := template.New("period_email").Parse(periodEmailHTMLTemplate)
	if err != nil {
		return "", err
	}
	kindBadge := "WEEKLY REVIEW · AI 周报"
	if report.Kind == "monthly" {
		kindBadge = "MONTHLY REVIEW · AI 月报"
	}
	var buf bytes.Buffer
	err = tpl.Execute(&buf, struct {
		KindBadge string
		Report    model.PeriodReport
	}{
		KindBadge: kindBadge,
		Report:    report,
	})
	return buf.String(), err
}

func buildPeriodMarkdown(report model.PeriodReport, maxChars int) string {
	var b strings.Builder
	icon := "📅"
	if report.Kind == "monthly" {
		icon = "📆"
	}
	fmt.Fprintf(&b, "## %s %s\n", icon, report.Title)
	fmt.Fprintf(&b, "> 覆盖 `%s ~ %s`（%d 天）· 精选论文 **%d** 篇 · 关键行业 **%d** 条\n\n",
		report.StartDate, report.EndDate, report.Stats.DaysCovered, len(report.TopPapers), len(report.TopIndustry))

	if report.ExecutiveSummary != "" {
		fmt.Fprintf(&b, "**周期总评**：%s\n\n", report.ExecutiveSummary)
	}
	if len(report.MacroTrends) > 0 {
		b.WriteString("### 🔭 宏观趋势复盘\n")
		for i, t := range report.MacroTrends {
			if i >= 4 {
				break
			}
			fmt.Fprintf(&b, "- **%s**：%s\n", t.Title, truncateText(t.Body, 110))
		}
		b.WriteString("\n")
	}
	if len(report.TopPapers) > 0 {
		b.WriteString("### 📚 周期 Top 论文\n")
		for i, p := range report.TopPapers {
			if i >= 5 {
				break
			}
			fmt.Fprintf(&b, "%d. **[%s] [%s](%s)**\n", i+1, p.Direction, p.TitleZH, p.PrimaryURL)
		}
		b.WriteString("\n")
	}
	if len(report.TopIndustry) > 0 {
		b.WriteString("### ⚡ 周期关键行业事件\n")
		for i, it := range report.TopIndustry {
			if i >= 5 {
				break
			}
			fmt.Fprintf(&b, "%d. **[%s] [%s](%s)** (%s)\n", i+1, it.Category, it.Headline, it.PrimaryURL, it.PrimarySource)
		}
	}

	out := b.String()
	if maxChars > 0 {
		r := []rune(out)
		if len(r) > maxChars {
			return string(r[:maxChars-18]) + "\n\n…（请查看完整网页版）"
		}
	}
	return out
}

// DispatchPeriod 向全部已启用通道发送周报或月报。
func DispatchPeriod(ctx context.Context, cfg config.Config, report model.PeriodReport) []error {
	var errs []error
	label := "周报"
	if report.Kind == "monthly" {
		label = "月报"
	}

	if cfg.Notify.Email.Enabled {
		htmlBody, err := RenderPeriodEmailHTML(cfg, report)
		if err == nil {
			subject := fmt.Sprintf("【AI %s】%s · 精选论文 %d 篇 & 行业 %d 条",
				label, report.Title, len(report.TopPapers), len(report.TopIndustry))
			err = sendRawHTMLEmail(cfg, subject, htmlBody)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ %s邮件发送失败: %v\n", label, err)
			errs = append(errs, fmt.Errorf("email: %w", err))
		} else {
			fmt.Fprintf(os.Stderr, "✅ %s HTML 邮件已发送至 %v\n", label, cfg.Notify.Email.To)
		}
	}

	if cfg.Notify.Feishu.Enabled && strings.TrimSpace(cfg.Notify.Feishu.WebhookURL) != "" {
		md := buildPeriodMarkdown(report, 8000)
		payload := map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"header": map[string]any{
					"template": "indigo",
					"title":    map[string]any{"tag": "plain_text", "content": report.Title},
				},
				"elements": []any{map[string]any{"tag": "markdown", "content": md}},
			},
		}
		if s := strings.TrimSpace(cfg.Notify.Feishu.Secret); s != "" {
			ts := fmt.Sprintf("%d", time.Now().Unix())
			mac := hmac.New(sha256.New, []byte(ts+"\n"+s))
			payload["timestamp"] = ts
			payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		if err := postJSON(ctx, cfg.Notify.Feishu.WebhookURL, payload); err != nil {
			errs = append(errs, fmt.Errorf("feishu: %w", err))
		} else {
			fmt.Fprintf(os.Stderr, "✅ %s飞书推送成功\n", label)
		}
	}

	if cfg.Notify.DingTalk.Enabled && strings.TrimSpace(cfg.Notify.DingTalk.WebhookURL) != "" {
		endpoint := cfg.Notify.DingTalk.WebhookURL
		if s := strings.TrimSpace(cfg.Notify.DingTalk.Secret); s != "" {
			ts := fmt.Sprintf("%d", time.Now().UnixMilli())
			mac := hmac.New(sha256.New, []byte(s))
			_, _ = mac.Write([]byte(ts + "\n" + s))
			sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			sep := "?"
			if strings.Contains(endpoint, "?") {
				sep = "&"
			}
			endpoint = fmt.Sprintf("%s%stimestamp=%s&sign=%s", endpoint, sep, ts, sign)
		}
		payload := map[string]any{
			"msgtype":  "markdown",
			"markdown": map[string]any{"title": report.Title, "text": buildPeriodMarkdown(report, 4000)},
		}
		if err := postJSON(ctx, endpoint, payload); err != nil {
			errs = append(errs, fmt.Errorf("dingtalk: %w", err))
		} else {
			fmt.Fprintf(os.Stderr, "✅ %s钉钉推送成功\n", label)
		}
	}

	if cfg.Notify.WeCom.Enabled && strings.TrimSpace(cfg.Notify.WeCom.WebhookURL) != "" {
		payload := map[string]any{
			"msgtype":  "markdown",
			"markdown": map[string]any{"content": buildPeriodMarkdown(report, 1300)},
		}
		if err := postJSON(ctx, cfg.Notify.WeCom.WebhookURL, payload); err != nil {
			errs = append(errs, fmt.Errorf("wecom: %w", err))
		} else {
			fmt.Fprintf(os.Stderr, "✅ %s企业微信推送成功\n", label)
		}
	}

	return errs
}
