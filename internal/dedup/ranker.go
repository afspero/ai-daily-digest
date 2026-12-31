package dedup

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

// IndustryCategories 标准 9 大行业分类（与前端展示顺序一致）。
var IndustryCategories = []string{
	"科研进展",
	"技术突破",
	"产品发布",
	"融资并购",
	"开源工具",
	"重磅观点",
	"行业动态",
	"政策监管",
	"产业观察",
}

type categoryRule struct {
	Name     string
	Keywords []string
	Weight   int
}

var industryRules = []categoryRule{
	{"科研进展", []string{"arxiv", "nature", "science", "neurips", "icml", "iclr", "cvpr", "aaai", "论文", "学术", "研究团队", "实验室", "基准测试", "benchmark", "定理"}, 2},
	{"融资并购", []string{"融资", "领投", "跟投", "估值", "收购", "并购", "ipo", "上市", "亿美元", "亿元", "万美金", "种子轮", "天使轮", "a轮", "b轮", "c轮", "战略投资"}, 3},
	{"开源工具", []string{"开源", "github", "hugging face", "huggingface", "apache-2.0", "mit许可", "仓库", "repo", "sdk", "cli", "框架", "工具库", "stars"}, 2},
	{"政策监管", []string{"法案", "监管", "合规", "起诉", "诉讼", "反垄断", "禁令", "版权", "网信办", "欧盟", "安全审查", "白宫", "立法", "政策", "水印", "深度伪造监管"}, 3},
	{"产品发布", []string{"发布", "推出", "上线", "新版", "公测", "内测", "app", "助手", "硬件", "眼镜", "订阅", "api开放", "正式版"}, 1},
	{"技术突破", []string{"架构", "推理", "训练", "算子", "量化", "上下文", "kv cache", "注意力", "强化学习", "rlhf", "grpo", "vla", "多模态", "吞吐", "延迟", "sota", "世界模型", "自进化", "伪造检测"}, 2},
	{"重磅观点", []string{"访谈", "播客", "对谈", "预测", "警告", "直言", "观点", "karpathy", "altman", "lecun", "hassabis", "amodei", "黄仁勋", "创始人谈"}, 2},
	{"产业观察", []string{"产业链", "商业化", "竞争格局", "护城河", "生态", "转型", "趋势分析", "深度", "复盘", "算力中心", "国产芯片"}, 1},
	{"行业动态", []string{"财报", "营收", "合作", "签约", "组织架构", "高管", "离职", "扩招", "裁员", "用户数", "月活", "arr"}, 1},
}

// unionFind 轻量并查集实现。
type unionFind struct {
	parent []int
}

func newUnionFind(n int) *unionFind {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return &unionFind{parent: p}
}

func (u *unionFind) find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *unionFind) union(a, b int) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.parent[rb] = ra
	}
}

