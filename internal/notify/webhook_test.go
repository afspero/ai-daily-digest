package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

func TestBuildDigestMarkdown_RespectsMaxChars(t *testing.T) {
	cfg := config.Default()
	digest := model.DailyDigest{
		Date:          "2026-12-31",
		Weekday:       "周四",
		PaperOverview: strings.Repeat("这是一段很长的论文主线描述。", 60),
		IndustryTake:  strings.Repeat("这是一段很长的行业主线描述。", 60),
		OKSources:     56,
		TotalSources:  56,
	}
	md := buildDigestMarkdown(cfg, digest, 200)
	if len([]rune(md)) > 210 {
		t.Fatalf("expected markdown truncated near 200 runes, got %d", len([]rune(md)))
	}
}

func TestPostJSON_DetectsBusinessErrorCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"errcode": 310000, "errmsg": "sign not match"}`))
	}))
	defer srv.Close()

	if err := postJSON(context.Background(), srv.URL, map[string]string{"msg": "hi"}); err == nil {
		t.Fatalf("expected business error for non-zero errcode")
	}
}
