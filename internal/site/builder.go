package site

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

//go:embed assets/*
var embeddedAssets embed.FS

type manifestDay struct {
	Date           string `json:"date"`
	Weekday        string `json:"weekday"`
	UpdateTime     string `json:"update_time"`
	PaperOverview  string `json:"paper_overview"`
	IndustryTake   string `json:"industry_take"`
	PaperCount     int    `json:"paper_count"`
	IndustryCount  int    `json:"industry_count"`
	OKSources      int    `json:"ok_sources"`
	TotalSources   int    `json:"total_sources"`
}

type manifestPeriod struct {
	Kind             string `json:"kind"` // weekly | monthly
	PeriodID         string `json:"period_id"`
	Title            string `json:"title"`
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date"`
	DaysCovered      int    `json:"days_covered"`
	PaperCount       int    `json:"paper_count"`
	IndustryCount    int    `json:"industry_count"`
	ExecutiveSummary string `json:"executive_summary"`
}

type manifestPayload struct {
	GeneratedAt   string           `json:"generated_at"`
	TotalDays     int              `json:"total_days"`
	TotalPapers   int              `json:"total_papers"`
	TotalIndustry int              `json:"total_industry"`
	LatestDate    string           `json:"latest_date"`
	Days          []manifestDay    `json:"days"`
	Weekly        []manifestPeriod `json:"weekly"`
	Monthly       []manifestPeriod `json:"monthly"`
}

