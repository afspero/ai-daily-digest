package notify

import (
	"context"
	"fmt"
	"os"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

// Dispatch 向所有已启用的推送渠道发送日报（单个渠道失败不影响其他渠道）。
func Dispatch(ctx context.Context, cfg config.Config, digest model.DailyDigest) []error {
	var errs []error
	sentAny := false

	if cfg.Notify.Email.Enabled {
		sentAny = true
		if err := SendEmail(cfg, digest); err != nil {
			fmt.Fprintf(os.Stderr, "❌ 邮件发送失败: %v\n", err)
			errs = append(errs, fmt.Errorf("email: %w", err))
		} else {
			fmt.Fprintf(os.Stderr, "✅ HTML 邮件已发送至 %v\n", cfg.Notify.Email.To)
		}
	}

	if cfg.Notify.Feishu.Enabled && cfg.Notify.Feishu.WebhookURL != "" {
		sentAny = true
		if err := SendFeishu(ctx, cfg, digest); err != nil {
			fmt.Fprintf(os.Stderr, "❌ 飞书推送失败: %v\n", err)
			errs = append(errs, fmt.Errorf("feishu: %w", err))
		} else {
			fmt.Fprintln(os.Stderr, "✅ 飞书机器人推送成功")
		}
	}

	if cfg.Notify.DingTalk.Enabled && cfg.Notify.DingTalk.WebhookURL != "" {
		sentAny = true
		if err := SendDingTalk(ctx, cfg, digest); err != nil {
			fmt.Fprintf(os.Stderr, "❌ 钉钉推送失败: %v\n", err)
			errs = append(errs, fmt.Errorf("dingtalk: %w", err))
		} else {
			fmt.Fprintln(os.Stderr, "✅ 钉钉机器人推送成功")
		}
	}

	if cfg.Notify.WeCom.Enabled && cfg.Notify.WeCom.WebhookURL != "" {
		sentAny = true
		if err := SendWeCom(ctx, cfg, digest); err != nil {
			fmt.Fprintf(os.Stderr, "❌ 企业微信推送失败: %v\n", err)
			errs = append(errs, fmt.Errorf("wecom: %w", err))
		} else {
			fmt.Fprintln(os.Stderr, "✅ 企业微信机器人推送成功")
		}
	}

	if !sentAny {
		fmt.Fprintln(os.Stderr, "ℹ️ 当前未启用任何邮件或 Webhook 推送渠道（可在 config.json 或 .env 中启用）。")
	}
	return errs
}
