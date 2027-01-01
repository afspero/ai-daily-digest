# AI Daily Digest · Go 每日 AI 论文与行业双轨日报

> 纯 Go 标准库（零第三方依赖、单二进制交付）构建的自动化 **AI 论文日报 × 行业情报 × 工程开源 Radar × 周报 / 月报** 系统。  
> 全部接入 **58 个 100% 官方一手开放源**（arXiv / Hugging Face 官方 API、顶级实验室与媒体官方 RSS、GitHub Releases Atom、Hacker News 官方 API），内置并查集跨源共振去重、短 ID 防幻觉 AI 策展、12 套柔和自适应阅读主题、手机端底部玻璃导航、3:4 小红书分享卡片生成、展示端与私有控制端物理分离，以及邮件 / 飞书 / 钉钉 / 企业微信自动推送。

* **🌐 在线阅读站**：https://afspero.github.io/ai-daily-digest/
* **📡 Atom RSS 订阅**：https://afspero.github.io/ai-daily-digest/feed/atom.xml

---

## 核心亮点

1. **论文 × 行业 × 工程开源多轨聚合（58 个 100% 官方一手开放源）**
   * 论文轨：直连 **Hugging Face Daily Papers 官方 API** 与 **arXiv 官方 API**（13 大细分学科 + 11 组方向定向检索），按 arXiv ID + URL + 标题相似度合并同一篇论文，自动提取附带的 GitHub 开源代码仓库。
   * 行业与工程轨：并发直连 9 大顶级实验室官方 RSS（OpenAI / DeepMind / Google Research / Microsoft Research / BAIR / PyTorch / NVIDIA / GitHub / Hugging Face Blog）、7 大核心 AI 框架 GitHub 官方 Releases Atom（vLLM / Ollama / Transformers / llama.cpp / LangGraph / OpenAI Agents SDK / Claude Code）、4 位海外一线工程师独立博客官方 RSS、Hacker News 官方 API / GitHub Trending / Lobste.rs、5 家海外科技与安全官方 RSS（含 MIT Tech Review AI / TechCrunch / Trail of Bits）以及 6 家中文科技与开源媒体官方 RSS（量子位 / IT之家 / 极客公园 / InfoQ 中文 / 少数派 / OSCHINA），**零第三方二次聚合接口**。
   * 内置 **SSRF 内网拦截** 与 **SWR 单源持久化缓存**，单源网络波动不白屏。
2. **并查集跨源去重 + 三维加权打分**
   * 基于并查集（Union-Find）+ 中英文分词（英文取词 + 中文 bigram）自动合并多家媒体报道的同一事件，标注 `🔥 N源共振` 与原帖热度。
   * 按 `方向相关性 + 新鲜度 + 源内 log1p 归一化热度 + 多源共振加成` 排序生成高信噪比候选池。
3. **配置驱动 AI 策展 + 短 ID 防幻觉回填**
   * 兼容任意 **OpenAI Chat Completions 接口**（DeepSeek / OpenAI / 通义千问 / OpenRouter 等），自动兼容推理模型 `<think>` 标签与 JSON 容错提取。
   * **防幻觉协议**：大模型只输出候选池短 ID（`P001` / `N001` / `WP01` / `WN01`），绝不抄写或生成长 URL，所有真实链接、作者、代码仓和共振来源由 Go 确定性代码回填校验；未配 API Key 时自动走规则降级。
4. **日报 / 周报 / 月报全自动闭环**
   * 每天自动产出双轨日报；**每周日**自动复盘本周历史精选生成**周报**；**月末最后一天**（自动兼容 28/29/30/31 日及闰年）自动复盘本月历史精选生成**月报**。
5. **高可读性全视口自适应静态站（12 套风格）**
   * **全屏流体自适应** + 宽屏右侧悬浮轻目录（TOC）+ 默认收起的渐进式两级折叠目录（宽屏双列、展开整行）。
   * **双排筛选器**：一级主域 → 二级细分方向联动筛选 + 信源分组快筛 + 按 `/` 快捷键聚焦当日检索 + 趋势证据角标 `[Pxx]` / `[Nxx]` 点击自动展开定位。
   * **12 套一键切换主题**（含 4 套极简风格：☁️ 极简纯白 / 🌫️ 雾灰极简 / 📜 墨水屏极简 / 🌙 静谧暗灰，以及 8 套特色风格）。
