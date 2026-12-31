package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/dedup"
	"daily-digest/internal/fetch"
	"daily-digest/internal/llm"
	"daily-digest/internal/model"
	"daily-digest/internal/notify"
	"daily-digest/internal/site"
)

// RunOptions 定义单次日报生成与推送流水线的运行参数。
type RunOptions struct {
	Date         string
	DataDir      string
	SiteDir      string
	OutDir       string
	CachePath    string
	SkipLLM      bool
	DryRun       bool
	ForceRefresh bool
	NoCache      bool
}

// RunResult 返回流水线执行结果摘要，方便调用方记录日志或二次集成。
type RunResult struct {
	DigestPath   string
	PreviewPath  string
	Digest       model.DailyDigest
	DaysArchived int
	SearchCount  int
	NotifyErrors []error
}

// Run 执行完整流水线：并发采集 -> 并查集去重与打分 -> AI 双轨策展 -> 存档建站校验 -> HTML 邮件预览 -> 推送分发。
func Run(ctx context.Context, cfg config.Config, opts RunOptions) (RunResult, error) {
	loc := config.LoadLocation(cfg.Site.Timezone)
	targetDate := opts.Date
	if targetDate == "" {
		targetDate = time.Now().In(loc).Format("2006-01-02")
	}

	fmt.Fprintf(os.Stderr, "🚀 [%s] 开始并发采集论文轨与行业轨多源信息（免登录 / SSRF 防护）...\n", targetDate)
	collected := fetch.CollectAll(ctx, cfg, targetDate, opts.CachePath, !opts.NoCache, opts.ForceRefresh)

	now := time.Now().UTC()
	paperClusters, paperStats := dedup.ClusterAndRankPapers(collected.PaperEntries, cfg.Focus.PaperTopics, cfg.Focus.BlockedWords, now)
	indClusters, indStats := dedup.ClusterAndRankIndustry(collected.IndustryEntries, cfg.Focus.IndustryTopics, cfg.Focus.BlockedWords, now)

	if len(paperClusters) > cfg.Limits.PaperCandidateMax {
		paperClusters = paperClusters[:cfg.Limits.PaperCandidateMax]
	}
	if len(indClusters) > cfg.Limits.IndustryCandidateMax {
		indClusters = indClusters[:cfg.Limits.IndustryCandidateMax]
	}
	paperStats.CandidateCount = len(paperClusters)
	indStats.CandidateCount = len(indClusters)

	updateTime := time.Now().In(loc).Format("2006-01-02 15:04:05")
	bundle := model.CandidatesBundle{
		SchemaVersion: "2.0",
		Date:          targetDate,
		UpdateTime:    updateTime,
		PaperStats:    paperStats,
		IndustryStats: indStats,
		OKSources:     collected.OKSources,
		TotalSources:  collected.TotalSources,
		Sources:       collected.Telemetry,
		Papers:        paperClusters,
		Industry:      indClusters,
	}

	if opts.OutDir != "" {
		if err := os.MkdirAll(opts.OutDir, 0o755); err == nil {
			if raw, mErr := json.MarshalIndent(bundle, "", "  "); mErr == nil {
				_ = os.WriteFile(filepath.Join(opts.OutDir, fmt.Sprintf("candidates-%s.json", targetDate)), raw, 0o644)
			}
		}
	}

	fmt.Fprintf(os.Stderr, "✅ 采集与并查集去重完成：连通 %d/%d 源\n", collected.OKSources, collected.TotalSources)
	fmt.Fprintf(os.Stderr, "   📚 论文轨：原始 %d 篇 → 去重 %d 篇（多源共振 %d）→ 候选池 %d 篇\n",
		paperStats.RawArticles, paperStats.UniqueClusters, paperStats.MultiSourceClusters, paperStats.CandidateCount)
	fmt.Fprintf(os.Stderr, "   ⚡ 行业轨：原始 %d 条 → 去重 %d 条（多源共振 %d）→ 候选池 %d 条\n",
		indStats.RawArticles, indStats.UniqueClusters, indStats.MultiSourceClusters, indStats.CandidateCount)

	if len(paperClusters) == 0 && len(indClusters) == 0 {
		return RunResult{}, fmt.Errorf("论文轨与行业轨均未拉取到任何有效条目，请检查网络或代理设置")
	}

	fmt.Fprintln(os.Stderr, "🧠 开始双轨策展与防幻觉短 ID 回填...")
	digest := llm.Curate(ctx, cfg, bundle, opts.SkipLLM)

	savedPath, err := site.SaveDailyDigest(opts.DataDir, digest)
	if err != nil {
		return RunResult{}, fmt.Errorf("保存单日账本失败: %w", err)
	}
	fmt.Fprintf(os.Stderr, "💾 单日双轨账本已归档: %s（策展模式: %s）\n", savedPath, digest.CuratedBy)

	daysCount, searchCount, err := site.BuildStaticSite(opts.DataDir, opts.SiteDir, cfg)
	if err != nil {
		return RunResult{}, fmt.Errorf("静态站构建失败: %w", err)
	}
	if err := site.ValidateSite(opts.SiteDir); err != nil {
		return RunResult{}, fmt.Errorf("静态站校验失败: %w", err)
	}
	fmt.Fprintf(os.Stderr, "🌐 静态站与 Atom RSS 构建校验通过：共 %d 期存档，全库检索 %d 条 -> %s\n", daysCount, searchCount, opts.SiteDir)

	previewPath := ""
	if opts.OutDir != "" {
		if htmlPreview, err := notify.RenderEmailHTML(cfg, digest); err == nil {
			p := filepath.Join(opts.OutDir, fmt.Sprintf("email-%s.html", targetDate))
			if os.WriteFile(p, []byte(htmlPreview), 0o644) == nil {
				previewPath = p
				fmt.Fprintf(os.Stderr, "✉️  邮件 HTML 预览已生成: %s\n", p)
			}
		}
	}

	res := RunResult{
		DigestPath:   savedPath,
		PreviewPath:  previewPath,
		Digest:       digest,
		DaysArchived: daysCount,
		SearchCount:  searchCount,
	}

	if !opts.DryRun {
		res.NotifyErrors = notify.Dispatch(ctx, cfg, digest)
	} else {
		fmt.Fprintln(os.Stderr, "🧪 dry-run 模式已开启，跳过邮件与 Webhook 实际外发。")
	}

	// 自动触发周报（每周日）与月报（月末最后一天）
	if IsSunday(targetDate) {
		fmt.Fprintln(os.Stderr, "📅 今日为周日，自动触发本周周报复盘...")
		if _, pErr := RunPeriodic(ctx, cfg, PeriodicOptions{
			Kind:    "weekly",
			Date:    targetDate,
			DataDir: opts.DataDir,
			SiteDir: opts.SiteDir,
			OutDir:  opts.OutDir,
			SkipLLM: opts.SkipLLM,
			DryRun:  opts.DryRun,
		}); pErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️ 自动生成周报失败: %v\n", pErr)
		}
	}
	if IsMonthEnd(targetDate) {
		fmt.Fprintln(os.Stderr, "📆 今日为月末最后一天，自动触发本月月报复盘...")
		if _, pErr := RunPeriodic(ctx, cfg, PeriodicOptions{
			Kind:    "monthly",
			Date:    targetDate,
			DataDir: opts.DataDir,
			SiteDir: opts.SiteDir,
			OutDir:  opts.OutDir,
			SkipLLM: opts.SkipLLM,
			DryRun:  opts.DryRun,
		}); pErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️ 自动生成月报失败: %v\n", pErr)
		}
	}

	return res, nil
}

