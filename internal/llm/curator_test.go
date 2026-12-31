package llm

import (
	"testing"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

func TestExtractJSONObject_StripsThinkAndCodeFence(t *testing.T) {
	raw := "<think>some reasoning {ignored}</think>\n```json\n{\"ok\": true, \"count\": 2}\n```"
	got := extractJSONObject(raw)
	if got != `{"ok": true, "count": 2}` {
		t.Fatalf("extractJSONObject() = %q", got)
	}
}

func TestApplyPaperBackfill_AntiHallucinationAndHierarchyMapping(t *testing.T) {
	topics := []config.PaperTopic{
		{Label: "伪造检测与水印溯源", Parent: "伪造检测与安全", Keywords: []string{"deepfake"}},
		{Label: "自进化与自我改进", Parent: "自进化与后训练", Keywords: []string{"self-evolving"}},
	}
	parents, _, subToParent := buildHierarchy(topics)

	candidates := []model.Candidate{
		{
			ID:                "P001",
			Title:             "Deepfake Detection Paper",
			Summary:           "A paper on deepfake forensics.",
			PrimaryURL:        "https://arxiv.org/abs/2612.00001",
			PrimarySource:     "arXiv cs.CV",
			CodeURL:           "https://github.com/org/deepfake-det",
			SuggestedCategory: "伪造检测与水印溯源",
			ResonanceCount:    2,
		},
	}

	cur := rawPaperCurated{
		PaperOverview: "主线概述",
		MustReadIDs:   []string{"P001", "P999"}, // P999 幻觉 ID 必须被过滤
		PaperTrends: []model.TrendInsight{
			{Title: "趋势一", Body: "内容", EvidenceIDs: []string{"P001", "P888"}},
		},
		Papers: []struct {
			ID           string `json:"id"`
			Direction    string `json:"direction"`
			SubDirection string `json:"sub_direction"`
			TitleZH      string `json:"title_zh"`
			Problem      string `json:"problem"`
			Method       string `json:"method"`
			KeyResult    string `json:"key_result"`
			Takeaway     string `json:"takeaway"`
			Rating       int    `json:"rating"`
		}{
			// 模型误把二级方向写进 direction，应该自动归并到一级主域
			{ID: "P001", Direction: "伪造检测与水印溯源", TitleZH: "深度伪造检测论文", Rating: 5},
			// 幻觉 ID 必须被丢弃
			{ID: "P999", Direction: "伪造检测与安全", TitleZH: "编造论文", Rating: 5},
		},
	}

	var digest model.DailyDigest
	applyPaperBackfill(&digest, candidates, cur, parents, subToParent)

	if len(digest.Papers) != 1 {
		t.Fatalf("expected 1 valid paper after anti-hallucination filter, got %d", len(digest.Papers))
	}
	p := digest.Papers[0]
	if p.Direction != "伪造检测与安全" || p.SubDirection != "伪造检测与水印溯源" {
		t.Fatalf("unexpected hierarchy mapping: dir=%q sub=%q", p.Direction, p.SubDirection)
	}
	if p.PrimaryURL != "https://arxiv.org/abs/2612.00001" || p.CodeURL != "https://github.com/org/deepfake-det" {
		t.Fatalf("expected URLs backfilled from candidate, got url=%q code=%q", p.PrimaryURL, p.CodeURL)
	}
	if len(digest.PaperTrends) != 1 || len(digest.PaperTrends[0].EvidenceIDs) != 1 || digest.PaperTrends[0].EvidenceIDs[0] != "P001" {
		t.Fatalf("expected hallucinated evidence ID stripped, got %+v", digest.PaperTrends)
	}
}