6. **展示端 × 私有控制端物理分离**
   * `serve`：纯静态只读展示端，不暴露任何操作按钮或配置接口。
   * `admin`：独立端口 + `ADMIN_TOKEN` 恒定时间鉴权的私有 Web 控制端，支持一键更新日报/周报/月报、信源探活清理、实时日志流与在线编辑 `config.json`（`.env` 密钥完全隔离）。

---

## 系统架构

```mermaid
flowchart LR
    A["56+ 公开信源<br/>arXiv / 实验室博客 / 工程师专栏 / 中文媒体 / 社区"] --> B["并发采集层 internal/fetch<br/>SSRF 防护 + SWR 容错缓存"]
    B --> C["去重打分层 internal/dedup<br/>并查集跨源合并 + 三维评分"]
    C --> D["AI 策展层 internal/llm<br/>OpenAI 兼容接口 + 短 ID 防幻觉回填"]
    D --> E["账本存档 data/<br/>daily / weekly / monthly JSON"]
    E --> F["静态站 + Atom RSS<br/>internal/site (12 主题)"]
    E --> G["多渠道推送 internal/notify<br/>HTML 邮件 / 飞书 / 钉钉 / 企业微信"]
    H["定时触发 / 私有控制端<br/>GitHub Actions · systemd timer · admin"] -.触发.-> B
```

---

## 论文 5 大一级主域 × 13 个二级细分方向

| 一级主域 | 包含的二级细分方向 |
| :--- | :--- |
| **智能体与评测** | `GUI与多智能体` · `智能体评测与基准` · `Agent记忆与RAG` · `AI编程与软件工程` |
| **自进化与后训练** | `自进化与自我改进 (RSI)` · `RL后训练与测试时扩展 (GRPO/RLVR/TTS)` |
| **多模态与具身** | `视觉生成与世界模型` · `全双工语音与Omni` · `具身智能与VLA` |
| **伪造检测与安全** | `伪造检测与水印溯源` · `大模型安全与攻防` |
| **系统推理与科学** | `推理加速与系统优化 (KV Cache/量化/MoE)` · `AI for Science` |

---

## 部署方式

### 方式一：GitHub Actions + GitHub Pages（永久免费、免运维 ⭐推荐）

无需任何服务器，公开仓库免费无限运行，海外机房直连全部信源。

1. **Fork 或推送到你的 GitHub 仓库**（`.env` 已在 `.gitignore` 中忽略，不会泄露密钥）。
2. **开启 GitHub Pages**：仓库 `Settings → Pages → Build and deployment → Source` 选择 **GitHub Actions**。
3. **配置 Secrets**：仓库 `Settings → Secrets and variables → Actions → New repository secret`：

| Secret 名称 | 是否必填 | 说明与示例 |
| :--- | :---: | :--- |
| `LLM_BASE_URL` | 必填 | OpenAI 兼容端点，如 `https://api.deepseek.com` |
| `LLM_API_KEY` | 必填 | 大模型 API Key |
| `LLM_MODEL` | 必填 | 模型名，如 `deepseek-flash` / `deepseek-chat` / `gpt-4o-mini` |
| `SMTP_ENABLED` | 发邮件填 `true` | 开启 HTML 邮件推送 |
| `SMTP_HOST` | 选填 | QQ：`smtp.qq.com`；163：`smtp.163.com`；Gmail：`smtp.gmail.com` |
| `SMTP_PORT` | 选填 | `465`（SSL）或 `587`（STARTTLS） |
| `SMTP_USE_SSL` | 选填 | `true`（465 端口） |
| `SMTP_USERNAME` | 选填 | 发件邮箱地址 |
| `SMTP_PASSWORD` | 选填 | 邮箱 **16 位授权码 / 应用专用密码**（非登录密码） |
| `SMTP_FROM` | 选填 | 发件邮箱地址 |
| `SMTP_TO` | 选填 | 收件邮箱，多个用英文逗号 `,` 隔开 |
| `FEISHU_WEBHOOK_URL` | 选填 | 飞书自定义机器人 Webhook（可选 `FEISHU_SECRET`） |
| `DINGTALK_WEBHOOK_URL` | 选填 | 钉钉机器人 Webhook（可选 `DINGTALK_SECRET`） |
| `WECOM_WEBHOOK_URL` | 选填 | 企业微信群机器人 Webhook |