// ProbeAndPrune 并发探测配置文件中所有信源连通性；prune=true 时自动剔除异常源并回写（绝不写入任何环境变量密钥）。
func ProbeAndPrune(ctx context.Context, cfgPath string, prune bool) error {
	rawFile, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}
	var fileCfg config.Config
	if err := json.Unmarshal(rawFile, &fileCfg); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}
	if fileCfg.Sources.HTTPTimeoutSec <= 0 {
		fileCfg.Sources.HTTPTimeoutSec = 10
	}
	if fileCfg.Sources.MaxWorkers <= 0 {
		fileCfg.Sources.MaxWorkers = 12
	}

	loc := config.LoadLocation(fileCfg.Site.Timezone)
	targetDate := time.Now().In(loc).Format("2006-01-02")

	fmt.Fprintf(os.Stderr, "🔎 正在无缓存并发探测 %s 中的全部信源...\n", cfgPath)
	res := fetch.CollectAll(ctx, fileCfg, targetDate, "", false, true)

	okByID := make(map[string]bool)
	var okList, badList []model.SourceTelemetry
	for _, t := range res.Telemetry {
		if t.Status == "ok" && t.ArticleCount > 0 {
			okByID[t.SourceID] = true
			okList = append(okList, t)
		} else {
			badList = append(badList, t)
		}
	}

	fmt.Fprintf(os.Stderr, "\n✅ 探活完成：%d/%d 源稳定可用，%d 源异常/超时\n", len(okList), len(res.Telemetry), len(badList))
	if len(badList) > 0 {
		fmt.Fprintln(os.Stderr, "❌ 异常/超时信源：")
		for _, b := range badList {
			fmt.Fprintf(os.Stderr, "   - [%s] %s (%s): %s\n", b.GroupID, b.SourceName, b.SourceID, b.Note)
		}
	}

	if !prune || len(badList) == 0 {
		return nil
	}
	if len(okList) == 0 {
		return fmt.Errorf("所有信源均未连通（疑似断网或代理异常），已中止 --prune 防止误清空配置")
	}

	pruneSources(&fileCfg, okByID)

	out, err := json.MarshalIndent(fileCfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if err := os.WriteFile(cfgPath, append(out, '\n'), 0o644); err != nil {
		return fmt.Errorf("写回配置文件失败: %w", err)
	}
	fmt.Fprintf(os.Stderr, "🧹 已自动剔除 %d 个不稳定/超时信源并更新配置: %s（保留 %d 个稳定源）\n", len(badList), cfgPath, len(okList))
	return nil
}

