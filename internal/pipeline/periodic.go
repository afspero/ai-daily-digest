package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/llm"
	"daily-digest/internal/model"
	"daily-digest/internal/notify"
	"daily-digest/internal/site"
)

// PeriodicOptions 控制周报/月报复盘生成参数。
type PeriodicOptions struct {
	Kind    string // "weekly" | "monthly" | "both"
	Date    string // 基准日期 YYYY-MM-DD（默认今日）
	DataDir string
	SiteDir string
	OutDir  string
	SkipLLM bool
	DryRun  bool
}

// IsSunday 判断日期是否为周日。
func IsSunday(dateStr string) bool {
	t, err := time.Parse("2006-01-02", dateStr)
	return err == nil && t.Weekday() == time.Sunday
}

// IsMonthEnd 判断日期是否为当月最后一天（自动兼容 28/29/30/31 与闰年）。
func IsMonthEnd(dateStr string) bool {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return false
	}
	return t.AddDate(0, 0, 1).Day() == 1
}

// RunPeriodic 手动或自动生成周报/月报（从已有 data/daily/*.json 精选池中二次筛选）。
func RunPeriodic(ctx context.Context, cfg config.Config, opts PeriodicOptions) ([]model.PeriodReport, error) {
	loc := config.LoadLocation(cfg.Site.Timezone)
	anchorStr := opts.Date
	if anchorStr == "" {
		anchorStr = time.Now().In(loc).Format("2006-01-02")
	}
	anchor, err := time.Parse("2006-01-02", anchorStr)
	if err != nil {
		return nil, fmt.Errorf("无效日期格式 %q（应为 YYYY-MM-DD）: %w", anchorStr, err)
	}

	var kinds []string
	switch strings.ToLower(strings.TrimSpace(opts.Kind)) {
	case "weekly":
		kinds = []string{"weekly"}
	case "monthly":
		kinds = []string{"monthly"}
	case "both":
		kinds = []string{"weekly", "monthly"}
	default:
		return nil, fmt.Errorf("不支持的周期类型 %q（可选 weekly / monthly / both）", opts.Kind)
	}

	var reports []model.PeriodReport
	for _, kind := range kinds {
		rep, err := buildOnePeriod(ctx, cfg, kind, anchor, loc, opts)
		if err != nil {
			return reports, err
		}
		reports = append(reports, rep)
	}

	// 重新编译静态站与 Atom RSS，确保周报与月报立即可见
	if opts.SiteDir != "" {
		daysCount, searchCount, err := site.BuildStaticSite(opts.DataDir, opts.SiteDir, cfg)
		if err != nil {
			return reports, fmt.Errorf("重建静态站失败: %w", err)
		}
		if err := site.ValidateSite(opts.SiteDir); err != nil {
			return reports, fmt.Errorf("静态站校验失败: %w", err)
		}
		fmt.Fprintf(os.Stderr, "🌐 静态站与 Atom RSS 已同步更新周/月报存档（%d 期日报，%d 条全库检索）\n", daysCount, searchCount)
	}

	return reports, nil
}

func buildOnePeriod(
	ctx context.Context,
	cfg config.Config,
	kind string,
	anchor time.Time,
	loc *time.Location,
	opts PeriodicOptions,
) (model.PeriodReport, error) {
	var start, end time.Time
	var periodID, title, label string

	if kind == "weekly" {
		// 周一到周日（若手动在周中触发，则为本周周一至 anchor）
		offset := (int(anchor.Weekday()) + 6) % 7 // Monday=0 .. Sunday=6
		start = anchor.AddDate(0, 0, -offset)
		end = anchor
		isoYear, isoWeek := anchor.ISOWeek()
		periodID = fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
		title = fmt.Sprintf("%d 年第 %02d 周 AI 论文与行业周报", isoYear, isoWeek)
		label = "周报"
	} else {
		start = time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, time.UTC)
		end = anchor
		periodID = anchor.Format("2006-01")
		title = fmt.Sprintf("%d 年 %02d 月 AI 论文与行业月报", anchor.Year(), int(anchor.Month()))
		label = "月报"
	}

	startStr := start.Format("2006-01-02")
	endStr := end.Format("2006-01-02")

	digests, err := loadDailyDigestsInRange(opts.DataDir, startStr, endStr)
	if err != nil {
		return model.PeriodReport{}, err
	}
	if len(digests) == 0 {
		return model.PeriodReport{}, fmt.Errorf("在 %s ~ %s 范围内没有找到任何日报存档，无法生成%s", startStr, endStr, label)
	}

	sourceDays, paperPool, indPool := aggregateFromDigests(digests)
	fmt.Fprintf(os.Stderr, "🗓️  开始生成%s [%s]（覆盖 %d 天：%s ~ %s，历史精选池：论文 %d 篇 / 行业 %d 条）...\n",
		label, periodID, len(sourceDays), sourceDays[0], sourceDays[len(sourceDays)-1], len(paperPool), len(indPool))

	updateTime := time.Now().In(loc).Format("2006-01-02 15:04:05")
	report := llm.CuratePeriod(
		ctx, cfg, kind, periodID, title,
		sourceDays[0], sourceDays[len(sourceDays)-1],
		updateTime, sourceDays, paperPool, indPool, opts.SkipLLM,
	)

	savedPath, err := site.SavePeriodReport(opts.DataDir, report)
	if err != nil {
		return model.PeriodReport{}, fmt.Errorf("保存%s失败: %w", label, err)
	}
	fmt.Fprintf(os.Stderr, "💾 %s已归档: %s（策展模式: %s，精选论文 %d 篇 / 行业 %d 条）\n",
		label, savedPath, report.CuratedBy, len(report.TopPapers), len(report.TopIndustry))

	if opts.OutDir != "" {
		if err := os.MkdirAll(opts.OutDir, 0o755); err == nil {
			if htmlPreview, err := notify.RenderPeriodEmailHTML(cfg, report); err == nil {
				p := filepath.Join(opts.OutDir, fmt.Sprintf("%s-%s.html", kind, periodID))
				if os.WriteFile(p, []byte(htmlPreview), 0o644) == nil {
					fmt.Fprintf(os.Stderr, "✉️  %s HTML 邮件预览已生成: %s\n", label, p)
				}
			}
		}
	}

	if !opts.DryRun {
		notify.DispatchPeriod(ctx, cfg, report)
	}
	return report, nil
}