> 💡 **个人微信自动接收提醒技巧**：配置 QQ 邮箱 SMTP 后，在手机微信中打开 **设置 → 通用 → 辅助功能 → QQ邮箱提醒**，即可每天早上 08:30 在个人微信收到弹窗通知，点开直接浏览精美 HTML 全文。

4. **手动测试与云端控制**：进入仓库 **Actions → Daily AI Paper & Industry Digest → Run workflow**，可按需选择 `daily` / `weekly` / `monthly` / `both_periodic` / `build_only` 与 `dry_run`；配置完成后每天北京时间 **08:17** 错峰自动运行（另设 **09:47** 智能兜底补跑，已更新则自动跳过）。

---

### 方式二：Linux 云服务器部署（Ubuntu 24.04，带独立 Web 控制端）

无需在服务器安装 Go 环境，本机交叉编译单个静态二进制即可部署：

```powershell
# 1. 在本机交叉编译 Linux amd64 静态单二进制
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
go build -ldflags="-s -w" -o bin/daily-digest-linux-amd64 ./cmd/daily-digest
```

将二进制、`config.example.json`、`.env`、`scripts/install-linux-server.sh`（需 LF 换行）及已有 `data/` 上传到服务器后执行：

```bash
# 参数依次为：[展示端端口，默认 80] [每日更新时间，默认 08:30] [控制端端口，默认 9090]
sudo bash install-linux-server.sh 80 08:30 9090
```

脚本会自动注册并启用 3 个相互隔离的 `systemd` 单元：
* `daily-digest-web.service`：公开只读展示端（`80` 端口）
* `daily-digest-admin.service`：私有 Web 控制端（`9090` 端口，需 `.env` 中的 `ADMIN_TOKEN` 登录）
* `daily-digest-run.timer`：每日定时任务（`08:30` 自动执行，周日出周报、月末出月报）

---

### 方式三：本地 Windows / macOS / Linux 运行

```powershell
# 1. 准备配置与密钥
Copy-Item config.example.json config.json
Copy-Item .env.example .env

# 2. 编译并运行单元测试
go test -v ./...
go build -o bin/daily-digest.exe ./cmd/daily-digest

# 3. 干跑测试（仅本地生成静态站与 out/email-*.html 预览，不发送邮件/IM）
.\bin\daily-digest.exe run --dry-run

# 4. 启动本地展示端（http://127.0.0.1:8080）与独立控制端（http://127.0.0.1:9090）
.\bin\daily-digest.exe serve --addr 127.0.0.1:8080
.\bin\daily-digest.exe admin --addr 127.0.0.1:9090 --public-url http://127.0.0.1:8080

# 5. Windows 一键注册每日定时任务（可选）
powershell -ExecutionPolicy Bypass -File .\scripts\install-windows-task.ps1 -RunTime "08:30"
```

---

## CLI 子命令速查

