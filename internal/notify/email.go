package notify

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"html/template"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

const emailHTMLTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.SiteTitle}} · {{.Digest.Date}}</title>
</head>
<body style="margin:0;padding:0;background-color:#f5f5f2;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;color:#1c1917;line-height:1.65;">
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background-color:#f5f5f2;padding:20px 10px;">
<tr><td align="center">
<table role="presentation" width="680" cellspacing="0" cellpadding="0" style="max-width:680px;width:100%;background-color:#ffffff;border-radius:12px;overflow:hidden;border:1px solid #e7e5e4;">

  <!-- Header -->
  <tr>
    <td style="background:linear-gradient(135deg,#18181b 0%,#27272a 100%);padding:28px 28px 24px;color:#fafaf9;">
      <div style="font-size:11px;letter-spacing:2px;text-transform:uppercase;color:#a1a1aa;margin-bottom:8px;">{{.Badge}} · {{.Digest.Date}} {{.Digest.Weekday}}</div>
      <div style="font-size:22px;font-weight:700;line-height:1.3;margin-bottom:8px;">{{.SiteTitle}}</div>
      <div style="font-size:13px;color:#d4d4d8;">
        精选论文 <strong>{{len .Digest.Papers}}</strong> 篇 · 行业情报 <strong>{{len .Digest.IndustryItems}}</strong> 条 · 连通信源 <strong>{{.Digest.OKSources}}/{{.Digest.TotalSources}}</strong>
        {{if .ArchiveURL}} · <a href="{{.ArchiveURL}}" style="color:#fbbf24;text-decoration:none;">在线网页版 →</a>{{end}}
      </div>
    </td>
  </tr>

  <!-- SECTION 1: 论文日报 -->
  <tr>
    <td style="padding:26px 28px 10px;">
      <div style="font-size:17px;font-weight:700;color:#18181b;border-left:4px solid #2563eb;padding-left:10px;margin-bottom:12px;">
        📚 论文日报 · Paper Daily
      </div>
      {{if .Digest.PaperOverview}}
      <div style="background-color:#eff6ff;border:1px solid #dbeafe;border-radius:8px;padding:14px 16px;font-size:14px;color:#1e3a8a;margin-bottom:18px;">
        <strong>今日论文主线：</strong>{{.Digest.PaperOverview}}
      </div>
      {{end}}

      {{if .Digest.PaperMustReads}}
      <div style="font-size:14px;font-weight:700;color:#27272a;margin:14px 0 10px;">🌟 今日必读论文（Must-Read）</div>
      {{range .Digest.PaperMustReads}}
      <div style="border:1px solid #e4e4e7;border-radius:8px;padding:14px 16px;margin-bottom:12px;background-color:#fafafa;">
        <div style="font-size:12px;color:#2563eb;font-weight:600;margin-bottom:4px;">
          [{{.ID}}] {{.Direction}}{{if .SubDirection}} · {{.SubDirection}}{{end}}
          {{if .HeatBadge}} · <span style="color:#d97706;">🔥 {{.HeatBadge}}</span>{{end}}
          {{if gt .ResonanceCount 1}} · <span style="color:#dc2626;">{{.ResonanceCount}}源共振</span>{{end}}
        </div>
        <div style="font-size:15px;font-weight:700;margin-bottom:4px;">
          <a href="{{.PrimaryURL}}" style="color:#18181b;text-decoration:none;">{{.TitleZH}}</a>
        </div>
        {{if ne .Title .TitleZH}}<div style="font-size:12px;color:#71717a;margin-bottom:8px;">{{.Title}}</div>{{end}}
        {{if .Problem}}<div style="font-size:13px;margin-bottom:4px;"><strong>痛点：</strong>{{.Problem}}</div>{{end}}
        {{if .Method}}<div style="font-size:13px;margin-bottom:4px;"><strong>方法：</strong>{{.Method}}</div>{{end}}
        {{if .KeyResult}}<div style="font-size:13px;margin-bottom:4px;"><strong>结果：</strong>{{.KeyResult}}</div>{{end}}
        {{if .Takeaway}}<div style="font-size:13px;color:#1d4ed8;margin-top:6px;">💡 <strong>启发：</strong>{{.Takeaway}}</div>{{end}}
        <div style="margin-top:8px;font-size:12px;">
          <a href="{{.PrimaryURL}}" style="color:#2563eb;text-decoration:none;">阅读原文</a>
          {{if .CodeURL}} · <a href="{{.CodeURL}}" style="color:#059669;text-decoration:none;">开源代码</a>{{end}}
        </div>
      </div>
      {{end}}
      {{end}}

      {{if .Digest.PaperTrends}}
      <div style="font-size:14px;font-weight:700;color:#27272a;margin:16px 0 8px;">🔬 学术趋势观察</div>
      <ul style="margin:0 0 16px;padding-left:18px;font-size:13.5px;color:#3f3f46;">
        {{range .Digest.PaperTrends}}
        <li style="margin-bottom:8px;"><strong>{{.Title}}：</strong>{{.Body}} {{range .EvidenceIDs}}<span style="color:#2563eb;font-size:12px;">[{{.}}]</span> {{end}}</li>
        {{end}}
      </ul>
      {{end}}

      {{if .OtherPapers}}
      <div style="font-size:14px;font-weight:700;color:#27272a;margin:14px 0 8px;">📄 更多精选论文速览</div>
      <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="border-collapse:collapse;">
        {{range .OtherPapers}}
        <tr>
          <td style="padding:8px 0;border-bottom:1px solid #f4f4f5;font-size:13.5px;">
            <span style="display:inline-block;background:#eff6ff;color:#1d4ed8;font-size:11px;padding:1px 6px;border-radius:4px;margin-right:6px;">{{.Direction}}{{if .SubDirection}} · {{.SubDirection}}{{end}}</span>
            <a href="{{.PrimaryURL}}" style="color:#18181b;font-weight:600;text-decoration:none;">{{.TitleZH}}</a>
            {{if .HeatBadge}}<span style="font-size:11px;color:#d97706;margin-left:4px;">({{.HeatBadge}})</span>{{end}}
            {{if .CodeURL}} <a href="{{.CodeURL}}" style="font-size:11px;color:#059669;text-decoration:none;">[Code]</a>{{end}}
            <div style="font-size:12.5px;color:#52525b;margin-top:3px;">{{if .Method}}{{.Method}}{{else}}{{.Problem}}{{end}}</div>
          </td>
        </tr>
        {{end}}
      </table>
      {{end}}
    </td>
  </tr>

  <!-- Divider -->
  <tr><td style="padding:8px 28px;"><hr style="border:none;border-top:1px dashed #d4d4d8;"></td></tr>

  <!-- SECTION 2: 行业日报 -->
  <tr>
    <td style="padding:14px 28px 24px;">
      <div style="font-size:17px;font-weight:700;color:#18181b;border-left:4px solid #ea580c;padding-left:10px;margin-bottom:12px;">
        ⚡ 行业日报 · Industry Daily
      </div>
      {{if .Digest.IndustryTake}}
      <div style="background-color:#fff7ed;border:1px solid #fed7aa;border-radius:8px;padding:14px 16px;font-size:14px;color:#9a3412;margin-bottom:18px;">
        <strong>30 秒主线判断：</strong>{{.Digest.IndustryTake}}
      </div>
      {{end}}

      {{if .Digest.IndustryTopPicks}}
      <div style="font-size:14px;font-weight:700;color:#27272a;margin:14px 0 10px;">🏆 今日重磅 Top Picks</div>
      {{range .Digest.IndustryTopPicks}}
      <div style="border:1px solid #e4e4e7;border-radius:8px;padding:13px 16px;margin-bottom:10px;background-color:#fafafa;">
        <div style="font-size:12px;color:#c2410c;font-weight:600;margin-bottom:4px;">
          [{{.ID}}] {{.Category}} · {{.PrimarySource}}
          {{if gt .ResonanceCount 1}} · 🔥 {{.ResonanceCount}}源共振{{end}}
          {{if .HeatBadge}} · {{.HeatBadge}}{{end}}
        </div>
        <div style="font-size:15px;font-weight:700;margin-bottom:4px;">
          <a href="{{.PrimaryURL}}" style="color:#18181b;text-decoration:none;">{{.Headline}}</a>
        </div>
        <div style="font-size:13px;color:#3f3f46;">{{.OneLiner}}</div>
        {{if .EditorNote}}
        <div style="font-size:12.5px;color:#9a3412;margin-top:6px;background:#fff7ed;padding:6px 10px;border-radius:6px;">💡 <strong>短评：</strong>{{.EditorNote}}</div>
        {{end}}
      </div>
      {{end}}
      {{end}}

      {{if .Digest.IndustryInsights}}
      <div style="font-size:14px;font-weight:700;color:#27272a;margin:16px 0 8px;">🔭 行业趋势判断</div>
      <ul style="margin:0 0 16px;padding-left:18px;font-size:13.5px;color:#3f3f46;">
        {{range .Digest.IndustryInsights}}
        <li style="margin-bottom:8px;"><strong>{{.Title}}：</strong>{{.Body}} {{range .EvidenceIDs}}<span style="color:#c2410c;font-size:12px;">[{{.}}]</span> {{end}}</li>
        {{end}}
      </ul>
      {{end}}

      {{if .OtherIndustry}}
      <div style="font-size:14px;font-weight:700;color:#27272a;margin:14px 0 8px;">🗞️ 全量情报速览</div>
      <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="border-collapse:collapse;">
        {{range .OtherIndustry}}
        <tr>
          <td style="padding:8px 0;border-bottom:1px solid #f4f4f5;font-size:13.5px;">
            <span style="display:inline-block;background:#fff7ed;color:#c2410c;font-size:11px;padding:1px 6px;border-radius:4px;margin-right:6px;">{{.Category}}</span>
            <a href="{{.PrimaryURL}}" style="color:#18181b;font-weight:600;text-decoration:none;">{{.Headline}}</a>
            <span style="font-size:11px;color:#71717a;margin-left:4px;">· {{.PrimarySource}}{{if gt .ResonanceCount 1}} · 🔥{{.ResonanceCount}}源{{end}}</span>
            <div style="font-size:12.5px;color:#52525b;margin-top:3px;">{{.OneLiner}}</div>
          </td>
        </tr>
        {{end}}
      </table>
      {{end}}
    </td>
  </tr>

  <!-- Footer -->
  <tr>
    <td style="background-color:#fafaf9;border-top:1px solid #e7e5e4;padding:16px 28px;font-size:12px;color:#71717a;text-align:center;">
      生成时间：{{.Digest.UpdateTime}} · 引擎：{{.Digest.CuratedBy}}
      {{if .ArchiveURL}} · <a href="{{.ArchiveURL}}" style="color:#52525b;">查看完整历史存档与全库检索</a>{{end}}
    </td>
  </tr>