// ClusterAndRankPapers 论文轨去重聚类（优先按 arXiv ID 合并，其次 URL 与标题相似度）并按用户关注方向打分。
func ClusterAndRankPapers(raw []model.RawEntry, topics []config.PaperTopic, blockedWords []string, now time.Time) ([]model.Candidate, model.TrackStats) {
	visible, blocked := filterBlocked(raw, blockedWords)
	stats := model.TrackStats{
		RawArticles:     len(raw),
		BlockedFiltered: blocked,
	}
	if len(visible) == 0 {
		return nil, stats
	}

	normHeats := normalizeSourceHeats(visible)
	n := len(visible)
	uf := newUnionFind(n)
	tokenSets := make([]map[string]struct{}, n)
	for i, it := range visible {
		tokenSets[i] = Tokenize(it.Title)
	}

	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			same := false
			if visible[i].ArxivID != "" && visible[i].ArxivID == visible[j].ArxivID {
				same = true
			} else if visible[i].URL != "" && visible[i].URL == visible[j].URL {
				same = true
			} else if jac, inter := Jaccard(tokenSets[i], tokenSets[j]); inter >= 3 && jac >= 0.50 {
				same = true
			}
			if same {
				uf.union(i, j)
			}
		}
	}

	buckets := make(map[int][]int)
	for i := 0; i < n; i++ {
		r := uf.find(i)
		buckets[r] = append(buckets[r], i)
	}

	var clusters []model.Candidate
	for _, memberIndices := range buckets {
		sort.Slice(memberIndices, func(a, b int) bool {
			ia, ib := memberIndices[a], memberIndices[b]
			ea, eb := visible[ia], visible[ib]
			// 论文轨优先 HF Daily Papers（带 upvotes），其次摘要最全、排名靠前
			hfA := boolInt(ea.SourceID == "hf-papers")
			hfB := boolInt(eb.SourceID == "hf-papers")
			if hfA != hfB {
				return hfA > hfB
			}
			if normHeats[ia] != normHeats[ib] {
				return normHeats[ia] > normHeats[ib]
			}
			if len(ea.Summary) != len(eb.Summary) {
				return len(ea.Summary) > len(eb.Summary)
			}
			return ea.Rank < eb.Rank
		})

		rep := visible[memberIndices[0]]
		bestSummary := rep.Summary
		arxivID := rep.ArxivID
		codeURL := rep.CodeURL
		authors := rep.Authors
		bestDate := rep.Date
		seenSources := make(map[string]model.SourceRef)
		var orderedSources []model.SourceRef
		maxNormHeat := 0.0
		heatBadge := ""

		for _, idx := range memberIndices {
			m := visible[idx]
			if len(m.Summary) > len(bestSummary) {
				bestSummary = m.Summary
			}
			if arxivID == "" && m.ArxivID != "" {
				arxivID = m.ArxivID
			}
			if codeURL == "" && m.CodeURL != "" {
				codeURL = m.CodeURL
			}
			if len(m.Authors) > len(authors) {
				authors = m.Authors
			}
			if bestDate == "" && m.Date != "" {
				bestDate = m.Date
			}
			if normHeats[idx] > maxNormHeat {
				maxNormHeat = normHeats[idx]
			}
			if heatBadge == "" && m.Heat != nil && *m.Heat > 0 {
				heatBadge = formatHeat(*m.Heat, m.HeatUnit)
			}
			if _, ok := seenSources[m.SourceName]; !ok {
				ref := model.SourceRef{
					SourceID: m.SourceID,
					Name:     m.SourceName,
					URL:      m.URL,
					Heat:     m.Heat,
					HeatUnit: m.HeatUnit,
					Tier:     m.Tier,
				}
				seenSources[m.SourceName] = ref
				orderedSources = append(orderedSources, ref)
			}
		}

		// 如果有 arXiv ID 且来源里没有 arXiv 链接，自动补充一个标准 arXiv 链接供跳转
		primaryURL := rep.URL
		if arxivID != "" && !strings.Contains(primaryURL, "huggingface.co") {
			primaryURL = "https://arxiv.org/abs/" + arxivID
		}

		// 计算方向相关性（匹配 6 大用户论文方向）
		blobLower := strings.ToLower(rep.Title + " " + bestSummary)
		bestDir := "其他前沿"
		bestRel := 0.0
		var matchedDirs []string
		for _, topic := range topics {
			hits := 0
			for _, kw := range topic.Keywords {
				k := strings.ToLower(strings.TrimSpace(kw))
				if k != "" && strings.Contains(blobLower, k) {
					hits++
				}
			}
			if hits > 0 {
				matchedDirs = append(matchedDirs, topic.Label)
				// 命中 1 个核心词 0.65，2 个 0.85，>=3 个 1.0
				rel := math.Min(1.0, 0.45+0.20*float64(hits))
				if rel > bestRel {
					bestRel = rel
					bestDir = topic.Label
				}
			}
		}

		fresh := computeFreshness(bestDate, now, 14.0)
		resCount := len(orderedSources)
		resBonus := math.Min(0.24, 0.08*float64(resCount-1))
		// 论文轨权重：方向相关性 0.50 + 热度(HF upvotes) 0.25 + 新鲜度 0.25 + 多源共振加成
		score := round4(0.50*bestRel + 0.25*maxNormHeat + 0.25*fresh + resBonus)

		clusters = append(clusters, model.Candidate{
			Track:             "paper",
			Title:             rep.Title,
			Summary:           bestSummary,
			PrimaryURL:        primaryURL,
			PrimarySource:     rep.SourceName,
			Tier:              "papers",
			Author:            strings.Join(authors, ", "),
			Authors:           authors,
			ArxivID:           arxivID,
			CodeURL:           codeURL,
			Date:              bestDate,
			SuggestedCategory: bestDir,
			ResonanceCount:    resCount,
			Sources:           orderedSources,
			FocusHits:         limitStrings(matchedDirs, 3),
			HeatBadge:         heatBadge,
			Score:             score,
			ScoreParts: model.ScoreParts{
				Relevance:      round3(bestRel),
				Freshness:      round3(fresh),
				Heat:           round3(maxNormHeat),
				ResonanceBonus: round3(resBonus),
			},
		})
	}

	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].Score != clusters[j].Score {
			return clusters[i].Score > clusters[j].Score
		}
		return clusters[i].ResonanceCount > clusters[j].ResonanceCount
	})
	for i := range clusters {
		clusters[i].ID = fmt.Sprintf("P%03d", i+1)
		if clusters[i].ResonanceCount >= 2 {
			stats.MultiSourceClusters++
		}
	}
	stats.UniqueClusters = len(clusters)
	return clusters, stats
}

