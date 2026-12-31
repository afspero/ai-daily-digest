package llm

import (
	"context"
	"fmt"
	"os"
	"strings"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

type rawPeriodCurated struct {
	ExecutiveSummary string               `json:"executive_summary"`
	MacroTrends      []model.TrendInsight `json:"macro_trends"`
	PaperPicks       []struct {
		ID       string `json:"id"`
		Takeaway string `json:"takeaway"`
		Rating   int    `json:"rating"`
	} `json:"paper_picks"`
	IndustryPicks []struct {
		ID         string `json:"id"`
		EditorNote string `json:"editor_note"`
	} `json:"industry_picks"`
}

const periodSystemPrompt = `你是一位资深 AI 架构师兼研究主编，正在把过去一段时间（一周或一个月）的每日精选论文与行业情报，提炼为高含金量的「周期复盘报告（周报/月报）」。

写作红线：
- 只从候选池中挑选真正经得起时间检验的里程碑论文与行业事件，宁缺毋滥；
- 严格防幻觉：只使用候选池已有的短 ID（论文 WP01.. / 行业 WN01..），严禁输出或改写 URL，严禁编造未出现的实验指标或金额；
- 讲人话、有判断、禁套话：严禁出现“意义重大”“里程碑式”“颠覆性”“铺平了道路”“随着大模型的发展”“引爆全网”；
- 宏观趋势（macro_trends）必须跨事件串联，讲清这周/这月真正发生转移的技术范式、成本账或竞争格局，并绑定真实 evidence_ids；
- 只输出合法 JSON 对象。`

// CuratePeriod 从周期内已精选的论文池和行业池中，二次筛选生成周报或月报（带防幻觉回填与规则降级）。
func CuratePeriod(
	ctx context.Context,
	cfg config.Config,
	kind, periodID, title, startDate, endDate, updateTime string,
	sourceDays []string,
	paperPool []model.PaperItem,
	industryPool []model.IndustryItem,
	skipLLM bool,
) model.PeriodReport {
	paperTarget, indTarget := 10, 12
	periodLabel := "周报"
	if kind == "monthly" {
		paperTarget, indTarget = 14, 16
		periodLabel = "月报"
	}
	if len(paperPool) < paperTarget {
		paperTarget = len(paperPool)
	}
	if len(industryPool) < indTarget {
		indTarget = len(industryPool)
	}

	report := model.PeriodReport{
		SchemaVersion: "2.0",
		Kind:          kind,
		PeriodID:      periodID,
		Title:         title,
		StartDate:     startDate,
		EndDate:       endDate,
		SourceDays:    sourceDays,
		UpdateTime:    updateTime,
		Stats: model.PeriodStats{
			DaysCovered:       len(sourceDays),
			TotalPoolPapers:   len(paperPool),
			TotalPoolIndustry: len(industryPool),
		},
	}

	canUseLLM := !skipLLM && cfg.LLM.Enabled && strings.TrimSpace(cfg.LLM.APIKey) != ""
	if !canUseLLM {
		report.CuratedBy = "rule-fallback"
		fillPeriodFallback(&report, periodLabel, paperPool, industryPool, paperTarget, indTarget)
		return report
	}

	userPrompt := buildPeriodUserPrompt(periodLabel, periodID, startDate, endDate, len(sourceDays), paperTarget, indTarget, paperPool, industryPool)
	client := NewClient(cfg.LLM)
	var cur rawPeriodCurated
	if err := client.CompleteJSON(ctx, periodSystemPrompt, userPrompt, &cur); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️ %s LLM 策展失败（%v），自动回退规则模式。\n", periodLabel, err)
		report.CuratedBy = "rule-fallback"
		fillPeriodFallback(&report, periodLabel, paperPool, industryPool, paperTarget, indTarget)
		return report
	}

	applyPeriodBackfill(&report, paperPool, industryPool, cur)
	if len(report.TopPapers) == 0 && len(report.TopIndustry) == 0 {
		report.CuratedBy = "rule-fallback"
		fillPeriodFallback(&report, periodLabel, paperPool, industryPool, paperTarget, indTarget)
		return report
	}
	report.CuratedBy = "llm:" + cfg.LLM.Model
	report.Stats.SelectedPapers = len(report.TopPapers)
	report.Stats.SelectedIndustry = len(report.TopIndustry)
	return report
}

