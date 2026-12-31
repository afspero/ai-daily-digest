package model

// RawEntry 表示从单个信息源抓取到的原始条目（论文或行业新闻）。
type RawEntry struct {
	Track      string   `json:"track"`       // "paper" 或 "industry"
	Title      string   `json:"title"`
	URL        string   `json:"url"`
	Date       string   `json:"date"`        // RFC3339 UTC
	Summary    string   `json:"summary"`
	Authors    []string `json:"authors,omitempty"`
	Author     string   `json:"author,omitempty"`
	Role       string   `json:"role,omitempty"`
	ArxivID    string   `json:"arxiv_id,omitempty"`
	Categories []string `json:"categories,omitempty"`
	CodeURL    string   `json:"code_url,omitempty"`
	Heat       *int     `json:"heat,omitempty"`
	HeatUnit   string   `json:"heat_unit,omitempty"`
	Rank       int      `json:"rank"`
	SourceID   string   `json:"source_id"`
	SourceName string   `json:"source_name"`
	GroupID    string   `json:"group_id"`
	Tier       string   `json:"tier"` // official, papers, builders, opensource, media
}

// SourceRef 表示聚类后的某一个来源引用。
type SourceRef struct {
	SourceID string `json:"source_id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Heat     *int   `json:"heat,omitempty"`
	HeatUnit string `json:"heat_unit,omitempty"`
	Tier     string `json:"tier"`
}

// ScoreParts 记录三维打分的分项明细，便于调优与排查。
type ScoreParts struct {
	Relevance      float64 `json:"relevance"`
	Freshness      float64 `json:"freshness"`
	Heat           float64 `json:"heat"`
	ResonanceBonus float64 `json:"resonance_bonus"`
}

// Candidate 表示并查集去重合并与打分后的独立候选事件/论文。
type Candidate struct {
	ID                string      `json:"id"` // 论文 P001.., 行业 N001..
	Track             string      `json:"track"`
	Title             string      `json:"title"`
	Summary           string      `json:"summary"`
	PrimaryURL        string      `json:"primary_url"`
	PrimarySource     string      `json:"primary_source"`
	Tier              string      `json:"tier"`
	Author            string      `json:"author,omitempty"`
	Authors           []string    `json:"authors,omitempty"`
	Role              string      `json:"role,omitempty"`
	ArxivID           string      `json:"arxiv_id,omitempty"`
	CodeURL           string      `json:"code_url,omitempty"`
	Date              string      `json:"date,omitempty"`
	SuggestedCategory string      `json:"suggested_category"`
	ResonanceCount    int         `json:"resonance_count"`
	Sources           []SourceRef `json:"sources"`
	FocusHits         []string    `json:"focus_hits"`
	HeatBadge         string      `json:"heat_badge,omitempty"`
	Score             float64     `json:"score"`
	ScoreParts        ScoreParts  `json:"score_parts"`
}

// SourceTelemetry 记录单源采集状态与遥测信息。
type SourceTelemetry struct {
	SourceID     string `json:"source_id"`
	SourceName   string `json:"source_name"`
	GroupID      string `json:"group_id"`
	Track        string `json:"track"`
	ArticleCount int    `json:"article_count"`
	Status       string `json:"status"` // ok, cached, fallback_cache, error
	Note         string `json:"note"`
	FetchedAt    string `json:"fetched_at"`
}

// TrackStats 单轨统计数据。
type TrackStats struct {
	RawArticles         int `json:"raw_articles"`
	BlockedFiltered     int `json:"blocked_filtered"`
	UniqueClusters      int `json:"unique_clusters"`
	CandidateCount      int `json:"candidate_count"`
	MultiSourceClusters int `json:"multi_source_clusters"`
	SelectedCount       int `json:"selected_count"`
}

// CandidatesBundle 采集与聚类阶段输出文件。
type CandidatesBundle struct {
	SchemaVersion string            `json:"schema_version"`
	Date          string            `json:"date"`
	UpdateTime    string            `json:"update_time"`
	PaperStats    TrackStats        `json:"paper_stats"`
	IndustryStats TrackStats        `json:"industry_stats"`
	OKSources     int               `json:"ok_sources"`
	TotalSources  int               `json:"total_sources"`
	Sources       []SourceTelemetry `json:"sources"`
	Papers        []Candidate       `json:"papers"`
	Industry      []Candidate       `json:"industry"`
}

// PaperItem 策展并回填后的论文精读条目。
type PaperItem struct {
	ID             string      `json:"id"`
	DigestDate     string      `json:"digest_date,omitempty"`   // 来源日报日期（周报/月报复盘时标注）
	Direction      string      `json:"direction"`               // 一级主域（5 大核心板块）
	SubDirection   string      `json:"sub_direction,omitempty"` // 二级细分方向（如：伪造检测与水印溯源 / 自进化与RSI / 智能体评测）
	Title          string      `json:"title"`                   // 原始英文标题
	TitleZH        string      `json:"title_zh"`         // 中文精炼标题
	Problem        string      `json:"problem"`          // 背景痛点
	Method         string      `json:"method"`           // 核心方法
	KeyResult      string      `json:"key_result"`       // 关键实验/数据结论
	Takeaway       string      `json:"takeaway"`         // 一句话工程/研究启发
	Rating         int         `json:"rating"`           // 3-5 星推荐度
	IsMustRead     bool        `json:"is_must_read"`
	ArxivID        string      `json:"arxiv_id,omitempty"`
	Authors        []string    `json:"authors,omitempty"`
	PrimaryURL     string      `json:"primary_url"`
	CodeURL        string      `json:"code_url,omitempty"`
	PrimarySource  string      `json:"primary_source"`
	HeatBadge      string      `json:"heat_badge,omitempty"`
	ResonanceCount int         `json:"resonance_count"`
	FocusHits      []string    `json:"focus_hits"`
	Sources        []SourceRef `json:"sources"`
}

// IndustryItem 策展并回填后的行业新闻条目。
type IndustryItem struct {
	ID             string      `json:"id"`
	DigestDate     string      `json:"digest_date,omitempty"` // 来源日报日期（周报/月报复盘时标注）
	Category       string      `json:"category"` // 9 大分类
	Headline       string      `json:"headline"`
	OneLiner       string      `json:"one_liner"`
	EditorNote     string      `json:"editor_note,omitempty"`
	PrimaryURL     string      `json:"primary_url"`
	PrimarySource  string      `json:"primary_source"`
	Tier           string      `json:"tier"`
	Author         string      `json:"author,omitempty"`
	ResonanceCount int         `json:"resonance_count"`
	HeatBadge      string      `json:"heat_badge,omitempty"`
	FocusHits      []string    `json:"focus_hits"`
	Sources        []SourceRef `json:"sources"`
}

// TrendInsight 带证据锚点的跨事件趋势判断。
type TrendInsight struct {
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// DailyDigest 单日完整双轨日报账本（存入 data/daily/YYYY-MM-DD.json）。
type DailyDigest struct {
	SchemaVersion string `json:"schema_version"`
	Date          string `json:"date"`
	Weekday       string `json:"weekday"`
	UpdateTime    string `json:"update_time"`
	CuratedBy     string `json:"curated_by"` // "llm:<model>" 或 "rule-fallback"

	// 论文日报板块
	PaperOverview   string         `json:"paper_overview"`
	PaperMustReads  []PaperItem    `json:"paper_must_reads"`
	PaperTrends     []TrendInsight `json:"paper_trends"`
	PaperDirections []string       `json:"paper_directions"`
	Papers          []PaperItem    `json:"papers"`

	// 行业日报板块
	IndustryTake       string         `json:"industry_take"`
	IndustryTopPicks   []IndustryItem `json:"industry_top_picks"`
	IndustryInsights   []TrendInsight `json:"industry_insights"`
	IndustryCategories []string       `json:"industry_categories"`
	IndustryItems      []IndustryItem `json:"industry_items"`

	// 统计与遥测
	PaperStats       TrackStats        `json:"paper_stats"`
	IndustryStats    TrackStats        `json:"industry_stats"`
	OKSources        int               `json:"ok_sources"`
	TotalSources     int               `json:"total_sources"`
	SourcesTelemetry []SourceTelemetry `json:"sources_telemetry"`
}

// PeriodStats 周报/月报统计信息。
type PeriodStats struct {
	DaysCovered        int `json:"days_covered"`
	TotalPoolPapers    int `json:"total_pool_papers"`
	TotalPoolIndustry  int `json:"total_pool_industry"`
	SelectedPapers     int `json:"selected_papers"`
	SelectedIndustry   int `json:"selected_industry"`
}

// PeriodReport 周报（weekly）或月报（monthly）复盘账本。
type PeriodReport struct {
	SchemaVersion    string         `json:"schema_version"`
	Kind             string         `json:"kind"`      // "weekly" | "monthly"
	PeriodID         string         `json:"period_id"` // 如 "2026-W53" 或 "2026-12"
	Title            string         `json:"title"`
	StartDate        string         `json:"start_date"`
	EndDate          string         `json:"end_date"`
	SourceDays       []string       `json:"source_days"`
	UpdateTime       string         `json:"update_time"`
	CuratedBy        string         `json:"curated_by"`
	ExecutiveSummary string         `json:"executive_summary"`
	MacroTrends      []TrendInsight `json:"macro_trends"`
	TopPapers        []PaperItem    `json:"top_papers"`
	TopIndustry      []IndustryItem `json:"top_industry"`
	Stats            PeriodStats    `json:"stats"`
}