// ClusterAndRankIndustry 行业轨并查集跨源去重与三维加权打分（复刻并强化 adong-ai-daily 算法）。
func ClusterAndRankIndustry(raw []model.RawEntry, focusTopics []string, blockedWords []string, now time.Time) ([]model.Candidate, model.TrackStats) {
	visible, blocked := filterBlocked(raw, blockedWords)
	stats := model.TrackStats{
		RawArticles:     len(raw),
		BlockedFiltered: blocked,
	}
	if len(visible) == 0 {
		return nil, stats
	}

	normHeats := normalizeSourceHeats(visible)
	n := len(visible)
	uf := newUnionFind(n)
	tokenSets := make([]map[string]struct{}, n)
	for i, it := range visible {
		tokenSets[i] = Tokenize(it.Title)
	}

	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			same := false
			if visible[i].URL != "" && visible[i].URL == visible[j].URL {
				same = true
			} else if jac, inter := Jaccard(tokenSets[i], tokenSets[j]); inter >= 2 && jac >= 0.45 {
				same = true
			}
			if same {
				uf.union(i, j)
			}
		}
	}

	buckets := make(map[int][]int)
	for i := 0; i < n; i++ {
		r := uf.find(i)
		buckets[r] = append(buckets[r], i)
	}

	type topicTok struct {
		raw    string
		tokens map[string]struct{}
	}
	var parsedTopics []topicTok
	for _, t := range focusTopics {
		ts := strings.TrimSpace(t)
		if ts != "" {
			parsedTopics = append(parsedTopics, topicTok{raw: ts, tokens: Tokenize(ts)})
		}
	}

	var clusters []model.Candidate
	for _, memberIndices := range buckets {
		sort.Slice(memberIndices, func(a, b int) bool {
			ia, ib := memberIndices[a], memberIndices[b]
			ea, eb := visible[ia], visible[ib]
			sumA, sumB := boolInt(len([]rune(ea.Summary)) >= 30), boolInt(len([]rune(eb.Summary)) >= 30)
			if sumA != sumB {
				return sumA > sumB
			}
			authA := boolInt(ea.Tier == "official" || ea.Tier == "papers" || ea.Tier == "builders")
			authB := boolInt(eb.Tier == "official" || eb.Tier == "papers" || eb.Tier == "builders")
			if authA != authB {
				return authA > authB
			}
			if normHeats[ia] != normHeats[ib] {
				return normHeats[ia] > normHeats[ib]
			}
			return ea.Rank < eb.Rank
		})

		rep := visible[memberIndices[0]]
		bestSummary := rep.Summary
		seenSources := make(map[string]model.SourceRef)
		var orderedSources []model.SourceRef
		maxNormHeat := 0.0
		heatBadge := ""

		for _, idx := range memberIndices {
			m := visible[idx]
			if len(m.Summary) > len(bestSummary) {
				bestSummary = m.Summary
			}
			if normHeats[idx] > maxNormHeat {
				maxNormHeat = normHeats[idx]
			}
			if heatBadge == "" && m.Heat != nil && *m.Heat > 0 {
				heatBadge = formatHeat(*m.Heat, m.HeatUnit)
			}
			if _, ok := seenSources[m.SourceName]; !ok {
				ref := model.SourceRef{
					SourceID: m.SourceID,
					Name:     m.SourceName,
					URL:      m.URL,
					Heat:     m.Heat,
					HeatUnit: m.HeatUnit,
					Tier:     m.Tier,
				}
				seenSources[m.SourceName] = ref
				orderedSources = append(orderedSources, ref)
			}
		}

		blobText := rep.Title + " " + bestSummary
		haveTokens := Tokenize(blobText)
		lowerBlob := strings.ToLower(blobText)

		var matchedTopics []string
		bestRel := 0.0
		for _, pt := range parsedTopics {
			if len(pt.tokens) == 0 {
				if strings.Contains(lowerBlob, strings.ToLower(pt.raw)) {
					matchedTopics = append(matchedTopics, pt.raw)
					bestRel = math.Max(bestRel, 1.0)
				}
				continue
			}
			hitN := 0
			for tok := range pt.tokens {
				if TokenFound(tok, haveTokens) {
					hitN++
				}
			}
			share := float64(hitN) / float64(len(pt.tokens))
			if share >= 0.5 {
				matchedTopics = append(matchedTopics, pt.raw)
				bestRel = math.Max(bestRel, share)
			}
		}

		fresh := computeFreshness(rep.Date, now, 30.0)
		resCount := len(orderedSources)
		resBonus := math.Min(0.24, 0.08*float64(resCount-1))
		score := round4(0.65*bestRel + 0.25*fresh + 0.10*maxNormHeat + resBonus)
		category := inferIndustryCategory(rep.Title, bestSummary, rep.Tier, rep.SourceName)

		clusters = append(clusters, model.Candidate{
			Track:             "industry",
			Title:             rep.Title,
			Summary:           bestSummary,
			PrimaryURL:        rep.URL,
			PrimarySource:     rep.SourceName,
			Tier:              rep.Tier,
			Author:            rep.Author,
			Role:              rep.Role,
			Date:              rep.Date,
			SuggestedCategory: category,
			ResonanceCount:    resCount,
			Sources:           orderedSources,
			FocusHits:         limitStrings(matchedTopics, 4),
			HeatBadge:         heatBadge,
			Score:             score,
			ScoreParts: model.ScoreParts{
				Relevance:      round3(bestRel),
				Freshness:      round3(fresh),
				Heat:           round3(maxNormHeat),
				ResonanceBonus: round3(resBonus),
			},
		})
	}

	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].Score != clusters[j].Score {
			return clusters[i].Score > clusters[j].Score
		}
		return clusters[i].ResonanceCount > clusters[j].ResonanceCount
	})
	for i := range clusters {
		clusters[i].ID = fmt.Sprintf("N%03d", i+1)
		if clusters[i].ResonanceCount >= 2 {
			stats.MultiSourceClusters++
		}
	}
	stats.UniqueClusters = len(clusters)
	return clusters, stats
}

