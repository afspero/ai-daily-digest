package config

import (
	"bufio"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"
)

type SiteConfig struct {
	Title       string `json:"title"`
	Badge       string `json:"badge"`
	Subtitle    string `json:"subtitle"`
	AuthorName  string `json:"author_name"`
	AuthorURL   string `json:"author_url"`
	AuthorIntro string `json:"author_intro"`
	BaseURL         string `json:"base_url"`
	Timezone        string `json:"timezone"`
	GoatCounterCode string `json:"goatcounter_code,omitempty"`
}

type ArxivQueryConfig struct {
	Name       string `json:"name"`
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
}

type RSSFeedConfig struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Tier  string `json:"tier"`
}

type SourcesConfig struct {
	EnabledGroups   []string           `json:"enabled_groups"`
	ArxivCategories []string           `json:"arxiv_categories"`
	ArxivQueries    []ArxivQueryConfig `json:"arxiv_queries"`
	CustomRSS       []RSSFeedConfig    `json:"custom_rss"`
	HTTPTimeoutSec  int                `json:"http_timeout_sec"`
	MaxWorkers      int                `json:"max_workers"`
	CacheTTLSec     int                `json:"cache_ttl_sec"`
}

type PaperTopic struct {
	Label    string   `json:"label"`
	Parent   string   `json:"parent,omitempty"` // 所属一级大领域（为空时自身即为一级领域）
	Keywords []string `json:"keywords"`
}

type FocusConfig struct {
	PaperTopics    []PaperTopic `json:"paper_topics"`
	IndustryTopics []string     `json:"industry_topics"`
	BlockedWords   []string     `json:"blocked_words"`
}

type LimitsConfig struct {
	PaperCandidateMax      int `json:"paper_candidate_max"`
	PaperSelectedTarget    int `json:"paper_selected_target"`
	PaperMustReadMin       int `json:"paper_must_read_min,omitempty"`
	PaperMustReadMax       int `json:"paper_must_read_max,omitempty"`
	IndustryCandidateMax   int `json:"industry_candidate_max"`
	IndustrySelectedTarget int `json:"industry_selected_target"`
	IndustryTopPickMin     int `json:"industry_top_pick_min,omitempty"`
	IndustryTopPickMax     int `json:"industry_top_pick_max,omitempty"`
}

type LLMConfig struct {
	Enabled     bool    `json:"enabled"`
	BaseURL     string  `json:"base_url"`
	APIKey      string  `json:"api_key"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
	TimeoutSec  int     `json:"timeout_sec"`
}

type EmailConfig struct {
	Enabled  bool     `json:"enabled"`
	SMTPHost string   `json:"smtp_host"`
	SMTPPort int      `json:"smtp_port"`
	UseSSL   bool     `json:"use_ssl"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	From     string   `json:"from"`
	To       []string `json:"to"`
}

type FeishuConfig struct {
	Enabled    bool   `json:"enabled"`
	WebhookURL string `json:"webhook_url"`
	Secret     string `json:"secret"`
}

type DingTalkConfig struct {
	Enabled    bool   `json:"enabled"`
	WebhookURL string `json:"webhook_url"`
	Secret     string `json:"secret"`
}

type WeComConfig struct {
	Enabled    bool   `json:"enabled"`
	WebhookURL string `json:"webhook_url"`
}

type NotifyConfig struct {
	Email    EmailConfig    `json:"email"`
	Feishu   FeishuConfig   `json:"feishu"`
	DingTalk DingTalkConfig `json:"dingtalk"`
	WeCom    WeComConfig    `json:"wecom"`
}

type Config struct {
	Site    SiteConfig    `json:"site"`
	Sources SourcesConfig `json:"sources"`
	Focus   FocusConfig   `json:"focus"`
	Limits  LimitsConfig  `json:"limits"`
	LLM     LLMConfig     `json:"llm"`
	Notify  NotifyConfig  `json:"notify"`
}

// Default 返回开箱即用的默认配置。
func Default() Config {
	return Config{
		Site: SiteConfig{
			Title:      "每日 AI 论文与行业日报",
			Badge:      "AI DAILY DIGEST",
			Subtitle:   "论文深读 × 行业情报 · 多源并查集去重与趋势判断",
			AuthorName: "Daily Digest",
			Timezone:   "Asia/Shanghai",
		},
		Sources: SourcesConfig{
			EnabledGroups: []string{
				"hf-papers",
				"arxiv-papers",
				"dev-hot",
				"rss-curated",
			},
			ArxivCategories: []string{"cs.AI", "cs.CL", "cs.CV", "cs.LG", "cs.SE", "cs.CR"},
			HTTPTimeoutSec:  10,
			MaxWorkers:      10,
			CacheTTLSec:     7200,
		},
		Limits: LimitsConfig{
			PaperCandidateMax:      60,
			PaperSelectedTarget:    15,
			PaperMustReadMin:       4,
			PaperMustReadMax:       6,
			IndustryCandidateMax:   90,
			IndustrySelectedTarget: 32,
			IndustryTopPickMin:     4,
			IndustryTopPickMax:     6,
		},
		LLM: LLMConfig{
			Enabled:     true,
			BaseURL:     "https://api.openai.com/v1",
			Model:       "gpt-4o-mini",
			Temperature: 0.3,
			TimeoutSec:  120,
		},
	}
}

// LoadEnvFile 解析简单的 .env 文件到进程环境变量（不覆盖已存在的环境变量）。
func LoadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

