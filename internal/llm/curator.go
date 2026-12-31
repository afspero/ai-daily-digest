package llm

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/dedup"
	"daily-digest/internal/model"
)

var bannedCliches = []string{
	"意义重大", "里程碑式", "颠覆性", "铺平了道路", "随着大模型的发展",
	"生态建设加速", "资本市场看好相关领域", "值得关注的重要动态", "引爆全网",
}

type rawPaperCurated struct {
	PaperOverview string `json:"paper_overview"`
	MustReadIDs   []string `json:"must_read_ids"`
	PaperTrends   []model.TrendInsight `json:"paper_trends"`
	Papers        []struct {
		ID           string `json:"id"`
		Direction    string `json:"direction"`
		SubDirection string `json:"sub_direction"`
		TitleZH      string `json:"title_zh"`
		Problem      string `json:"problem"`
		Method       string `json:"method"`
		KeyResult    string `json:"key_result"`
		Takeaway     string `json:"takeaway"`
		Rating       int    `json:"rating"`
	} `json:"papers"`
}

type rawIndustryCurated struct {
	IndustryTake string               `json:"industry_take"`
	TopPicks     []string             `json:"top_picks"`
	Insights     []model.TrendInsight `json:"insights"`
	Items        []struct {
		ID         string `json:"id"`
		Category   string `json:"category"`
		Headline   string `json:"headline"`
		OneLiner   string `json:"one_liner"`
		EditorNote string `json:"editor_note"`
	} `json:"items"`
}

// Curate 执行双轨 AI 策展与短 ID 防幻觉回填；无 API Key 或 skipLLM 时优雅降级到规则策展。
func Curate(ctx context.Context, cfg config.Config, bundle model.CandidatesBundle, skipLLM bool) model.DailyDigest {
	parentOrder, subByParent, subToParent := buildHierarchy(cfg.Focus.PaperTopics)
	digest := model.DailyDigest{
		SchemaVersion:      "2.0",
		Date:               bundle.Date,
		Weekday:            weekdayZH(bundle.Date),
		UpdateTime:         bundle.UpdateTime,
		PaperDirections:    parentOrder,
		IndustryCategories: dedup.IndustryCategories,
		PaperStats:         bundle.PaperStats,
		IndustryStats:      bundle.IndustryStats,
		OKSources:          bundle.OKSources,
		TotalSources:       bundle.TotalSources,
		SourcesTelemetry:   bundle.Sources,
	}

	canUseLLM := !skipLLM && cfg.LLM.Enabled && strings.TrimSpace(cfg.LLM.APIKey) != ""
	if !canUseLLM {
		if !skipLLM && cfg.LLM.Enabled {
			fmt.Fprintln(os.Stderr, "⚠️ 未检测到 LLM_API_KEY，自动切换为规则降级模式（rule-fallback）生成双轨日报。")
		}
		digest.CuratedBy = "rule-fallback"
		fillPapersFallback(&digest, bundle.Papers, cfg.Limits.PaperSelectedTarget, subToParent)
		fillIndustryFallback(&digest, bundle.Industry, cfg.Limits.IndustrySelectedTarget)
		digest.PaperStats.SelectedCount = len(digest.Papers)
		digest.IndustryStats.SelectedCount = len(digest.IndustryItems)
		return digest
	}

	client := NewClient(cfg.LLM)
	var wg sync.WaitGroup
	var paperCur rawPaperCurated
	var industryCur rawIndustryCurated
	var paperErr, industryErr error

	if len(bundle.Papers) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sysPrompt := buildPaperSystemPrompt(parentOrder, subByParent)
			userPrompt := buildPaperUserPrompt(bundle.Date, cfg.Limits.PaperSelectedTarget, cfg.Limits.PaperMustReadMin, cfg.Limits.PaperMustReadMax, parentOrder, bundle.Papers)
			paperErr = client.CompleteJSON(ctx, sysPrompt, userPrompt, &paperCur)
		}()
	}

	if len(bundle.Industry) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			userPrompt := buildIndustryUserPrompt(bundle.Date, cfg.Limits.IndustrySelectedTarget, cfg.Limits.IndustryTopPickMin, cfg.Limits.IndustryTopPickMax, bundle.Industry)
			industryErr = client.CompleteJSON(ctx, industrySystemPrompt, userPrompt, &industryCur)
		}()
	}
	wg.Wait()

	usedLLM := false
	if paperErr == nil && len(paperCur.Papers) > 0 {
		usedLLM = true
		applyPaperBackfillBounds(&digest, bundle.Papers, paperCur, parentOrder, subToParent, cfg.Limits.PaperMustReadMin, cfg.Limits.PaperMustReadMax)
	} else {
		if paperErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️ 论文轨 LLM 策展失败（%v），自动回退规则模式。\n", paperErr)
		}
		fillPapersFallback(&digest, bundle.Papers, cfg.Limits.PaperSelectedTarget, subToParent)
	}

	if industryErr == nil && len(industryCur.Items) > 0 {
		usedLLM = true
		applyIndustryBackfillBounds(&digest, bundle.Industry, industryCur, cfg.Limits.IndustryTopPickMin, cfg.Limits.IndustryTopPickMax)
	} else {
		if industryErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️ 行业轨 LLM 策展失败（%v），自动回退规则模式。\n", industryErr)
		}
		fillIndustryFallback(&digest, bundle.Industry, cfg.Limits.IndustrySelectedTarget)
	}

	if usedLLM {
		digest.CuratedBy = "llm:" + cfg.LLM.Model
	} else {
		digest.CuratedBy = "rule-fallback"
	}
	digest.PaperStats.SelectedCount = len(digest.Papers)
	digest.IndustryStats.SelectedCount = len(digest.IndustryItems)
	warnCliches(digest)
	return digest
}