func inferIndustryCategory(title, summary, tier, sourceName string) string {
	text := strings.ToLower(title + " " + summary)
	scores := make(map[string]int, len(industryRules))
	for _, r := range industryRules {
		scores[r.Name] = 0
	}
	switch {
	case tier == "papers" || sourceName == "智源社区":
		scores["科研进展"] += 3
	case tier == "opensource" || sourceName == "HelloGitHub" || sourceName == "GitHub Trending":
		scores["开源工具"] += 4
	case tier == "builders":
		scores["重磅观点"] += 3
	}
	for _, r := range industryRules {
		for _, kw := range r.Keywords {
			if strings.Contains(text, kw) {
				scores[r.Name] += r.Weight
			}
		}
	}
	bestCat := "行业动态"
	bestScore := 0
	for _, r := range industryRules {
		if scores[r.Name] > bestScore {
			bestScore = scores[r.Name]
			bestCat = r.Name
		}
	}
	return bestCat
}

func filterBlocked(raw []model.RawEntry, blockedWords []string) ([]model.RawEntry, int) {
	var cleanBlocked []string
	for _, w := range blockedWords {
		if lw := strings.ToLower(strings.TrimSpace(w)); lw != "" {
			cleanBlocked = append(cleanBlocked, lw)
		}
	}
	visible := make([]model.RawEntry, 0, len(raw))
	blocked := 0
	for _, e := range raw {
		blob := strings.ToLower(e.Title + " " + e.Summary)
		hit := false
		for _, w := range cleanBlocked {
			if strings.Contains(blob, w) {
				hit = true
				break
			}
		}
		if hit {
			blocked++
			continue
		}
		visible = append(visible, e)
	}
	return visible, blocked
}

func normalizeSourceHeats(entries []model.RawEntry) []float64 {
	bySource := make(map[string][]int)
	for i, e := range entries {
		bySource[e.SourceID] = append(bySource[e.SourceID], i)
	}
	out := make([]float64, len(entries))
	for _, indices := range bySource {
		logs := make([]float64, len(indices))
		hasVal := make([]bool, len(indices))
		lo, hi := math.Inf(1), math.Inf(-1)
		count := 0
		for k, idx := range indices {
			if entries[idx].Heat != nil && *entries[idx].Heat >= 0 {
				v := math.Log1p(float64(*entries[idx].Heat))
				logs[k] = v
				hasVal[k] = true
				if v < lo {
					lo = v
				}
				if v > hi {
					hi = v
				}
				count++
			}
		}
		if count == 0 {
			continue
		}
		for k, idx := range indices {
			if !hasVal[k] {
				continue
			}
			if hi > lo {
				out[idx] = (logs[k] - lo) / (hi - lo)
			} else {
				out[idx] = 0.5
			}
		}
	}
	return out
}

func computeFreshness(isoDate string, now time.Time, decayDays float64) float64 {
	if isoDate == "" {
		return 0.55
	}
	t, err := time.Parse(time.RFC3339, isoDate)
	if err != nil {
		return 0.55
	}
	ageDays := now.Sub(t).Hours() / 24.0
	if ageDays < 0 {
		ageDays = 0
	}
	f := 1.0 - ageDays/decayDays
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func formatHeat(h int, unit string) string {
	val := fmt.Sprintf("%d", h)
	if h >= 1000 {
		val = fmt.Sprintf("%.1fk", float64(h)/1000.0)
	}
	return strings.TrimSpace(val + " " + unit)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func limitStrings(in []string, max int) []string {
	if len(in) <= max {
		return in
	}
	return in[:max]
}
