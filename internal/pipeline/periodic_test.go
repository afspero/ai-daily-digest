package pipeline

import (
	"context"
	"path/filepath"
	"testing"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
	"daily-digest/internal/site"
)

func TestDateTriggers_SundayAndMonthEnd(t *testing.T) {
	if !IsSunday("2026-12-27") {
		t.Errorf("2026-12-27 should be Sunday")
	}
	if IsSunday("2026-12-31") {
		t.Errorf("2026-12-31 is Thursday, not Sunday")
	}
	for _, end := range []string{"2026-12-31", "2026-02-28", "2024-02-29", "2026-04-30"} {
		if !IsMonthEnd(end) {
			t.Errorf("%s should be month end", end)
		}
	}
	for _, mid := range []string{"2026-12-30", "2024-02-28", "2026-03-01"} {
		if IsMonthEnd(mid) {
			t.Errorf("%s should NOT be month end", mid)
		}
	}
}

func TestRunPeriodic_EndToEndFallback(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	siteDir := filepath.Join(tmp, "site")
	outDir := filepath.Join(tmp, "out")

	d1 := model.DailyDigest{
		SchemaVersion: "2.0",
		Date:          "2026-12-29",
		Weekday:       "周二",
		Papers: []model.PaperItem{
			{ID: "P001", Direction: "自进化与后训练", SubDirection: "自进化与自我改进", Title: "RSI Paper A", TitleZH: "自进化论文 A", ArxivID: "2612.00010", PrimaryURL: "https://arxiv.org/abs/2612.00010", Rating: 5, IsMustRead: true},
		},
		IndustryItems: []model.IndustryItem{
			{ID: "N001", Category: "产品发布", Headline: "新模型发布", PrimaryURL: "https://example.com/news1", PrimarySource: "量子位", ResonanceCount: 3},
		},
	}
	d2 := model.DailyDigest{
		SchemaVersion: "2.0",
		Date:          "2026-12-31",
		Weekday:       "周四",
		Papers: []model.PaperItem{
			// 重复 arXiv ID 应自动去重
			{ID: "P001", Direction: "自进化与后训练", Title: "RSI Paper A", TitleZH: "自进化论文 A", ArxivID: "2612.00010", PrimaryURL: "https://arxiv.org/abs/2612.00010", Rating: 4},
			{ID: "P002", Direction: "伪造检测与安全", SubDirection: "伪造检测与水印溯源", Title: "Deepfake Paper B", TitleZH: "伪造检测论文 B", ArxivID: "2612.00020", PrimaryURL: "https://arxiv.org/abs/2612.00020", Rating: 5},
		},
		IndustryItems: []model.IndustryItem{
			{ID: "N002", Category: "开源工具", Headline: "开源框架 2.0", PrimaryURL: "https://github.com/example/repo", PrimarySource: "GitHub Trending", ResonanceCount: 2},
		},
	}
	if _, err := site.SaveDailyDigest(dataDir, d1); err != nil {
		t.Fatal(err)
	}
	if _, err := site.SaveDailyDigest(dataDir, d2); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	reports, err := RunPeriodic(context.Background(), cfg, PeriodicOptions{
		Kind:    "both",
		Date:    "2026-12-31",
		DataDir: dataDir,
		SiteDir: siteDir,
		OutDir:  outDir,
		SkipLLM: true,
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("RunPeriodic failed: %v", err)
	}
	if len(reports) != 2 {
		t.Fatalf("expected 2 reports (weekly + monthly), got %d", len(reports))
	}
	for _, rep := range reports {
		if rep.Stats.DaysCovered != 2 {
			t.Errorf("%s expected 2 days covered, got %d", rep.Kind, rep.Stats.DaysCovered)
		}
		if len(rep.TopPapers) != 2 {
			t.Errorf("%s expected 2 deduplicated papers, got %d", rep.Kind, len(rep.TopPapers))
		}
		if len(rep.TopIndustry) != 2 {
			t.Errorf("%s expected 2 industry items, got %d", rep.Kind, len(rep.TopIndustry))
		}
	}
}
