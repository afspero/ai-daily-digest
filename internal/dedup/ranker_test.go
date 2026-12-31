package dedup

import (
	"testing"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

func TestClusterAndRankPapers_MergesByArxivID(t *testing.T) {
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	upvotes := 120
	raw := []model.RawEntry{
		{
			Track:      "paper",
			Title:      "Self-Evolving Agents via Recursive Post-Training",
			URL:        "https://huggingface.co/papers/2612.12345",
			Date:       now.Add(-4 * time.Hour).Format(time.RFC3339),
			Summary:    "Short HF summary.",
			ArxivID:    "2612.12345",
			Heat:       &upvotes,
			HeatUnit:   "upvotes",
			Rank:       1,
			SourceID:   "hf-papers",
			SourceName: "HF Daily Papers",
			Tier:       "papers",
		},
		{
			Track:      "paper",
			Title:      "Self-Evolving Agents via Recursive Post-Training",
			URL:        "https://arxiv.org/abs/2612.12345",
			Date:       now.Add(-5 * time.Hour).Format(time.RFC3339),
			Summary:    "Much longer arXiv abstract explaining self-evolving GRPO reinforcement learning and deepfake evaluation.",
			Authors:    []string{"Alice", "Bob"},
			ArxivID:    "2612.12345",
			CodeURL:    "https://github.com/example/self-evolving-agent",
			Rank:       3,
			SourceID:   "arxiv-cat-cs-ai",
			SourceName: "arXiv cs.AI",
			Tier:       "papers",
		},
	}

	topics := []config.PaperTopic{
		{Label: "自进化与自我改进", Keywords: []string{"self-evolving", "recursive"}},
		{Label: "RL与后训练", Keywords: []string{"post-training", "grpo", "reinforcement learning"}},
	}

	got, stats := ClusterAndRankPapers(raw, topics, nil, now)
	if len(got) != 1 {
		t.Fatalf("expected 1 merged paper cluster, got %d", len(got))
	}
	if stats.MultiSourceClusters != 1 {
		t.Fatalf("expected 1 multi-source cluster, got %d", stats.MultiSourceClusters)
	}
	p := got[0]
	if p.ID != "P001" {
		t.Errorf("expected ID P001, got %s", p.ID)
	}
	if p.ResonanceCount != 2 {
		t.Errorf("expected resonance 2, got %d", p.ResonanceCount)
	}
	if p.CodeURL == "" {
		t.Errorf("expected CodeURL preserved from arXiv entry")
	}
	if p.HeatBadge != "120 upvotes" {
		t.Errorf("expected HeatBadge '120 upvotes', got %q", p.HeatBadge)
	}
	if len(p.Authors) != 2 {
		t.Errorf("expected 2 authors merged, got %v", p.Authors)
	}
}

func TestClusterAndRankIndustry_UnionFindDedup(t *testing.T) {
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	raw := []model.RawEntry{
		{
			Track:      "industry",
			Title:      "DeepSeek 正式发布全新开源推理大模型 DeepSeek-R3 支持长链路 Agent",
			URL:        "https://a.example.com/1",
			Date:       now.Add(-2 * time.Hour).Format(time.RFC3339),
			Summary:    "支持强化学习后训练与开源权重发布。",
			Rank:       1,
			SourceID:   "ainav-liangziwei",
			SourceName: "量子位",
			Tier:       "media",
		},
		{
			Track:      "industry",
			Title:      "重磅！DeepSeek 正式发布全新开源推理大模型 DeepSeek-R3 支持长链路 Agent 工具",
			URL:        "https://b.example.com/2",
			Date:       now.Add(-1 * time.Hour).Format(time.RFC3339),
			Summary:    "完整技术报告公开，推理成本降低 50%。",
			Rank:       2,
			SourceID:   "ainav-jiqizhixing",
			SourceName: "机器之心",
			Tier:       "media",
		},
		{
			Track:      "industry",
			Title:      "限时特惠：买算力送抽奖优惠券",
			URL:        "https://ad.example.com/3",
			Date:       now.Format(time.RFC3339),
			Summary:    "广告推广活动。",
			Rank:       3,
			SourceID:   "ainav-36kr",
			SourceName: "36氪",
			Tier:       "media",
		},
	}

	got, stats := ClusterAndRankIndustry(raw, []string{"Agent", "开源", "强化学习"}, []string{"抽奖", "优惠券", "限时特惠"}, now)
	if stats.BlockedFiltered != 1 {
		t.Fatalf("expected 1 blocked item, got %d", stats.BlockedFiltered)
	}
	if len(got) != 1 {
		t.Fatalf("expected 2 similar articles merged into 1, got %d", len(got))
	}
	if got[0].ResonanceCount != 2 {
		t.Errorf("expected resonance_count 2, got %d", got[0].ResonanceCount)
	}
	if got[0].ID != "N001" {
		t.Errorf("expected ID N001, got %s", got[0].ID)
	}
}