func loadDailyDigestsInRange(dataDir, startDate, endDate string) ([]model.DailyDigest, error) {
	files, err := filepath.Glob(filepath.Join(dataDir, "daily", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)

	var out []model.DailyDigest
	for _, f := range files {
		stem := strings.TrimSuffix(filepath.Base(f), ".json")
		if stem < startDate || stem > endDate {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var d model.DailyDigest
		if json.Unmarshal(raw, &d) == nil && d.Date != "" {
			out = append(out, d)
		}
	}
	return out, nil
}

// aggregateFromDigests 从多日精选日报中汇总去重论文与行业事件，按星级/共振排序并重新分配短 ID（WP01.. / WN01..）。
func aggregateFromDigests(digests []model.DailyDigest) ([]string, []model.PaperItem, []model.IndustryItem) {
	var days []string
	paperByKey := make(map[string]model.PaperItem)
	indByKey := make(map[string]model.IndustryItem)

	for _, d := range digests {
		days = append(days, d.Date)
		for _, p := range d.Papers {
			p.DigestDate = d.Date
			key := p.ArxivID
			if key == "" {
				key = p.PrimaryURL
			}
			if key == "" {
				key = strings.ToLower(p.Title)
			}
			if existing, ok := paperByKey[key]; ok {
				if p.Rating > existing.Rating || p.ResonanceCount > existing.ResonanceCount {
					paperByKey[key] = p
				}
			} else {
				paperByKey[key] = p
			}
		}

		for _, it := range d.IndustryItems {
			it.DigestDate = d.Date
			key := it.PrimaryURL
			if key == "" {
				key = strings.ToLower(it.Headline)
			}
			if existing, ok := indByKey[key]; ok {
				if it.ResonanceCount > existing.ResonanceCount {
					indByKey[key] = it
				}
			} else {
				indByKey[key] = it
			}
		}
	}

	papers := make([]model.PaperItem, 0, len(paperByKey))
	for _, p := range paperByKey {
		papers = append(papers, p)
	}
	sort.Slice(papers, func(i, j int) bool {
		if papers[i].IsMustRead != papers[j].IsMustRead {
			return papers[i].IsMustRead
		}
		if papers[i].Rating != papers[j].Rating {
			return papers[i].Rating > papers[j].Rating
		}
		if papers[i].ResonanceCount != papers[j].ResonanceCount {
			return papers[i].ResonanceCount > papers[j].ResonanceCount
		}
		return papers[i].DigestDate > papers[j].DigestDate
	})
	if len(papers) > 80 {
		papers = papers[:80]
	}
	for i := range papers {
		papers[i].ID = fmt.Sprintf("WP%02d", i+1)
	}

	inds := make([]model.IndustryItem, 0, len(indByKey))
	for _, it := range indByKey {
		inds = append(inds, it)
	}
	sort.Slice(inds, func(i, j int) bool {
		if inds[i].ResonanceCount != inds[j].ResonanceCount {
			return inds[i].ResonanceCount > inds[j].ResonanceCount
		}
		hasNoteI := inds[i].EditorNote != ""
		hasNoteJ := inds[j].EditorNote != ""
		if hasNoteI != hasNoteJ {
			return hasNoteI
		}
		return inds[i].DigestDate > inds[j].DigestDate
	})
	if len(inds) > 100 {
		inds = inds[:100]
	}
	for i := range inds {
		inds[i].ID = fmt.Sprintf("WN%02d", i+1)
	}

	return days, papers, inds
}
