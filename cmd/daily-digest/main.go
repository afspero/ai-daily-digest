package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"daily-digest/internal/admin"
	"daily-digest/internal/config"
	"daily-digest/internal/pipeline"
	"daily-digest/internal/site"
)

func main() {
	if len(os.Args) < 2 {
		runCmd(os.Args[1:])
		return
	}
	sub := os.Args[1]
	switch sub {
	case "run":
		runCmd(os.Args[2:])
	case "build":
		buildCmd(os.Args[2:])
	case "validate":
		validateCmd(os.Args[2:])
	case "probe":
		probeCmd(os.Args[2:])
	case "periodic":
		periodicCmd(os.Args[2:])
	case "admin":
		adminCmd(os.Args[2:])
	case "serve":
		serveCmd(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
	default:
		if len(sub) > 0 && sub[0] == '-' {
			runCmd(os.Args[1:])
			return
		}
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n", sub)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`daily-digest · Go 每日 AI 论文与行业双轨日报引擎

用法:
  daily-digest run [flags]       执行全流程：多源采集 -> 并查集去重 -> AI 策展 -> 生成静态站/RSS -> 邮件/IM 推送
  daily-digest build [flags]     仅根据 data/daily/*.json 重新编译静态站与 Atom RSS
  daily-digest validate [flags]  校验 site/ 静态站与 Atom RSS 产物完整性
  daily-digest probe [flags]     并发探测所有信息源连通性，加 --prune 自动剔除超时/失效源
  daily-digest periodic [flags]  从历史精选日报生成周报/月报（--kind weekly|monthly|both）
  daily-digest admin [flags]     启动独立私有控制端（默认 http://127.0.0.1:9090，需 ADMIN_TOKEN 鉴权）
  daily-digest serve [flags]     启动纯静态公开展示端（默认 http://127.0.0.1:8080）

常用参数 (run):
  --config string         配置文件路径（默认 config.json，不存在时回退 config.example.json）
  --date string           目标日期 YYYY-MM-DD（默认今日）
  --data-dir string       历史单日账本目录（默认 data）
  --site-dir string       静态站输出目录（默认 site）
  --out-dir string        中间候选池与邮件 HTML 预览输出目录（默认 out）
  --skip-llm              跳过大模型调用，直接使用规则降级模式
  --dry-run               干跑模式：跳过邮件和 Webhook 发送
  --force                 忽略近 2 小时缓存，强制重新拉取所有信源
  --no-cache              禁用本地 SWR 缓存
`)
}

func runCmd(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	cfgPath := fs.String("config", "config.json", "配置文件路径")
	targetDate := fs.String("date", "", "目标日期 YYYY-MM-DD")
	dataDir := fs.String("data-dir", "data", "单日账本存档目录")
	siteDir := fs.String("site-dir", "site", "静态站输出目录")
	outDir := fs.String("out-dir", "out", "中间产物与邮件预览目录")
	cachePath := fs.String("cache", filepath.Join("cache", "sources-cache.json"), "SWR 本地缓存路径")
	skipLLM := fs.Bool("skip-llm", false, "跳过大模型，使用规则降级")
	dryRun := fs.Bool("dry-run", false, "干跑模式：跳过邮件和 Webhook 发送")
	forceRefresh := fs.Bool("force", false, "忽略近 2 小时缓存强制刷新")
	noCache := fs.Bool("no-cache", false, "完全禁用缓存")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fatalf("加载配置失败: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	res, err := pipeline.Run(ctx, cfg, pipeline.RunOptions{
		Date:         *targetDate,
		DataDir:      *dataDir,
		SiteDir:      *siteDir,
		OutDir:       *outDir,
		CachePath:    *cachePath,
		SkipLLM:      *skipLLM,
		DryRun:       *dryRun,
		ForceRefresh: *forceRefresh,
		NoCache:      *noCache,
	})
	if err != nil {
		fatalf("%v", err)
	}
	if len(res.NotifyErrors) > 0 {
		fmt.Fprintf(os.Stderr, "⚠️ 有 %d 个推送渠道失败，但日报存档与静态站已成功更新。\n", len(res.NotifyErrors))
		os.Exit(1)
	}
}

func buildCmd(args []string) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	cfgPath := fs.String("config", "config.json", "配置文件路径")
	dataDir := fs.String("data-dir", "data", "单日账本目录")
	siteDir := fs.String("site-dir", "site", "静态站输出目录")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fatalf("加载配置失败: %v", err)
	}
	days, items, err := site.BuildStaticSite(*dataDir, *siteDir, cfg)
	if err != nil {
		fatalf("静态站构建失败: %v", err)
	}
	if err := site.ValidateSite(*siteDir); err != nil {
		fatalf("静态站校验失败: %v", err)
	}
	fmt.Fprintf(os.Stderr, "✅ 静态站构建校验完成：%d 期日报，%d 条检索记录 -> %s\n", days, items, *siteDir)
}

func validateCmd(args []string) {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	siteDir := fs.String("site-dir", "site", "静态站目录")
	_ = fs.Parse(args)

	if err := site.ValidateSite(*siteDir); err != nil {
		fatalf("%v", err)
	}
	fmt.Fprintf(os.Stderr, "✅ 站点校验全部通过：%s\n", *siteDir)
}

func probeCmd(args []string) {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	cfgPath := fs.String("config", "config.example.json", "要探测与清理的配置文件路径")
	prune := fs.Bool("prune", false, "自动剔除超时/失败/空条目的信源并写回配置文件（不写入任何密钥）")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	if err := pipeline.ProbeAndPrune(ctx, *cfgPath, *prune); err != nil {
		fatalf("%v", err)
	}
}

func periodicCmd(args []string) {
	fs := flag.NewFlagSet("periodic", flag.ExitOnError)
	cfgPath := fs.String("config", "config.json", "配置文件路径")
	kind := fs.String("kind", "both", "周期类型：weekly / monthly / both")
	date := fs.String("date", "", "基准日期 YYYY-MM-DD（默认今日）")
	dataDir := fs.String("data-dir", "data", "存档目录")
	siteDir := fs.String("site-dir", "site", "静态站输出目录")
	outDir := fs.String("out-dir", "out", "HTML 邮件预览目录")
	skipLLM := fs.Bool("skip-llm", false, "跳过大模型，使用规则降级")
	dryRun := fs.Bool("dry-run", false, "干跑模式：跳过邮件和 Webhook 发送")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fatalf("加载配置失败: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if _, err := pipeline.RunPeriodic(ctx, cfg, pipeline.PeriodicOptions{
		Kind:    *kind,
		Date:    *date,
		DataDir: *dataDir,
		SiteDir: *siteDir,
		OutDir:  *outDir,
		SkipLLM: *skipLLM,
		DryRun:  *dryRun,
	}); err != nil {
		fatalf("%v", err)
	}
}

func adminCmd(args []string) {
	config.LoadEnvFile(".env")

	fs := flag.NewFlagSet("admin", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:9090", "控制端监听地址")
	token := fs.String("token", os.Getenv("ADMIN_TOKEN"), "控制端访问密码（默认读环境变量 ADMIN_TOKEN）")
	cfgPath := fs.String("config", "config.json", "配置文件路径")
	dataDir := fs.String("data-dir", "data", "存档目录")
	siteDir := fs.String("site-dir", "site", "静态站输出目录")
	outDir := fs.String("out-dir", "out", "邮件预览输出目录")
	cachePath := fs.String("cache", filepath.Join("cache", "sources-cache.json"), "SWR 本地缓存路径")
	publicURL := fs.String("public-url", os.Getenv("SITE_BASE_URL"), "公开展示端跳转链接（可选）")
	_ = fs.Parse(args)

	srv, err := admin.NewServer(admin.Options{
		Addr:       *addr,
		Token:      *token,
		ConfigPath: *cfgPath,
		DataDir:    *dataDir,
		SiteDir:    *siteDir,
		OutDir:     *outDir,
		CachePath:  *cachePath,
		PublicURL:  *publicURL,
	})
	if err != nil {
		fatalf("启动控制端失败: %v", err)
	}
	fmt.Fprintf(os.Stderr, "🎛️ 私有控制端已启动: http://%s（已启用 ADMIN_TOKEN 鉴权，与展示端完全分离）\n", *addr)
	if err := srv.ListenAndServe(); err != nil {
		fatalf("控制端服务异常: %v", err)
	}
}

func serveCmd(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	siteDir := fs.String("site-dir", "site", "静态站目录")
	addr := fs.String("addr", "127.0.0.1:8080", "监听地址")
	_ = fs.Parse(args)

	fmt.Fprintf(os.Stderr, "🌍 公开展示端已启动: http://%s （目录: %s，含 /api/online 实时在线统计）\n", *addr, *siteDir)
	if err := http.ListenAndServe(*addr, site.NewViewerHandler(*siteDir)); err != nil {
		fatalf("静态服务异常: %v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "❌ "+format+"\n", args...)
	os.Exit(1)
}