func applyPaperBackfill(digest *model.DailyDigest, candidates []model.Candidate, cur rawPaperCurated, allowedParents []string, subToParent map[string]string) {
	applyPaperBackfillBounds(digest, candidates, cur, allowedParents, subToParent, 4, 6)
}

func applyPaperBackfillBounds(digest *model.DailyDigest, candidates []model.Candidate, cur rawPaperCurated, allowedParents []string, subToParent map[string]string, mustMin, mustMax int) {
	if mustMin <= 0 {
		mustMin = 4
	}
	if mustMax < mustMin {
		mustMax = mustMin
	}
	candMap := make(map[string]model.Candidate, len(candidates))
	for _, c := range candidates {
		candMap[c.ID] = c
	}
	validParent := make(map[string]bool, len(allowedParents))
	for _, d := range allowedParents {
		validParent[d] = true
	}

	mustSet := make(map[string]bool)
	for _, id := range cur.MustReadIDs {
		mustSet[strings.TrimSpace(id)] = true
	}

	seen := make(map[string]bool)
	byID := make(map[string]model.PaperItem)
	var items []model.PaperItem

	for _, rp := range cur.Papers {
		id := strings.TrimSpace(rp.ID)
		if id == "" || seen[id] {
			continue
		}
		base, ok := candMap[id]
		if !ok {
			fmt.Fprintf(os.Stderr, "⚠️ 防幻觉拦截：跳过未知论文 ID %s\n", id)
			continue
		}
		seen[id] = true

		dir := strings.TrimSpace(rp.Direction)
		subDir := strings.TrimSpace(rp.SubDirection)

		// 若模型把二级方向写到了 direction 字段里，自动归并到其对应一级主域
		if p, ok := subToParent[dir]; ok {
			if subDir == "" {
				subDir = dir
			}
			dir = p
		}
		if !validParent[dir] {
			if p, ok := subToParent[subDir]; ok {
				dir = p
			} else if p, ok := subToParent[base.SuggestedCategory]; ok {
				dir = p
				if subDir == "" {
					subDir = base.SuggestedCategory
				}
			} else {
				dir = "其他前沿"
			}
		}
		if subDir == "" && base.SuggestedCategory != dir && base.SuggestedCategory != "其他前沿" {
			subDir = base.SuggestedCategory
		}
		if subDir == dir {
			subDir = ""
		}

		rating := rp.Rating
		if rating < 3 || rating > 5 {
			rating = 4
		}
		isMust := mustSet[id]
		if isMust && rating < 5 {
			rating = 5
		}

		item := model.PaperItem{
			ID:             id,
			Direction:      dir,
			SubDirection:   subDir,
			Title:          base.Title,
			TitleZH:        firstNonEmpty(strings.TrimSpace(rp.TitleZH), base.Title),
			Problem:        strings.TrimSpace(rp.Problem),
			Method:         firstNonEmpty(strings.TrimSpace(rp.Method), base.Summary),
			KeyResult:      strings.TrimSpace(rp.KeyResult),
			Takeaway:       strings.TrimSpace(rp.Takeaway),
			Rating:         rating,
			IsMustRead:     isMust,
			ArxivID:        base.ArxivID,
			Authors:        base.Authors,
			PrimaryURL:     base.PrimaryURL,
			CodeURL:        base.CodeURL,
			PrimarySource:  base.PrimarySource,
			HeatBadge:      base.HeatBadge,
			ResonanceCount: base.ResonanceCount,
			FocusHits:      base.FocusHits,
			Sources:        base.Sources,
		}
		items = append(items, item)
		byID[id] = item
	}

	if len(items) == 0 {
		fillPapersFallback(digest, candidates, 16, subToParent)
		return
	}

	var mustReads []model.PaperItem
	mustSeen := make(map[string]bool)
	for _, id := range cur.MustReadIDs {
		id = strings.TrimSpace(id)
		if it, ok := byID[id]; ok && !mustSeen[id] {
			it.IsMustRead = true
			mustReads = append(mustReads, it)
			mustSeen[id] = true
		}
	}
	for _, it := range items {
		if len(mustReads) >= mustMin {
			break
		}
		if !mustSeen[it.ID] {
			it.IsMustRead = true
			mustReads = append(mustReads, it)
			mustSeen[it.ID] = true
		}
	}
	if len(mustReads) > mustMax {
		mustReads = mustReads[:mustMax]
	}

	var trends []model.TrendInsight
	for _, tr := range cur.PaperTrends {
		var validEv []string
		for _, eid := range tr.EvidenceIDs {
			eid = strings.TrimSpace(eid)
			if _, ok := byID[eid]; ok {
				validEv = append(validEv, eid)
			}
		}
		if strings.TrimSpace(tr.Title) != "" && strings.TrimSpace(tr.Body) != "" {
			trends = append(trends, model.TrendInsight{
				Title:       strings.TrimSpace(tr.Title),
				Body:        strings.TrimSpace(tr.Body),
				EvidenceIDs: validEv,
			})
		}
	}

	digest.PaperOverview = strings.TrimSpace(cur.PaperOverview)
	digest.PaperMustReads = mustReads
	digest.PaperTrends = trends
	digest.Papers = items
}