func pruneSources(cfg *config.Config, okByID map[string]bool) {
	var keptRSS []config.RSSFeedConfig
	for _, f := range cfg.Sources.CustomRSS {
		if okByID[f.ID] {
			keptRSS = append(keptRSS, f)
		}
	}
	cfg.Sources.CustomRSS = keptRSS

	singleGroupSource := map[string]string{
		"hf-papers":         "hf-papers",
		"openreview-papers": "openreview",
		"builders-x":        "builders-x",
		"builders-podcasts": "builders-podcasts",
	}
	var keptGroups []string
	for _, g := range cfg.Sources.EnabledGroups {
		if sid, isSingle := singleGroupSource[g]; isSingle && !okByID[sid] {
			continue
		}
		keptGroups = append(keptGroups, g)
	}
	cfg.Sources.EnabledGroups = keptGroups

	var keptCats []string
	for _, cat := range cfg.Sources.ArxivCategories {
		if okByID["arxiv-cat-"+normalizeCatID(cat)] {
			keptCats = append(keptCats, cat)
		}
	}
	cfg.Sources.ArxivCategories = keptCats

	var keptQueries []config.ArxivQueryConfig
	for i, q := range cfg.Sources.ArxivQueries {
		if okByID[fmt.Sprintf("arxiv-query-%d", i+1)] {
			keptQueries = append(keptQueries, q)
		}
	}
	cfg.Sources.ArxivQueries = keptQueries
}

func normalizeCatID(cat string) string {
	out := make([]byte, 0, len(cat))
	for i := 0; i < len(cat); i++ {
		c := cat[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c == '.' {
			c = '-'
		}
		out = append(out, c)
	}
	return string(out)
}
