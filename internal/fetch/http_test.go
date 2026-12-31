package fetch

import (
	"context"
	"testing"
)

func TestNormalizeURL_StripsTrackingParams(t *testing.T) {
	raw := "https://Example.COM/article/123/?utm_source=x&spm=abc&id=42&ref=nav#top"
	got := NormalizeURL(raw, "")
	want := "https://example.com/article/123?id=42"
	if got != want {
		t.Fatalf("NormalizeURL() = %q, want %q", got, want)
	}
}

func TestExtractArxivIDAndGitHubURL(t *testing.T) {
	if id := ExtractArxivID("https://arxiv.org/abs/2612.46397v2"); id != "2612.46397" {
		t.Fatalf("ExtractArxivID() = %q, want 2612.46397", id)
	}
	if id := ExtractArxivID("https://huggingface.co/papers/2612.12345"); id != "2612.12345" {
		t.Fatalf("ExtractArxivID(hf) = %q, want 2612.12345", id)
	}
	text := "Code is available at https://github.com/modelscope/twinkle. Enjoy!"
	if repo := ExtractGitHubURL(text); repo != "https://github.com/modelscope/twinkle" {
		t.Fatalf("ExtractGitHubURL() = %q", repo)
	}
}

func TestCleanSummary_RemovesButtonNoise(t *testing.T) {
	raw := "<p>这是一条关于大模型推理加速的摘要。[查看原文] >>></p>"
	got := CleanSummary(raw, 100)
	if got != "这是一条关于大模型推理加速的摘要。" {
		t.Fatalf("CleanSummary() = %q", got)
	}
}

func TestAssertPublicURL_BlocksLoopbackAndPrivateIPs(t *testing.T) {
	ctx := context.Background()
	for _, u := range []string{
		"http://localhost:8080/secret",
		"http://127.0.0.1/admin",
		"http://192.168.1.1/router",
		"file:///etc/passwd",
	} {
		if err := assertPublicURL(ctx, u); err == nil {
			t.Errorf("expected SSRF error for %s, got nil", u)
		}
	}
}