func applyIndustryBackfill(digest *model.DailyDigest, candidates []model.Candidate, cur rawIndustryCurated) {
	applyIndustryBackfillBounds(digest, candidates, cur, 4, 6)
}

func applyIndustryBackfillBounds(digest *model.DailyDigest, candidates []model.Candidate, cur rawIndustryCurated, topMin, topMax int) {
	if topMin <= 0 {
		topMin = 4
	}
	if topMax < topMin {
		topMax = topMin
	}
	candMap := make(map[string]model.Candidate, len(candidates))
	for _, c := range candidates {
		candMap[c.ID] = c
	}
	validCat := make(map[string]bool, len(dedup.IndustryCategories))
	for _, c := range dedup.IndustryCategories {
		validCat[c] = true
	}

	seen := make(map[string]bool)
	byID := make(map[string]model.IndustryItem)
	var items []model.IndustryItem

	for _, ri := range cur.Items {
		id := strings.TrimSpace(ri.ID)
		if id == "" || seen[id] {
			continue
		}
		base, ok := candMap[id]
		if !ok {
			fmt.Fprintf(os.Stderr, "⚠️ 防幻觉拦截：跳过未知行业 ID %s\n", id)
			continue
		}
		seen[id] = true

		cat := strings.TrimSpace(ri.Category)
		if !validCat[cat] {
			cat = base.SuggestedCategory
		}
		if !validCat[cat] {
			cat = "行业动态"
		}
		item := model.IndustryItem{
			ID:             id,
			Category:       cat,
			Headline:       firstNonEmpty(strings.TrimSpace(ri.Headline), base.Title),
			OneLiner:       firstNonEmpty(strings.TrimSpace(ri.OneLiner), base.Summary),
			EditorNote:     strings.TrimSpace(ri.EditorNote),
			PrimaryURL:     base.PrimaryURL,
			PrimarySource:  base.PrimarySource,
			Tier:           base.Tier,
			Author:         base.Author,
			ResonanceCount: base.ResonanceCount,
			HeatBadge:      base.HeatBadge,
			FocusHits:      base.FocusHits,
			Sources:        base.Sources,
		}
		items = append(items, item)
		byID[id] = item
	}

	if len(items) == 0 {
		fillIndustryFallback(digest, candidates, 24)
		return
	}

	var topPicks []model.IndustryItem
	topSeen := make(map[string]bool)
	for _, id := range cur.TopPicks {
		id = strings.TrimSpace(id)
		if it, ok := byID[id]; ok && !topSeen[id] {
			topPicks = append(topPicks, it)
			topSeen[id] = true
		}
	}
	for _, it := range items {
		if len(topPicks) >= topMin {
			break
		}
		if !topSeen[it.ID] {
			topPicks = append(topPicks, it)
			topSeen[it.ID] = true
		}
	}
	if len(topPicks) > topMax {
		topPicks = topPicks[:topMax]
	}

	var insights []model.TrendInsight
	for _, ins := range cur.Insights {
		var validEv []string
		for _, eid := range ins.EvidenceIDs {
			eid = strings.TrimSpace(eid)
			if _, ok := byID[eid]; ok {
				validEv = append(validEv, eid)
			}
		}
		if strings.TrimSpace(ins.Title) != "" && strings.TrimSpace(ins.Body) != "" {
			insights = append(insights, model.TrendInsight{
				Title:       strings.TrimSpace(ins.Title),
				Body:        strings.TrimSpace(ins.Body),
				EvidenceIDs: validEv,
			})
		}
	}

	digest.IndustryTake = strings.TrimSpace(cur.IndustryTake)
	digest.IndustryTopPicks = topPicks
	digest.IndustryInsights = insights
	digest.IndustryItems = items
}

