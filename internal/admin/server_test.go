package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminServer_AuthAndConfig(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"site":{"title":"Test Digest"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(Options{
		Token:      "super-secret-token",
		ConfigPath: cfgPath,
		DataDir:    filepath.Join(tmp, "data"),
		SiteDir:    filepath.Join(tmp, "site"),
		OutDir:     filepath.Join(tmp, "out"),
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	h := srv.Handler()

	// 1. 未带 Token 访问 /api/status 必须返回 401
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. 错误 Token 登录返回 401
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"token":"wrong"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", rec.Code)
	}

	// 3. 正确 Token 登录成功并可读取状态与配置
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"token":"super-secret-token"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Authorization", "Bearer super-secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 get config, got %d", rec.Code)
	}
	var cfgResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &cfgResp); err != nil || cfgResp["raw"] == "" {
		t.Fatalf("unexpected config response: %s", rec.Body.String())
	}
}
