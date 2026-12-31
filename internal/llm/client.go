package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"daily-digest/internal/config"
)

// Client OpenAI Chat Completions 兼容客户端。
type Client struct {
	baseURL     string
	apiKey      string
	model       string
	temperature float64
	httpClient  *http.Client
}

func NewClient(cfg config.LLMConfig) *Client {
	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &Client{
		baseURL:     strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:      strings.TrimSpace(cfg.APIKey),
		model:       strings.TrimSpace(cfg.Model),
		temperature: cfg.Temperature,
		httpClient:  &http.Client{Timeout: timeout},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	Temperature    float64         `json:"temperature,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// CompleteJSON 请求模型返回结构化 JSON；若端点不支持 response_format 则自动降级重试。
func (c *Client) CompleteJSON(ctx context.Context, systemPrompt, userPrompt string, dst any) error {
	content, err := c.call(ctx, systemPrompt, userPrompt, true)
	if err != nil && strings.Contains(err.Error(), "HTTP 400") {
		// 部分兼容模型/推理模型不支持 response_format=json_object，降级普通模式重试
		content, err = c.call(ctx, systemPrompt, userPrompt, false)
	}
	if err != nil {
		return err
	}
	cleaned := extractJSONObject(content)
	if err := json.Unmarshal([]byte(cleaned), dst); err != nil {
		return fmt.Errorf("解析大模型返回 JSON 失败: %w（原始内容前200字: %s）", err, truncateRunes(content, 200))
	}
	return nil
}

func (c *Client) call(ctx context.Context, systemPrompt, userPrompt string, useJSONMode bool) (string, error) {
	reqBody := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: c.temperature,
	}
	if useJSONMode {
		reqBody.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	endpoint := c.baseURL + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("LLM API 返回 HTTP %d: %s", resp.StatusCode, truncateRunes(string(raw), 300))
	}

	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("解析 LLM 响应包失败: %w", err)
	}
	if cr.Error != nil && cr.Error.Message != "" {
		return "", fmt.Errorf("LLM API 错误: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 || strings.TrimSpace(cr.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("LLM 返回空内容")
	}
	return cr.Choices[0].Message.Content, nil
}

var (
	reThinkTag  = regexp.MustCompile(`(?is)<think>[\s\S]*?</think>`)
	reCodeFence = regexp.MustCompile("(?is)```(?:json)?\\s*([\\s\\S]*?)```")
)

func extractJSONObject(raw string) string {
	s := reThinkTag.ReplaceAllString(raw, "")
	s = strings.TrimSpace(s)
	if m := reCodeFence.FindStringSubmatch(s); len(m) > 1 {
		s = strings.TrimSpace(m[1])
	}
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