func fillPapersFallback(digest *model.DailyDigest, candidates []model.Candidate, target int, subToParent map[string]string) {
	if target <= 0 {
		target = 15
	}
	limit := len(candidates)
	if limit > target {
		limit = target
	}
	var items []model.PaperItem
	for i := 0; i < limit; i++ {
		c := candidates[i]
		isMust := i < 3
		rating := 4
		if isMust {
			rating = 5
		}
		dir := c.SuggestedCategory
		subDir := ""
		if p, ok := subToParent[dir]; ok && p != dir {
			subDir = dir
			dir = p
		}
		items = append(items, model.PaperItem{
			ID:             c.ID,
			Direction:      dir,
			SubDirection:   subDir,
			Title:          c.Title,
			TitleZH:        c.Title,
			Method:         c.Summary,
			Rating:         rating,
			IsMustRead:     isMust,
			ArxivID:        c.ArxivID,
			Authors:        c.Authors,
			PrimaryURL:     c.PrimaryURL,
			CodeURL:        c.CodeURL,
			PrimarySource:  c.PrimarySource,
			HeatBadge:      c.HeatBadge,
			ResonanceCount: c.ResonanceCount,
			FocusHits:      c.FocusHits,
			Sources:        c.Sources,
		})
	}
	digest.Papers = items
	if len(items) >= 3 {
		digest.PaperMustReads = items[:3]
	} else {
		digest.PaperMustReads = items
	}
	digest.PaperOverview = fmt.Sprintf("今日共抓取去重 %d 篇候选论文，按方向匹配度、社区热度与跨源共振精选 %d 篇（当前为规则降级模式，配置 LLM_API_KEY 后将自动生成中文深度拆解与趋势研判）。", len(candidates), len(items))
}