| 命令 | 作用 | 常用参数 |
| :--- | :--- | :--- |
| `daily-digest run` | 执行完整日报流水线（周日/月末自动出周月报） | `--config` `--date` `--dry-run` `--skip-llm` `--force` `--no-cache` |
| `daily-digest periodic` | 从历史精选日报生成周报 / 月报 | `--kind weekly\|monthly\|both` `--date` `--dry-run` `--skip-llm` |
| `daily-digest probe` | 并发探测全部信源连通性 | `--config config.json` `--prune`（自动剔除超时/失效源） |
| `daily-digest build` | 根据 `data/` 重新编译静态站与 Atom RSS | `--config` `--data-dir` `--site-dir` |
| `daily-digest validate` | 校验静态站产物、URL、证据 ID 与 XML 合法性 | `--site-dir` |
| `daily-digest serve` | 启动纯静态公开展示端 | `--addr 127.0.0.1:8080` `--site-dir site` |
| `daily-digest admin` | 启动独立私有 Web 控制端（需 `ADMIN_TOKEN`） | `--addr 127.0.0.1:9090` `--token` `--public-url` |

---

## 项目目录与 30 秒扩展指南

```text
├── cmd/daily-digest/          # 薄 CLI 入口
├── internal/
│   ├── config/                # 配置加载、.env 解析、环境变量覆盖与时区工具
│   ├── model/                 # 双轨核心结构（DailyDigest / PeriodReport / PaperItem / IndustryItem）
│   ├── fetch/                 # 并发采集器（arXiv / HF / OpenReview / ainav / X / RSS）+ SSRF 防护 + SWR 缓存
│   ├── dedup/                 # 中英文分词、并查集跨源去重、三维打分与分类推断
│   ├── llm/                   # OpenAI 兼容客户端、配置驱动动态 Prompt、短 ID 防幻觉回填与规则降级
│   ├── notify/                # HTML 邮件（SMTP SSL/STARTTLS）+ 飞书 / 钉钉 / 企微 Webhook
│   ├── pipeline/              # 日报 / 周报 / 月报核心编排与信源探活自动清理
│   ├── admin/                 # 独立私有 Web 控制端（Token 鉴权、单任务互斥、实时日志、在线配改）
│   └── site/                  # 静态站编译器 + Atom RSS + 完整性校验 + 内嵌前端资源
│       └── assets/
│           ├── index.html     # 语义化页面骨架
│           ├── themes.css     # 12 套视觉主题令牌（4 套极简 + 8 套特色）
│           ├── style.css      # 纯布局与组件样式（全视口自适应）
│           └── app.js         # 交互与主题注册表
├── data/                      # 历史归档账本（daily / weekly / monthly）
├── scripts/                   # Linux systemd 与 Windows 计划任务一键脚本
└── .github/workflows/         # GitHub Actions 定时运行与 GitHub Pages 部署
```

* **新增或调整论文领域**：编辑 `config.example.json`（或 `config.json`）中的 `focus.paper_topics`（填 `label`、`parent`、`keywords`）与 `sources.arxiv_queries`，AI Prompt 与前端两级筛选会自动生效，**无需改 Go 代码**。
* **新增或巡检信源**：在 `sources.custom_rss` 中追加 RSS/Atom 链接，运行 `daily-digest probe --config config.example.json --prune` 自动验证并剔除失效源。
* **新增前端简洁主题**：在 `internal/site/assets/themes.css` 增加一个 `[data-theme="..."]` 变量块，并在 `app.js` 顶部的 `THEME_GROUPS` 中登记一行即可。

---

## 数据来源与版权声明

* **100% 官方公开订阅与开放元数据**：默认配置仅接入各学术平台、实验室、开源项目及媒体**官方主动开放的 API / RSS / Atom 订阅源**，不使用第三方二次抓取接口。
* **仅做索引导读，不搬运全文**：系统仅提取公开标题与简短元数据生成结构化摘要与短评，**不抓取、不存储亦不转载原文全文与配图**；每条内容均明确标注原始信源并提供直达原文链接。
* **非营利开源分享与快速下架通道**：本项目仅供个人科研学习与技术交流，无商业变现。所有内容版权归原作者与原平台所有；如任何版权方希望移除特定信源，请在 [GitHub Issues](https://github.com/afspero/ai-daily-digest/issues) 留言，我们将在第一时间处理移除。

---

## 致谢

本项目在多源免登录直连、并查集跨源去重与短 ID 防幻觉回填等核心工程思路上参考了开源项目 [adongwanai/adong-ai-daily](https://github.com/adongwanai/adong-ai-daily)。