// Load 读取配置文件并应用环境变量覆盖（适合 GitHub Actions Secrets 与本地 .env）。
func Load(path string) (Config, error) {
	LoadEnvFile(".env")

	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			// 如果指定了 config.json 但不存在，自动尝试回退 config.example.json
			if path == "config.json" {
				if fallback, ferr := os.ReadFile("config.example.json"); ferr == nil {
					raw = fallback
					err = nil
				}
			}
			if err != nil {
				return cfg, err
			}
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return cfg, err
		}
	}

	applyDefaults(&cfg)
	applyEnvOverrides(&cfg)
	return cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Sources.HTTPTimeoutSec <= 0 {
		cfg.Sources.HTTPTimeoutSec = 10
	}
	if cfg.Sources.MaxWorkers <= 0 {
		cfg.Sources.MaxWorkers = 10
	}
	if cfg.Sources.CacheTTLSec <= 0 {
		cfg.Sources.CacheTTLSec = 7200
	}
	if cfg.Limits.PaperCandidateMax <= 0 {
		cfg.Limits.PaperCandidateMax = 60
	}
	if cfg.Limits.PaperSelectedTarget <= 0 {
		cfg.Limits.PaperSelectedTarget = 15
	}
	if cfg.Limits.IndustryCandidateMax <= 0 {
		cfg.Limits.IndustryCandidateMax = 90
	}
	if cfg.Limits.IndustrySelectedTarget <= 0 {
		cfg.Limits.IndustrySelectedTarget = 32
	}
	if cfg.Limits.PaperMustReadMin <= 0 {
		cfg.Limits.PaperMustReadMin = 4
	}
	if cfg.Limits.PaperMustReadMax < cfg.Limits.PaperMustReadMin {
		cfg.Limits.PaperMustReadMax = cfg.Limits.PaperMustReadMin + 2
	}
	if cfg.Limits.IndustryTopPickMin <= 0 {
		cfg.Limits.IndustryTopPickMin = 4
	}
	if cfg.Limits.IndustryTopPickMax < cfg.Limits.IndustryTopPickMin {
		cfg.Limits.IndustryTopPickMax = cfg.Limits.IndustryTopPickMin + 2
	}
	if cfg.LLM.TimeoutSec <= 0 {
		cfg.LLM.TimeoutSec = 120
	}
	if cfg.Site.Timezone == "" {
		cfg.Site.Timezone = "Asia/Shanghai"
	}
}

func applyEnvOverrides(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("SITE_BASE_URL")); v != "" {
		cfg.Site.BaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("GOATCOUNTER_CODE")); v != "" {
		v = strings.TrimPrefix(strings.TrimPrefix(v, "https://"), "http://")
		v = strings.TrimSuffix(strings.Split(v, "/")[0], ".goatcounter.com")
		cfg.Site.GoatCounterCode = strings.TrimSpace(v)
	}

	// LLM 覆盖
	if v := strings.TrimSpace(os.Getenv("LLM_BASE_URL")); v != "" {
		cfg.LLM.BaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("LLM_API_KEY")); v != "" {
		cfg.LLM.APIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("LLM_MODEL")); v != "" {
		cfg.LLM.Model = v
	}

	// SMTP 覆盖
	if v := strings.TrimSpace(os.Getenv("SMTP_ENABLED")); v != "" {
		cfg.Notify.Email.Enabled = parseBool(v)
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_HOST")); v != "" {
		cfg.Notify.Email.SMTPHost = v
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			cfg.Notify.Email.SMTPPort = p
		}
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_USE_SSL")); v != "" {
		cfg.Notify.Email.UseSSL = parseBool(v)
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_USERNAME")); v != "" {
		cfg.Notify.Email.Username = v
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_PASSWORD")); v != "" {
		cfg.Notify.Email.Password = v
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_FROM")); v != "" {
		cfg.Notify.Email.From = v
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_TO")); v != "" {
		parts := strings.Split(v, ",")
		var tos []string
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				tos = append(tos, s)
			}
		}
		if len(tos) > 0 {
			cfg.Notify.Email.To = tos
		}
	}
	if cfg.Notify.Email.Username != "" && cfg.Notify.Email.Password != "" && len(cfg.Notify.Email.To) > 0 && os.Getenv("SMTP_ENABLED") == "" {
		// 如果通过环境变量配齐了发信参数，自动启用
		if os.Getenv("SMTP_HOST") != "" {
			cfg.Notify.Email.Enabled = true
		}
	}

	// Webhook 覆盖
	if v := strings.TrimSpace(os.Getenv("FEISHU_WEBHOOK_URL")); v != "" {
		cfg.Notify.Feishu.WebhookURL = v
		cfg.Notify.Feishu.Enabled = true
	}
	if v := strings.TrimSpace(os.Getenv("FEISHU_SECRET")); v != "" {
		cfg.Notify.Feishu.Secret = v
	}
	if v := strings.TrimSpace(os.Getenv("DINGTALK_WEBHOOK_URL")); v != "" {
		cfg.Notify.DingTalk.WebhookURL = v
		cfg.Notify.DingTalk.Enabled = true
	}
	if v := strings.TrimSpace(os.Getenv("DINGTALK_SECRET")); v != "" {
		cfg.Notify.DingTalk.Secret = v
	}
	if v := strings.TrimSpace(os.Getenv("WECOM_WEBHOOK_URL")); v != "" {
		cfg.Notify.WeCom.WebhookURL = v
		cfg.Notify.WeCom.Enabled = true
	}
}

func parseBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// LoadLocation 加载配置时区，无法加载时默认回退 UTC+8（北京时间）。
func LoadLocation(tz string) *time.Location {
	if s := strings.TrimSpace(tz); s != "" {
		if loc, err := time.LoadLocation(s); err == nil {
			return loc
		}
	}
	return time.FixedZone("CST", 8*3600)
}