func fillIndustryFallback(digest *model.DailyDigest, candidates []model.Candidate, target int) {
	if target <= 0 {
		target = 30
	}
	limit := len(candidates)
	if limit > target {
		limit = target
	}
	var items []model.IndustryItem
	for i := 0; i < limit; i++ {
		c := candidates[i]
		items = append(items, model.IndustryItem{
			ID:             c.ID,
			Category:       c.SuggestedCategory,
			Headline:       c.Title,
			OneLiner:       c.Summary,
			PrimaryURL:     c.PrimaryURL,
			PrimarySource:  c.PrimarySource,
			Tier:           c.Tier,
			Author:         c.Author,
			ResonanceCount: c.ResonanceCount,
			HeatBadge:      c.HeatBadge,
			FocusHits:      c.FocusHits,
			Sources:        c.Sources,
		})
	}
	digest.IndustryItems = items
	if len(items) >= 4 {
		digest.IndustryTopPicks = items[:4]
	} else {
		digest.IndustryTopPicks = items
	}
	digest.IndustryTake = fmt.Sprintf("今日共去重聚类 %d 条行业情报，按方向相关性与多源共振精选 %d 条（当前为规则降级模式，配置 LLM_API_KEY 后将自动输出趋势判断与一线短评）。", len(candidates), len(items))
}

func buildHierarchy(topics []config.PaperTopic) ([]string, map[string][]string, map[string]string) {
	var parents []string
	seenParent := make(map[string]bool)
	subByParent := make(map[string][]string)
	subToParent := make(map[string]string)

	for _, t := range topics {
		lbl := strings.TrimSpace(t.Label)
		if lbl == "" {
			continue
		}
		parent := strings.TrimSpace(t.Parent)
		if parent == "" {
			parent = lbl
		}
		if !seenParent[parent] {
			parents = append(parents, parent)
			seenParent[parent] = true
		}
		if parent != lbl {
			subByParent[parent] = append(subByParent[parent], lbl)
			subToParent[lbl] = parent
		}
	}
	if !seenParent["其他前沿"] {
		parents = append(parents, "其他前沿")
	}
	return parents, subByParent, subToParent
}

func weekdayZH(dateStr string) string {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return ""
	}
	names := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return names[t.Weekday()]
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func warnCliches(d model.DailyDigest) {
	var sb strings.Builder
	sb.WriteString(d.PaperOverview)
	sb.WriteString(d.IndustryTake)
	for _, t := range d.PaperTrends {
		sb.WriteString(t.Title + t.Body)
	}
	for _, t := range d.IndustryInsights {
		sb.WriteString(t.Title + t.Body)
	}
	text := sb.String()
	var hits []string
	for _, w := range bannedCliches {
		if strings.Contains(text, w) {
			hits = append(hits, w)
		}
	}
	if len(hits) > 0 {
		fmt.Fprintf(os.Stderr, "⚠️ 文风提示：检测到套话词 %v\n", hits)
	}
}
