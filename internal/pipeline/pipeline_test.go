package pipeline

import (
	"testing"

	"daily-digest/internal/config"
)

func TestPruneSources_RemovesOnlyFailedEntries(t *testing.T) {
	cfg := config.Config{
		Sources: config.SourcesConfig{
			EnabledGroups:   []string{"hf-papers", "arxiv-papers", "builders-x", "builders-podcasts"},
			ArxivCategories: []string{"cs.AI", "cs.CV"},
			ArxivQueries: []config.ArxivQueryConfig{
				{Name: "Q1", Query: "a"},
				{Name: "Q2", Query: "b"},
			},
			CustomRSS: []config.RSSFeedConfig{
				{ID: "rss-ok", Title: "OK"},
				{ID: "rss-bad", Title: "Bad"},
			},
		},
	}

	okByID := map[string]bool{
		"builders-x":      true,
		"arxiv-cat-cs-ai": true,
		"arxiv-query-1":   true,
		"rss-ok":          true,
	}

	pruneSources(&cfg, okByID)

	if len(cfg.Sources.CustomRSS) != 1 || cfg.Sources.CustomRSS[0].ID != "rss-ok" {
		t.Fatalf("unexpected CustomRSS after prune: %+v", cfg.Sources.CustomRSS)
	}
	if len(cfg.Sources.ArxivCategories) != 1 || cfg.Sources.ArxivCategories[0] != "cs.AI" {
		t.Fatalf("unexpected ArxivCategories after prune: %+v", cfg.Sources.ArxivCategories)
	}
	if len(cfg.Sources.ArxivQueries) != 1 || cfg.Sources.ArxivQueries[0].Name != "Q1" {
		t.Fatalf("unexpected ArxivQueries after prune: %+v", cfg.Sources.ArxivQueries)
	}
	if len(cfg.Sources.EnabledGroups) != 2 {
		t.Fatalf("expected hf-papers & builders-podcasts pruned, got %+v", cfg.Sources.EnabledGroups)
	}
}
