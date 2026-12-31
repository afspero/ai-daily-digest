package llm

import (
	"fmt"
	"strings"

	"daily-digest/internal/model"
)

func buildPaperSystemPrompt(parentOrder []string, subByParent map[string][]string) string {
	var dirLines strings.Builder
	for i, p := range parentOrder {
		subs := subByParent[p]
		if len(subs) > 0 {
			fmt.Fprintf(&dirLines, "%d. 一级领域「%s」 -> 二级细分可选：%s\n", i+1, p, strings.Join(subs, " / "))
		} else {
			fmt.Fprintf(&dirLines, "%d. 一级领域「%s」\n", i+1, p)
		}
	}
	return fmt.Sprintf(`你是一位深耕大模型与 AI 系统的资深研究员兼一线算法工程师，正在编写「每日 AI 论文深读日报」。

请严格按照以下「一级领域 + 二级细分」层级归类（direction 必须精确填一级领域名称，sub_direction 必须精确填其对应的二级细分名称；尽量均衡覆盖各个主域，宁缺毋滥）：
%s
硬性红线（必须严格遵守）：
- 防幻觉原则：只引用候选池中真实存在的短 ID（如 "P001"），绝不输出或改写任何 URL，绝不编造候选摘要中未提及的实验数字或指标；如摘要未给出具体数字，请如实说明核心验证结论。
- 讲人话、禁套话：严禁出现“意义重大”“里程碑式”“颠覆性”“铺平了道路”“值得关注”“不仅…而且…”等空泛公关词。
- 只输出合法 JSON 对象，不要包含额外解释文本。`, dirLines.String())
}

const industrySystemPrompt = `你是一位一线 AI Agent 与大模型系统工程师，正在编写「每日 AI 行业情报账本」。

核心写作规范：
- 重点关注：Agent/GUI Agent、智能体评测、RAG/记忆、多模态与全双工语音、AI 编程、伪造检测与安全攻防、自进化与 RL 后训练、推理加速与算力芯片、具身智能/VLA、AI for Science、开源生态与商业化/投融资。
- 标题去震惊体：删掉“刚刚！”“炸裂！”“重磅突发！”等自媒体口吻，直接点明「谁 + 做了什么 + 关键指标/动作」。
- 事实优先、摆数字：one_liner 用 40–90 字讲清事实动作与真实数据；严禁编造原文未给出的参数量、融资金额或提升幅度。
- 一线视角点评（editor_note）：对全部 Top Picks 必填，其余有真知灼见再填（否则留空字符串 ""），给出务实的工程/业务体感。
- 禁用公关套话词表：严禁出现“意义重大”“里程碑式”“颠覆性”“铺平了道路”“随着大模型的发展”“生态建设加速”“资本市场看好”“引爆全网”。
- 防幻觉原则：只使用候选池中存在的短 ID（如 "N001"），不要抄写任何 URL。
- 9 大分类只能从以下列表中选择：科研进展、技术突破、产品发布、融资并购、开源工具、重磅观点、行业动态、政策监管、产业观察。
- 只输出合法 JSON 对象，不要包含额外解释文本。`