</table>
</td></tr>
</table>
</body>
</html>`

type emailTemplateData struct {
	SiteTitle     string
	Badge         string
	ArchiveURL    string
	Digest        model.DailyDigest
	OtherPapers   []model.PaperItem
	OtherIndustry []model.IndustryItem
}

// RenderEmailHTML 渲染精美的 HTML 邮件正文（可用于发信或本地保存预览）。
func RenderEmailHTML(cfg config.Config, digest model.DailyDigest) (string, error) {
	tpl, err := template.New("email").Parse(emailHTMLTemplate)
	if err != nil {
		return "", err
	}
	mustIDs := make(map[string]bool)
	for _, p := range digest.PaperMustReads {
		mustIDs[p.ID] = true
	}
	var otherPapers []model.PaperItem
	for _, p := range digest.Papers {
		if !mustIDs[p.ID] {
			otherPapers = append(otherPapers, p)
		}
	}

	topIDs := make(map[string]bool)
	for _, it := range digest.IndustryTopPicks {
		topIDs[it.ID] = true
	}
	var otherIndustry []model.IndustryItem
	for _, it := range digest.IndustryItems {
		if !topIDs[it.ID] {
			otherIndustry = append(otherIndustry, it)
		}
	}

	archiveURL := ""
	if cfg.Site.BaseURL != "" && !strings.Contains(cfg.Site.BaseURL, "your-username") {
		archiveURL = strings.TrimRight(cfg.Site.BaseURL, "/") + "/#/" + digest.Date
	}

	var buf bytes.Buffer
	err = tpl.Execute(&buf, emailTemplateData{
		SiteTitle:     cfg.Site.Title,
		Badge:         cfg.Site.Badge,
		ArchiveURL:    archiveURL,
		Digest:        digest,
		OtherPapers:   otherPapers,
		OtherIndustry: otherIndustry,
	})
	return buf.String(), err
}

// SendEmail 通过 SMTP 发送 HTML 日报邮件（兼容 465 SSL 与 587 STARTTLS）。
func SendEmail(cfg config.Config, digest model.DailyDigest) error {
	ec := cfg.Notify.Email
	if !ec.Enabled {
		return nil
	}
	if ec.SMTPHost == "" || ec.SMTPPort <= 0 || ec.Username == "" || ec.Password == "" || len(ec.To) == 0 {
		return fmt.Errorf("SMTP 配置不完整（请检查 host/port/username/password/to）")
	}
	fromAddr := ec.From
	if fromAddr == "" {
		fromAddr = ec.Username
	}
	htmlBody, err := RenderEmailHTML(cfg, digest)
	if err != nil {
		return err
	}

	subject := fmt.Sprintf("【AI 双轨日报】%s %s · 论文 %d 篇 & 行业 %d 条",
		digest.Date, digest.Weekday, len(digest.Papers), len(digest.IndustryItems))
	return sendRawHTMLEmail(cfg, subject, htmlBody)
}

func sendRawHTMLEmail(cfg config.Config, subject, htmlBody string) error {
	ec := cfg.Notify.Email
	if !ec.Enabled {
		return nil
	}
	if ec.SMTPHost == "" || ec.SMTPPort <= 0 || ec.Username == "" || ec.Password == "" || len(ec.To) == 0 {
		return fmt.Errorf("SMTP 配置不完整（请检查 host/port/username/password/to）")
	}
	fromAddr := ec.From
	if fromAddr == "" {
		fromAddr = ec.Username
	}

	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s <%s>\r\n", mime.QEncoding.Encode("utf-8", cfg.Site.Title), fromAddr)
	fmt.Fprintf(&msg, "To: %s\r\n", strings.Join(ec.To, ", "))
	fmt.Fprintf(&msg, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&msg, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")

	encoded := base64.StdEncoding.EncodeToString([]byte(htmlBody))
	for i := 0; i < len(encoded); i += 76 {
		end := i + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		msg.WriteString(encoded[i:end] + "\r\n")
	}

	addr := fmt.Sprintf("%s:%d", ec.SMTPHost, ec.SMTPPort)
	auth := smtp.PlainAuth("", ec.Username, ec.Password, ec.SMTPHost)
	tlsCfg := &tls.Config{ServerName: ec.SMTPHost}

	if ec.UseSSL || ec.SMTPPort == 465 {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr, tlsCfg)
		if err != nil {
			return fmt.Errorf("SMTP SSL 连接失败: %w", err)
		}
		client, err := smtp.NewClient(conn, ec.SMTPHost)
		if err != nil {
			_ = conn.Close()
			return err
		}
		defer client.Close()
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP 认证失败: %w", err)
		}
		if err := client.Mail(fromAddr); err != nil {
			return err
		}
		for _, rcpt := range ec.To {
			if err := client.Rcpt(rcpt); err != nil {
				return err
			}
		}
		w, err := client.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(msg.Bytes()); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return client.Quit()
	}

	return smtp.SendMail(addr, auth, fromAddr, ec.To, msg.Bytes())
}