func buildPeriodUserPrompt(
	periodLabel, periodID, startDate, endDate string,
	daysCount, paperTarget, indTarget int,
	paperPool []model.PaperItem,
	industryPool []model.IndustryItem,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "请基于 %s ~ %s（%s %s，共汇总 %d 天日报）的精选条目，输出本期%s复盘：精选约 %d 篇最具代表性的论文 + 约 %d 条最关键的行业事件，并提炼 3–5 条跨事件宏观趋势。\n\n",
		startDate, endDate, periodLabel, periodID, daysCount, periodLabel, paperTarget, indTarget)

	b.WriteString("请严格按以下 JSON Schema 输出：\n")
	b.WriteString(`{
  "executive_summary": "110-200字周期复盘总评：点出本周期学术界与产业界最核心的 3 条演化主线",
  "macro_trends": [
    {
      "title": "10-22字宏观趋势判断标题",
      "body": "140-220字跨事件拆解，串联论文(WPxx)与行业事件(WNxx)，给出明确工程/研究判断",
      "evidence_ids": ["WP01", "WN02"]
    }
  ],
  "paper_picks": [
    {
      "id": "WP01",
      "takeaway": "结合本周期脉络的一句话复盘点评（25-65字，可优化原启发）",
      "rating": 5
    }
  ],
  "industry_picks": [
    {
      "id": "WN01",
      "editor_note": "结合本周期视角的一句话复盘判断（30-75字）"
    }
  ]
}
`)

	b.WriteString("\n=== 历史精选论文候选池 ===\n")
	for _, p := range paperPool {
		sub := ""
		if p.SubDirection != "" {
			sub = "/" + p.SubDirection
		}
		code := ""
		if p.CodeURL != "" {
			code = " | 含开源代码"
		}
		fmt.Fprintf(&b, "- **%s** (%s) [%s%s] ★%d%s\n  标题: %s (%s)\n  要点: %s | %s\n",
			p.ID, p.DigestDate, p.Direction, sub, p.Rating, code, p.TitleZH, p.Title, truncateRunes(p.Problem, 70), truncateRunes(p.Method, 110))
	}

	b.WriteString("\n=== 历史精选行业情报候选池 ===\n")
	for _, it := range industryPool {
		res := ""
		if it.ResonanceCount >= 2 {
			res = fmt.Sprintf(" | 🔥%d源共振", it.ResonanceCount)
		}
		fmt.Fprintf(&b, "- **%s** (%s) [%s] (%s%s)\n  标题: %s\n  摘要: %s\n",
			it.ID, it.DigestDate, it.Category, it.PrimarySource, res, it.Headline, truncateRunes(it.OneLiner, 120))
	}
	return b.String()
}

func applyPeriodBackfill(report *model.PeriodReport, paperPool []model.PaperItem, indPool []model.IndustryItem, cur rawPeriodCurated) {
	pMap := make(map[string]model.PaperItem, len(paperPool))
	for _, p := range paperPool {
		pMap[p.ID] = p
	}
	iMap := make(map[string]model.IndustryItem, len(indPool))
	for _, it := range indPool {
		iMap[it.ID] = it
	}

	validIDs := make(map[string]bool)

	seenP := make(map[string]bool)
	for _, pick := range cur.PaperPicks {
		id := strings.TrimSpace(pick.ID)
		if id == "" || seenP[id] {
			continue
		}
		base, ok := pMap[id]
		if !ok {
			fmt.Fprintf(os.Stderr, "⚠️ 周期复盘防幻觉拦截：跳过未知论文 ID %s\n", id)
			continue
		}
		seenP[id] = true
		validIDs[id] = true
		if t := strings.TrimSpace(pick.Takeaway); t != "" {
			base.Takeaway = t
		}
		if pick.Rating >= 3 && pick.Rating <= 5 {
			base.Rating = pick.Rating
		}
		report.TopPapers = append(report.TopPapers, base)
	}

	seenI := make(map[string]bool)
	for _, pick := range cur.IndustryPicks {
		id := strings.TrimSpace(pick.ID)
		if id == "" || seenI[id] {
			continue
		}
		base, ok := iMap[id]
		if !ok {
			fmt.Fprintf(os.Stderr, "⚠️ 周期复盘防幻觉拦截：跳过未知行业 ID %s\n", id)
			continue
		}
		seenI[id] = true
		validIDs[id] = true
		if note := strings.TrimSpace(pick.EditorNote); note != "" {
			base.EditorNote = note
		}
		report.TopIndustry = append(report.TopIndustry, base)
	}

	for _, tr := range cur.MacroTrends {
		var ev []string
		for _, eid := range tr.EvidenceIDs {
			eid = strings.TrimSpace(eid)
			if validIDs[eid] {
				ev = append(ev, eid)
			}
		}
		if strings.TrimSpace(tr.Title) != "" && strings.TrimSpace(tr.Body) != "" {
			report.MacroTrends = append(report.MacroTrends, model.TrendInsight{
				Title:       strings.TrimSpace(tr.Title),
				Body:        strings.TrimSpace(tr.Body),
				EvidenceIDs: ev,
			})
		}
	}

	report.ExecutiveSummary = strings.TrimSpace(cur.ExecutiveSummary)
}

func fillPeriodFallback(report *model.PeriodReport, periodLabel string, paperPool []model.PaperItem, indPool []model.IndustryItem, paperTarget, indTarget int) {
	if len(paperPool) > paperTarget {
		report.TopPapers = append([]model.PaperItem(nil), paperPool[:paperTarget]...)
	} else {
		report.TopPapers = append([]model.PaperItem(nil), paperPool...)
	}
	if len(indPool) > indTarget {
		report.TopIndustry = append([]model.IndustryItem(nil), indPool[:indTarget]...)
	} else {
		report.TopIndustry = append([]model.IndustryItem(nil), indPool...)
	}
	report.ExecutiveSummary = fmt.Sprintf(
		"本期%s汇总了 %s 至 %s 共 %d 天日报，从 %d 篇历史精选论文与 %d 条行业情报中筛选出 %d 篇高星/高共振论文与 %d 条重点行业事件（规则降级模式）。",
		periodLabel, report.StartDate, report.EndDate, len(report.SourceDays),
		len(paperPool), len(indPool), len(report.TopPapers), len(report.TopIndustry),
	)
	report.Stats.SelectedPapers = len(report.TopPapers)
	report.Stats.SelectedIndustry = len(report.TopIndustry)
}