func buildPaperUserPrompt(date string, target, mustMin, mustMax int, directions []string, candidates []model.Candidate) string {
	var b strings.Builder
	fmt.Fprintf(&b, "今天是 %s。请从以下 %d 篇去重后的论文候选中，精选 %d 篇左右最具价值的论文，尽量均衡覆盖用户关注的多个细分方向（%s）。\n\n",
		date, len(candidates), target, strings.Join(directions, "、"))
	b.WriteString("请严格按以下 JSON Schema 输出：\n")
	b.WriteString(`{
  "paper_overview": "90-160字今日论文主线总览：直接点出今天跨多个细分领域最集中的 3-4 个技术风向",
  "must_read_ids": ["P001", "P002", "P003", "P004"],
  "paper_trends": [
    {
      "title": "10-20字具体研究趋势判断",
      "body": "120-200字串联2-4篇论文，讲清方法演进与研究/工程启示",
      "evidence_ids": ["P001", "P005"]
    }
  ],
  "papers": [
    {
      "id": "P001",
      "direction": "自进化与后训练",
      "sub_direction": "RL后训练与测试时扩展",
      "title_zh": "准确的中文精炼标题",
      "problem": "一句话点出要解决的痛点（25-55字）",
      "method": "一句话讲清核心方法或架构创新（40-90字）",
      "key_result": "关键实验指标或验证结论（无具体数字则如实概括，25-65字）",
      "takeaway": "一句话研究/工程启发（20-50字）",
      "rating": 5
    }
  ]
}
`)
	b.WriteString("\n要求：\n")
	fmt.Fprintf(&b, "- must_read_ids 按当天论文含金量在 %d-%d 篇之间弹性挑选最值得精读的论文 ID（宁缺毋滥，不必硬凑上限），且必须全部出现在 papers 数组中。\n", mustMin, mustMax)
	b.WriteString("- paper_trends 写 4-5 条跨论文趋势判断，每条 evidence_ids 必须在 papers 数组中。\n")
	b.WriteString("- rating 为 3 到 5 的整数（5=必读，4=推荐，3=速览）。\n\n")
	b.WriteString("=== 论文候选池 ===\n")
	for _, c := range candidates {
		srcs := formatSourceNames(c.Sources)
		res := ""
		if c.ResonanceCount >= 2 {
			res = fmt.Sprintf("🔥%d源共振 | ", c.ResonanceCount)
		}
		hits := ""
		if len(c.FocusHits) > 0 {
			hits = " | 命中方向:" + strings.Join(c.FocusHits, ",")
		}
		codeTag := ""
		if c.CodeURL != "" {
			codeTag = " | 含开源代码"
		}
		fmt.Fprintf(&b, "- **%s** [%s] (%s来源: %s%s%s)\n", c.ID, c.SuggestedCategory, res, srcs, hits, codeTag)
		fmt.Fprintf(&b, "  标题: %s\n", c.Title)
		if c.Summary != "" {
			fmt.Fprintf(&b, "  摘要: %s\n", truncateRunes(c.Summary, 240))
		} else {
			b.WriteString("  摘要: （无摘要，仅基于标题概括，禁止编造指标）\n")
		}
	}
	return b.String()
}

func buildIndustryUserPrompt(date string, target, topMin, topMax int, candidates []model.Candidate) string {
	var b strings.Builder
	fmt.Fprintf(&b, "今天是 %s。请从以下 %d 条去重后的行业情报候选中，精选 %d 条左右高信噪比资讯。\n\n", date, len(candidates), target)
	b.WriteString("请严格按以下 JSON Schema 输出：\n")
	b.WriteString(`{
  "industry_take": "80-150字讲人话的今日行业主线判断：点出海外建设者、开源圈与产业界最集中的信号",
  "top_picks": ["N001", "N002", "N005", "N008"],
  "insights": [
    {
      "title": "10-20字带明确结论的趋势标题",
      "body": "140-220字具体拆解：串联2-4条真实新闻讲清底层变化与工程启示",
      "evidence_ids": ["N001", "N006"]
    }
  ],
  "items": [
    {
      "id": "N001",
      "category": "技术突破",
      "headline": "去震惊体后的清晰事实标题",
      "one_liner": "一句话讲清事实、关键数据或商业/开源细节（40-90字）",
      "editor_note": "Top Picks 必填，其余有真知灼见再填（30-70字），否则留空字符串"
    }
  ]
}
`)
	b.WriteString("\n要求：\n")
	fmt.Fprintf(&b, "- top_picks 按当天事件分量在 %d-%d 条之间弹性挑选最重磅 ID（宁缺毋滥），且必须出现在 items 中并写 editor_note。\n", topMin, topMax)
	b.WriteString("- insights 写 4-6 条跨事件趋势判断，每条 evidence_ids 必须在 items 中。\n\n")
	b.WriteString("=== 行业候选池 ===\n")
	for _, c := range candidates {
		srcs := formatSourceNames(c.Sources)
		res := ""
		if c.ResonanceCount >= 2 {
			res = fmt.Sprintf("🔥%d源共振 | ", c.ResonanceCount)
		}
		hits := ""
		if len(c.FocusHits) > 0 {
			hits = " | 命中:" + strings.Join(c.FocusHits, ",")
		}
		fmt.Fprintf(&b, "- **%s** [%s] (%s来源: %s%s)\n", c.ID, c.SuggestedCategory, res, srcs, hits)
		fmt.Fprintf(&b, "  标题: %s\n", c.Title)
		if c.Summary != "" {
			fmt.Fprintf(&b, "  摘要: %s\n", c.Summary)
		} else {
			b.WriteString("  摘要: （无摘要，仅基于标题事实提炼，禁止编造数字）\n")
		}
	}
	return b.String()
}

func formatSourceNames(sources []model.SourceRef) string {
	var parts []string
	for i, s := range sources {
		if i >= 4 {
			break
		}
		if s.Heat != nil && *s.Heat > 0 {
			parts = append(parts, fmt.Sprintf("%s(%d%s)", s.Name, *s.Heat, s.HeatUnit))
		} else {
			parts = append(parts, s.Name)
		}
	}
	return strings.Join(parts, " / ")
}
