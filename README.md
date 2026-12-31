# Daily Digest · Go 每日 AI 论文与行业双轨日报

纯 Go 标准库实现（零第三方依赖、单二进制交付），融合 **5 大一级主域 × 13 个二级细分论文深读**、**56 个已探活高稳定多源行业情报**、**工程与开源 Radar**、**并查集跨源共振去重** 与 **短 ID 防幻觉回填**，支持 **HTML 邮件（SMTP）、飞书 / 钉钉 / 企业微信机器人、零构建静态网页 + Atom RSS** 多通道输出，兼容 **Windows 本机定时任务** 与 **GitHub Actions 云端免费定时运行**。

---

## 目录分层与扩展指南（可维护设计）

```text
├── cmd/daily-digest/          # 薄 CLI 入口（run / build / validate / probe / serve）
├── internal/
│   ├── config/                # 配置加载、.env 解析、环境变量覆盖与时区工具
│   ├── model/                 # 双轨核心数据结构（PaperItem / IndustryItem / DailyDigest）
│   ├── fetch/                 # 并发采集器（arXiv / HF / OpenReview / ainav / X / RSS）+ SSRF 防护 + SWR 缓存
│   ├── dedup/                 # 中英文分词、并查集跨源去重、三维打分与分类推断
│   ├── llm/                   # OpenAI 兼容客户端、配置驱动动态 Prompt、防幻觉短 ID 回填与规则降级
│   ├── notify/                # HTML 邮件（SMTP SSL/STARTTLS）+ 飞书 / 钉钉 / 企微 Webhook
│   ├── site/                  # 静态站编译器 + Atom RSS + 完整性校验 + 内嵌前端资源
│   │   └── assets/
│   │       ├── index.html     # 语义化页面骨架
│   │       ├── themes.css     # 独立 12 套视觉主题令牌（4 套极简 + 8 套特色）
│   │       ├── style.css      # 纯排版与组件布局样式
│   │       └── app.js         # 交互与主题注册表（默认折叠、两级领域联动筛选、锚点定位）
│   └── pipeline/              # 核心业务编排（Run / ProbeAndPrune）
├── scripts/                   # Windows 定时任务一键注册脚本
└── .github/workflows/         # GitHub Actions 定时运行 + 自动提交存档 + GitHub Pages 部署
```

### 30 秒扩展方法
1. **新增论文/行业细分方向**：直接编辑 `config.example.json`（或本地 `config.json`）里的 `focus.paper_topics`（指定 `label`、`parent`、`keywords`）和 `sources.arxiv_queries`，Prompt 与前端两级筛选会自动同步，**无需改 Go 代码**。
2. **新增或清理信息源**：在 `sources.custom_rss` 中追加 RSS/Atom 地址，运行 `.\bin\daily-digest.exe probe --config config.example.json --prune` 自动并发探活并剔除超时/失效源。
3. **新增前端简洁风格**：在 `internal/site/assets/themes.css` 追加一个 `[data-theme="my-theme"] { ... }` 变量块，并在 `app.js` 顶部的 `THEME_GROUPS` 数组登记一行即可，**无需改动布局 CSS**。

---

## 快速使用

```powershell
# 1. 复制配置并填入密钥（.env 已在 .gitignore 忽略）
Copy-Item config.example.json config.json
Copy-Item .env.example .env

# 2. 编译与单测
go test ./...
go build -o bin/daily-digest.exe ./cmd/daily-digest

# 3. 干跑测试（采集 + AI 策展 + 构建静态站与邮件预览，不实际外发）
.\bin\daily-digest.exe run --dry-run

# 4. 启动本地预览（默认 http://127.0.0.1:8080）
.\bin\daily-digest.exe serve

# 5. 信源一键探活与自动剔除失效源
.\bin\daily-digest.exe probe --config config.example.json --prune
```

### 定时自动运行
* **Windows 本地定时**：`powershell -ExecutionPolicy Bypass -File .\scripts\install-windows-task.ps1 -RunTime "08:30"`
* **GitHub Actions 云端免费定时**：推送到 GitHub，在 `Settings -> Secrets and variables -> Actions` 配置 `LLM_*` 与 `SMTP_*` / `FEISHU_*` / `DINGTALK_*` / `WECOM_*`，并在 `Settings -> Pages` 选择 **GitHub Actions**，每天北京时间 **08:30** 自动执行并发布。
