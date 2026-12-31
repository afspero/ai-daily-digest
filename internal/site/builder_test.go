package site_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/dedup"
	"daily-digest/internal/llm"
	"daily-digest/internal/model"
	"daily-digest/internal/notify"
	"daily-digest/internal/site"
)

func TestEndToEndPipeline_BuildValidateAndEmailRender(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	siteDir := filepath.Join(tmp, "site")

	cfg := config.Default()
	cfg.Focus.PaperTopics = []config.PaperTopic{
		{Label: "伪造检测与安全", Keywords: []string{"deepfake", "forgery"}},
		{Label: "自进化与自我改进", Keywords: []string{"self-evolving"}},
	}
	cfg.Focus.IndustryTopics = []string{"Agent", "开源"}

	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	up := 88
	papers, pStats := dedup.ClusterAndRankPapers([]model.RawEntry{
		{
			Track:      "paper",
			Title:      "Robust Deepfake Forgery Detection with Multimodal Reasoning",
			URL:        "https://huggingface.co/papers/2612.99999",
			Date:       now.Format(time.RFC3339),
			Summary:    "A unified forgery detection method across images and videos.",
			ArxivID:    "2612.99999",
			Heat:       &up,
			HeatUnit:   "upvotes",
			Rank:       1,
			SourceID:   "hf-papers",
			SourceName: "HF Daily Papers",
			Tier:       "papers",
		},
	}, cfg.Focus.PaperTopics, nil, now)

	ind, iStats := dedup.ClusterAndRankIndustry([]model.RawEntry{
		{
			Track:      "industry",
			Title:      "开源 Agent 框架发布 2.0 版本",
			URL:        "https://github.com/example/agent-framework",
			Date:       now.Format(time.RFC3339),
			Summary:    "支持多工具编排与推理加速。",
			Rank:       1,
			SourceID:   "hot-github",
			SourceName: "GitHub Trending",
			Tier:       "opensource",
		},
	}, cfg.Focus.IndustryTopics, nil, now)

	bundle := model.CandidatesBundle{
		SchemaVersion: "2.0",
		Date:          "2026-12-31",
		UpdateTime:    "2026-12-31 08:30:00",
		PaperStats:    pStats,
		IndustryStats: iStats,
		OKSources:     2,
		TotalSources:  2,
		Papers:        papers,
		Industry:      ind,
	}

	digest := llm.Curate(context.Background(), cfg, bundle, true)
	if digest.CuratedBy != "rule-fallback" {
		t.Fatalf("expected rule-fallback, got %s", digest.CuratedBy)
	}
	if _, err := site.SaveDailyDigest(dataDir, digest); err != nil {
		t.Fatalf("SaveDailyDigest failed: %v", err)
	}
	days, items, err := site.BuildStaticSite(dataDir, siteDir, cfg)
	if err != nil {
		t.Fatalf("BuildStaticSite failed: %v", err)
	}
	if days != 1 || items < 2 {
		t.Fatalf("unexpected build counts: days=%d items=%d", days, items)
	}
	if err := site.ValidateSite(siteDir); err != nil {
		t.Fatalf("ValidateSite failed: %v", err)
	}

	htmlBody, err := notify.RenderEmailHTML(cfg, digest)
	if err != nil {
		t.Fatalf("RenderEmailHTML failed: %v", err)
	}
	if !strings.Contains(htmlBody, "Robust Deepfake Forgery Detection") || !strings.Contains(htmlBody, "开源 Agent 框架发布 2.0 版本") {
		t.Fatalf("rendered email HTML missing expected content")
	}

	atomBytes, err := os.ReadFile(filepath.Join(siteDir, "feed", "atom.xml"))
	if err != nil || !strings.Contains(string(atomBytes), "2026-12-31") {
		t.Fatalf("atom.xml invalid or missing date")
	}
}

func TestNewViewerHandler_OnlinePresence(t *testing.T) {
	tmp := t.TempDir()
	h := site.NewViewerHandler(tmp)

	check := func(sid string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/online?sid="+sid, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var payload struct {
			Online int `json:"online"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if payload.Online != want {
			t.Fatalf("sid=%s: expected online=%d, got %d", sid, want, payload.Online)
		}
	}

	check("session-a", 1)
	check("session-a", 1)
	check("session-b", 2)
}