type searchItem struct {
	Track    string `json:"track"` // paper | industry | trend
	Date     string `json:"date"`
	ID       string `json:"id"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Source   string `json:"source"`
	URL      string `json:"url"`
}

type siteMeta struct {
	Title           string `json:"title"`
	Badge           string `json:"badge"`
	Subtitle        string `json:"subtitle"`
	AuthorName      string `json:"author_name"`
	AuthorURL       string `json:"author_url,omitempty"`
	AuthorIntro     string `json:"author_intro"`
	GoatCounterCode string `json:"goatcounter_code,omitempty"`
}

// SaveDailyDigest 将单日双轨账本写入 data/daily/YYYY-MM-DD.json。
func SaveDailyDigest(dataDir string, digest model.DailyDigest) (string, error) {
	dailyDir := filepath.Join(dataDir, "daily")
	if err := os.MkdirAll(dailyDir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dailyDir, digest.Date+".json")
	raw, err := json.MarshalIndent(digest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// SavePeriodReport 将周报或月报写入 data/weekly/<id>.json 或 data/monthly/<id>.json。
func SavePeriodReport(dataDir string, report model.PeriodReport) (string, error) {
	sub := "weekly"
	if report.Kind == "monthly" {
		sub = "monthly"
	}
	dir := filepath.Join(dataDir, sub)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dir, report.PeriodID+".json")
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// BuildStaticSite 扫描 data/daily/*.json 与 weekly/monthly/*.json，编译输出零构建静态站与 Atom 1.0 RSS。
func BuildStaticSite(dataDir, siteDir string, cfg config.Config) (int, int, error) {
	dailySrc := filepath.Join(dataDir, "daily")
	if err := os.MkdirAll(dailySrc, 0o755); err != nil {
		return 0, 0, err
	}
	siteDataDir := filepath.Join(siteDir, "data")
	siteDailyDir := filepath.Join(siteDataDir, "daily")
	siteWeeklyDir := filepath.Join(siteDataDir, "weekly")
	siteMonthlyDir := filepath.Join(siteDataDir, "monthly")
	siteFeedDir := filepath.Join(siteDir, "feed")
	for _, d := range []string{siteDir, siteDataDir, siteDailyDir, siteWeeklyDir, siteMonthlyDir, siteFeedDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return 0, 0, err
		}
	}

	// 复制内嵌的原生 HTML/CSS/JS 资源
	if err := writeEmbeddedAssets(siteDir); err != nil {
		return 0, 0, err
	}

	// 清理过期的 site/data/daily/*.json
	if oldFiles, err := filepath.Glob(filepath.Join(siteDailyDir, "*.json")); err == nil {
		for _, f := range oldFiles {
			_ = os.Remove(f)
		}
	}

	files, err := filepath.Glob(filepath.Join(dailySrc, "*.json"))
	if err != nil {
		return 0, 0, err
	}
	sort.Slice(files, func(i, j int) bool {
		return filepath.Base(files[i]) > filepath.Base(files[j])
	})

	var days []manifestDay
	var loaded []model.DailyDigest
	var searchEntries []searchItem
	totalPapers, totalIndustry := 0, 0

	for _, fpath := range files {
		raw, err := os.ReadFile(fpath)
		if err != nil {
			return 0, 0, err
		}
		var d model.DailyDigest
		if err := json.Unmarshal(raw, &d); err != nil {
			return 0, 0, fmt.Errorf("解析 %s 失败: %w", fpath, err)
		}
		loaded = append(loaded, d)
		if err := os.WriteFile(filepath.Join(siteDailyDir, d.Date+".json"), raw, 0o644); err != nil {
			return 0, 0, err
		}

		totalPapers += len(d.Papers)
		totalIndustry += len(d.IndustryItems)
		days = append(days, manifestDay{
			Date:          d.Date,
			Weekday:       d.Weekday,
			UpdateTime:    d.UpdateTime,
			PaperOverview: d.PaperOverview,
			IndustryTake:  d.IndustryTake,
			PaperCount:    len(d.Papers),
			IndustryCount: len(d.IndustryItems),
			OKSources:     d.OKSources,
			TotalSources:  d.TotalSources,
		})

		for _, p := range d.Papers {
			searchEntries = append(searchEntries, searchItem{
				Track:    "paper",
				Date:     d.Date,
				ID:       p.ID,
				Category: p.Direction,
				Title:    p.TitleZH + " " + p.Title,
				Summary:  p.Problem + " " + p.Method + " " + p.Takeaway,
				Source:   p.PrimarySource,
				URL:      p.PrimaryURL,
			})
		}
		for _, it := range d.IndustryItems {
			searchEntries = append(searchEntries, searchItem{
				Track:    "industry",
				Date:     d.Date,
				ID:       it.ID,
				Category: it.Category,
				Title:    it.Headline,
				Summary:  it.OneLiner + " " + it.EditorNote,
				Source:   it.PrimarySource,
				URL:      it.PrimaryURL,
			})
		}
		for idx, tr := range d.IndustryInsights {
			searchEntries = append(searchEntries, searchItem{
				Track:    "industry",
				Date:     d.Date,
				ID:       fmt.Sprintf("INS-%d", idx+1),
				Category: "趋势判断",
				Title:    tr.Title,
				Summary:  tr.Body,
				Source:   cfg.Site.AuthorName,
				URL:      "#/" + d.Date,
			})
		}
	}

	weeklyManifest, weeklyReports, err := copyPeriodReports(filepath.Join(dataDir, "weekly"), siteWeeklyDir, "weekly")
	if err != nil {
		return 0, 0, err
	}
	monthlyManifest, monthlyReports, err := copyPeriodReports(filepath.Join(dataDir, "monthly"), siteMonthlyDir, "monthly")
	if err != nil {
		return 0, 0, err
	}
	for _, rep := range append(weeklyReports, monthlyReports...) {
		tag := "周报复盘"
		if rep.Kind == "monthly" {
			tag = "月报复盘"
		}
		for idx, tr := range rep.MacroTrends {
			searchEntries = append(searchEntries, searchItem{
				Track:    "industry",
				Date:     rep.PeriodID,
				ID:       fmt.Sprintf("%s-TR%d", rep.PeriodID, idx+1),
				Category: tag,
				Title:    tr.Title,
				Summary:  tr.Body,
				Source:   rep.Title,
				URL:      "#/periodic/" + rep.Kind + "/" + rep.PeriodID,
			})
		}
	}

	beijing := config.LoadLocation(cfg.Site.Timezone)
	latest := ""
	if len(days) > 0 {
		latest = days[0].Date
	}
	manifest := manifestPayload{
		GeneratedAt:   time.Now().In(beijing).Format("2006-01-02 15:04:05"),
		TotalDays:     len(days),
		TotalPapers:   totalPapers,
		TotalIndustry: totalIndustry,
		LatestDate:    latest,
		Days:          days,
		Weekly:        weeklyManifest,
		Monthly:       monthlyManifest,
	}
	meta := siteMeta{
		Title:           cfg.Site.Title,
		Badge:           cfg.Site.Badge,
		Subtitle:        cfg.Site.Subtitle,
		AuthorName:      cfg.Site.AuthorName,
		AuthorURL:       cfg.Site.AuthorURL,
		AuthorIntro:     cfg.Site.AuthorIntro,
		GoatCounterCode: cfg.Site.GoatCounterCode,
	}

	if err := writeJSON(filepath.Join(siteDataDir, "site_meta.json"), meta, true); err != nil {
		return 0, 0, err
	}
	if err := writeJSON(filepath.Join(siteDataDir, "manifest.json"), manifest, true); err != nil {
		return 0, 0, err
	}
	if err := writeJSON(filepath.Join(siteDataDir, "search.json"), map[string]any{"items": searchEntries}, false); err != nil {
		return 0, 0, err
	}
	atomXML := buildAtomFeed(loaded, append(monthlyReports, weeklyReports...), cfg)
	if err := os.WriteFile(filepath.Join(siteFeedDir, "atom.xml"), []byte(atomXML), 0o644); err != nil {
		return 0, 0, err
	}
	_ = os.WriteFile(filepath.Join(siteDir, ".nojekyll"), nil, 0o644)

	return len(days), len(searchEntries), nil
}

func copyPeriodReports(srcDir, dstDir, kind string) ([]manifestPeriod, []model.PeriodReport, error) {
	if oldFiles, err := filepath.Glob(filepath.Join(dstDir, "*.json")); err == nil {
		for _, f := range oldFiles {
			_ = os.Remove(f)
		}
	}
	files, err := filepath.Glob(filepath.Join(srcDir, "*.json"))
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		return filepath.Base(files[i]) > filepath.Base(files[j])
	})

	var manifests []manifestPeriod
	var reports []model.PeriodReport
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		var rep model.PeriodReport
		if err := json.Unmarshal(raw, &rep); err != nil {
			return nil, nil, fmt.Errorf("解析周期报告 %s 失败: %w", f, err)
		}
		if rep.PeriodID == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dstDir, rep.PeriodID+".json"), raw, 0o644); err != nil {
			return nil, nil, err
		}
		reports = append(reports, rep)
		manifests = append(manifests, manifestPeriod{
			Kind:             kind,
			PeriodID:         rep.PeriodID,
			Title:            rep.Title,
			StartDate:        rep.StartDate,
			EndDate:          rep.EndDate,
			DaysCovered:      rep.Stats.DaysCovered,
			PaperCount:       len(rep.TopPapers),
			IndustryCount:    len(rep.TopIndustry),
			ExecutiveSummary: rep.ExecutiveSummary,
		})
	}
	return manifests, reports, nil
}

func writeEmbeddedAssets(siteDir string) error {
	entries, err := fs.ReadDir(embeddedAssets, "assets")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := embeddedAssets.ReadFile("assets/" + entry.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(siteDir, entry.Name()), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func writeJSON(path string, v any, indent bool) error {
	var raw []byte
	var err error
	if indent {
		raw, err = json.MarshalIndent(v, "", "  ")
	} else {
		raw, err = json.Marshal(v)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func buildAtomFeed(days []model.DailyDigest, periods []model.PeriodReport, cfg config.Config) string {
	baseURL := strings.TrimRight(cfg.Site.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://example.com/daily-digest"
	}
	feedURL := baseURL + "/feed/atom.xml"
	updated := time.Now().UTC().Format(time.RFC3339)

	var entries []string
	// 优先把最新的周报/月报加入 RSS Feed
	for i, rep := range periods {
		if i >= 8 {
			break
		}
		entryURL := fmt.Sprintf("%s/#/periodic/%s/%s", baseURL, rep.Kind, rep.PeriodID)
		var htmlParts []string
		if rep.ExecutiveSummary != "" {
			htmlParts = append(htmlParts, "<p><strong>🗓️ 周期复盘总评：</strong>"+html.EscapeString(rep.ExecutiveSummary)+"</p>")
		}
		if len(rep.MacroTrends) > 0 {
			htmlParts = append(htmlParts, "<h3>🔭 宏观趋势复盘</h3><ul>")
			for _, tr := range rep.MacroTrends {
				htmlParts = append(htmlParts, fmt.Sprintf("<li><strong>%s</strong>：%s</li>", html.EscapeString(tr.Title), html.EscapeString(tr.Body)))
			}
			htmlParts = append(htmlParts, "</ul>")
		}
		endDate := rep.EndDate
		if endDate == "" {
			endDate = time.Now().UTC().Format("2006-01-02")
		}
		entries = append(entries, fmt.Sprintf(`  <entry>
    <title>%s</title>
    <link href="%s" rel="alternate" type="text/html"/>
    <id>%s</id>
    <updated>%sT02:00:00Z</updated>
    <content type="html">%s</content>
  </entry>`,
			html.EscapeString(rep.Title),
			html.EscapeString(entryURL),
			html.EscapeString(entryURL),
			endDate,
			html.EscapeString(strings.Join(htmlParts, "")),
		))
	}
	limit := len(days)
	if limit > 20 {
		limit = 20
	}
	for _, d := range days[:limit] {
		entryURL := fmt.Sprintf("%s/#/%s", baseURL, d.Date)
		var htmlParts []string
		if d.PaperOverview != "" {
			htmlParts = append(htmlParts, "<p><strong>📚 今日论文主线：</strong>"+html.EscapeString(d.PaperOverview)+"</p>")
		}
		if len(d.PaperMustReads) > 0 {
			htmlParts = append(htmlParts, "<h3>🌟 今日必读论文</h3><ul>")
			for _, p := range d.PaperMustReads {
				htmlParts = append(htmlParts, fmt.Sprintf(`<li><a href="%s"><strong>[%s] %s</strong></a> — %s</li>`,
					html.EscapeString(p.PrimaryURL), html.EscapeString(p.Direction), html.EscapeString(p.TitleZH), html.EscapeString(p.Method)))
			}
			htmlParts = append(htmlParts, "</ul>")
		}
		if d.IndustryTake != "" {
			htmlParts = append(htmlParts, "<p><strong>⚡ 今日行业主线：</strong>"+html.EscapeString(d.IndustryTake)+"</p>")
		}
		if len(d.IndustryTopPicks) > 0 {
			htmlParts = append(htmlParts, "<h3>🏆 今日行业重磅</h3><ul>")
			for _, it := range d.IndustryTopPicks {
				htmlParts = append(htmlParts, fmt.Sprintf(`<li><a href="%s"><strong>[%s] %s</strong></a> — %s</li>`,
					html.EscapeString(it.PrimaryURL), html.EscapeString(it.Category), html.EscapeString(it.Headline), html.EscapeString(it.OneLiner)))
			}
			htmlParts = append(htmlParts, "</ul>")
		}
		entryTitle := fmt.Sprintf("%s · %s %s", cfg.Site.Title, d.Date, d.Weekday)
		entries = append(entries, fmt.Sprintf(`  <entry>
    <title>%s</title>
    <link href="%s" rel="alternate" type="text/html"/>
    <id>%s</id>
    <updated>%sT01:00:00Z</updated>
    <content type="html">%s</content>
  </entry>`,
			html.EscapeString(entryTitle),
			html.EscapeString(entryURL),
			html.EscapeString(entryURL),
			d.Date,
			html.EscapeString(strings.Join(htmlParts, "")),
		))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>%s</title>
  <subtitle>%s</subtitle>
  <link href="%s" rel="self" type="application/atom+xml"/>
  <link href="%s/" rel="alternate" type="text/html"/>
  <id>%s/</id>
  <updated>%s</updated>
  <author><name>%s</name></author>
%s
</feed>
`,
		html.EscapeString(cfg.Site.Title),
		html.EscapeString(cfg.Site.Subtitle),
		html.EscapeString(feedURL),
		html.EscapeString(baseURL),
		html.EscapeString(baseURL),
		updated,
		html.EscapeString(cfg.Site.AuthorName),
		strings.Join(entries, "\n"),
	)
}
