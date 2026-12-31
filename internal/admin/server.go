package admin

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/pipeline"
	"daily-digest/internal/site"
)

//go:embed assets/index.html
var adminHTML []byte

// Options 控制端服务器启动参数（与展示端完全隔离运行）。
type Options struct {
	Addr       string
	Token      string
	ConfigPath string
	DataDir    string
	SiteDir    string
	OutDir     string
	CachePath  string
	PublicURL  string
}

// Server 提供带 Token 鉴权、单任务互斥与实时日志捕获的私有控制端 HTTP 服务。
type Server struct {
	opts Options

	mu             sync.Mutex
	running        bool
	currentJob     string
	lastJob        string
	lastFinishedAt string
	lastError      string
	logs           []string
}

// NewServer 创建控制端实例。
func NewServer(opts Options) (*Server, error) {
	if strings.TrimSpace(opts.Token) == "" {
		return nil, fmt.Errorf("未配置控制端密码（请在 .env 设置 ADMIN_TOKEN 或通过 --token 传入）")
	}
	if opts.ConfigPath == "" {
		opts.ConfigPath = "config.json"
	}
	if opts.DataDir == "" {
		opts.DataDir = "data"
	}
	if opts.SiteDir == "" {
		opts.SiteDir = "site"
	}
	if opts.OutDir == "" {
		opts.OutDir = "out"
	}
	if opts.CachePath == "" {
		opts.CachePath = filepath.Join("cache", "sources-cache.json")
	}
	return &Server{opts: opts}, nil
}

// Handler 返回注册好路由与鉴权中间件的 http.Handler，便于独立运行或单元测试。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/status", s.requireAuth(s.handleStatus))
	mux.HandleFunc("/api/config", s.requireAuth(s.handleConfig))
	mux.HandleFunc("/api/jobs/run", s.requireAuth(s.handleRunDaily))
	mux.HandleFunc("/api/jobs/periodic", s.requireAuth(s.handleRunPeriodic))
	mux.HandleFunc("/api/jobs/probe", s.requireAuth(s.handleProbe))
	mux.HandleFunc("/api/jobs/build", s.requireAuth(s.handleBuild))
	return mux
}

func (s *Server) ListenAndServe() error {
	addr := s.opts.Addr
	if addr == "" {
		addr = "127.0.0.1:9090"
	}
	return http.ListenAndServe(addr, s.Handler())
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(adminHTML)
}

func (s *Server) checkToken(candidate string) bool {
	a := []byte(strings.TrimSpace(candidate))
	b := []byte(strings.TrimSpace(s.opts.Token))
	if len(a) != len(b) || len(b) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		tok := strings.TrimPrefix(auth, "Bearer ")
		if !s.checkToken(tok) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "未授权或 ADMIN_TOKEN 错误"})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST"})
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效 JSON"})
		return
	}
	if !s.checkToken(body.Token) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "ADMIN_TOKEN 不正确"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	logsCopy := append([]string(nil), s.logs...)
	resp := map[string]any{
		"running":          s.running,
		"current_job":      s.currentJob,
		"last_job":         s.lastJob,
		"last_finished_at": s.lastFinishedAt,
		"last_error":       s.lastError,
		"logs":             logsCopy,
		"daily_count":      countJSONFiles(filepath.Join(s.opts.DataDir, "daily")),
		"weekly_count":     countJSONFiles(filepath.Join(s.opts.DataDir, "weekly")),
		"monthly_count":    countJSONFiles(filepath.Join(s.opts.DataDir, "monthly")),
		"public_url":       s.opts.PublicURL,
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) resolveConfigPath() string {
	if _, err := os.Stat(s.opts.ConfigPath); err == nil {
		return s.opts.ConfigPath
	}
	if s.opts.ConfigPath == "config.json" {
		if _, err := os.Stat("config.example.json"); err == nil {
			return "config.example.json"
		}
	}
	return s.opts.ConfigPath
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p := s.resolveConfigPath()
		raw, err := os.ReadFile(p)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": p, "raw": string(raw)})
	case http.MethodPut:
		var body struct {
			Raw string `json:"raw"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体解析失败"})
			return
		}
		var parsed config.Config
		if err := json.Unmarshal([]byte(body.Raw), &parsed); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "配置 JSON 校验失败: " + err.Error()})
			return
		}
		// 统一写入目标 configPath（安全格式化后落盘，绝不混入 .env 中的密钥）
		pretty, err := json.MarshalIndent(parsed, "", "  ")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		target := s.opts.ConfigPath
		if err := os.WriteFile(target, append(pretty, '\n'), 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.appendLog("⚙️ 已通过控制端更新配置文件: " + target)
		writeJSON(w, http.StatusOK, map[string]string{"message": "配置已保存至 " + target})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 GET / PUT"})
	}
}

func (s *Server) handleRunDaily(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST"})
		return
	}
	var req struct {
		DryRun  bool   `json:"dry_run"`
		Force   bool   `json:"force"`
		SkipLLM bool   `json:"skip_llm"`
		Date    string `json:"date"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if err := s.startJob("每日双轨日报更新", func(ctx context.Context) error {
		cfg, err := config.Load(s.opts.ConfigPath)
		if err != nil {
			return err
		}
		s.appendLog(fmt.Sprintf("▶ 开始执行每日双轨日报（dry_run=%v, force=%v, skip_llm=%v）", req.DryRun, req.Force, req.SkipLLM))
		res, err := pipeline.Run(ctx, cfg, pipeline.RunOptions{
			Date:         req.Date,
			DataDir:      s.opts.DataDir,
			SiteDir:      s.opts.SiteDir,
			OutDir:       s.opts.OutDir,
			CachePath:    s.opts.CachePath,
			SkipLLM:      req.SkipLLM,
			DryRun:       req.DryRun,
			ForceRefresh: req.Force,
		})
		if err != nil {
			return err
		}
		s.appendLog(fmt.Sprintf("✅ 日报完成：%s（论文 %d 篇 / 行业 %d 条，策展: %s）",
			res.DigestPath, len(res.Digest.Papers), len(res.Digest.IndustryItems), res.Digest.CuratedBy))
		if len(res.NotifyErrors) > 0 {
			s.appendLog(fmt.Sprintf("⚠️ 推送告警：有 %d 个通知渠道失败", len(res.NotifyErrors)))
		}
		return nil
	}); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func (s *Server) handleRunPeriodic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST"})
		return
	}
	var req struct {
		Kind    string `json:"kind"`
		DryRun  bool   `json:"dry_run"`
		SkipLLM bool   `json:"skip_llm"`
		Date    string `json:"date"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Kind == "" {
		req.Kind = "both"
	}

	if err := s.startJob("生成周期复盘("+req.Kind+")", func(ctx context.Context) error {
		cfg, err := config.Load(s.opts.ConfigPath)
		if err != nil {
			return err
		}
		s.appendLog(fmt.Sprintf("▶ 开始生成周期报告（kind=%s, dry_run=%v）", req.Kind, req.DryRun))
		reports, err := pipeline.RunPeriodic(ctx, cfg, pipeline.PeriodicOptions{
			Kind:    req.Kind,
			Date:    req.Date,
			DataDir: s.opts.DataDir,
			SiteDir: s.opts.SiteDir,
			OutDir:  s.opts.OutDir,
			SkipLLM: req.SkipLLM,
			DryRun:  req.DryRun,
		})
		if err != nil {
			return err
		}
		for _, rep := range reports {
			s.appendLog(fmt.Sprintf("✅ 生成完成：%s [%s]（精选论文 %d / 行业 %d）", rep.Title, rep.PeriodID, len(rep.TopPapers), len(rep.TopIndustry)))
		}
		return nil
	}); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func (s *Server) handleProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST"})
		return
	}
	var req struct {
		Prune bool `json:"prune"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	name := "信源连通探测"
	if req.Prune {
		name = "信源探测与自动清理"
	}
	if err := s.startJob(name, func(ctx context.Context) error {
		cfgPath := s.resolveConfigPath()
		s.appendLog(fmt.Sprintf("🔎 开始探测 %s 中的全部信源（prune=%v）...", cfgPath, req.Prune))
		if err := pipeline.ProbeAndPrune(ctx, cfgPath, req.Prune); err != nil {
			return err
		}
		s.appendLog("✅ 信源探测任务完成（详细明细见服务日志）")
		return nil
	}); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func (s *Server) handleBuild(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST"})
		return
	}
	if err := s.startJob("重建静态站与 RSS", func(ctx context.Context) error {
		cfg, err := config.Load(s.opts.ConfigPath)
		if err != nil {
			return err
		}
		days, items, err := site.BuildStaticSite(s.opts.DataDir, s.opts.SiteDir, cfg)
		if err != nil {
			return err
		}
		if err := site.ValidateSite(s.opts.SiteDir); err != nil {
			return err
		}
		s.appendLog(fmt.Sprintf("✅ 静态站重建与校验通过：%d 期日报，%d 条全库检索", days, items))
		return nil
	}); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func (s *Server) startJob(name string, fn func(ctx context.Context) error) error {
	s.mu.Lock()
	if s.running {
		cur := s.currentJob
		s.mu.Unlock()
		return fmt.Errorf("已有任务正在运行：%s，请稍后再试", cur)
	}
	s.running = true
	s.currentJob = name
	s.lastError = ""
	s.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		start := time.Now()
		err := fn(ctx)
		elapsed := time.Since(start).Round(time.Second)

		loc := config.LoadLocation("Asia/Shanghai")
		finished := time.Now().In(loc).Format("2006-01-02 15:04:05")

		s.mu.Lock()
		s.running = false
		s.currentJob = ""
		s.lastJob = name
		s.lastFinishedAt = finished
		if err != nil {
			s.lastError = err.Error()
			s.logs = append(s.logs, fmt.Sprintf("[%s] ❌ %s 失败（耗时 %s）: %v", finished, name, elapsed, err))
		} else {
			s.logs = append(s.logs, fmt.Sprintf("[%s] 🏁 %s 完成（耗时 %s）", finished, name, elapsed))
		}
		if len(s.logs) > 200 {
			s.logs = s.logs[len(s.logs)-200:]
		}
		s.mu.Unlock()
	}()
	return nil
}

func (s *Server) appendLog(line string) {
	loc := config.LoadLocation("Asia/Shanghai")
	ts := time.Now().In(loc).Format("15:04:05")
	s.mu.Lock()
	s.logs = append(s.logs, fmt.Sprintf("[%s] %s", ts, line))
	if len(s.logs) > 200 {
		s.logs = s.logs[len(s.logs)-200:]
	}
	s.mu.Unlock()
}

func countJSONFiles(dir string) int {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return 0
	}
	return len(files)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
