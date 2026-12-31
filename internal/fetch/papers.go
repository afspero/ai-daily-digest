package fetch

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

type hfPaperAuthor struct {
	Name string `json:"name"`
}

type hfPaperObj struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	PublishedAt string          `json:"publishedAt"`
	Upvotes     int             `json:"upvotes"`
	Authors     []hfPaperAuthor `json:"authors"`
	GitHubRepo  string          `json:"githubRepo"`
}

type hfDailyItem struct {
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	PublishedAt string     `json:"publishedAt"`
	Paper       hfPaperObj `json:"paper"`
}

// FetchHFPapers 抓取 Hugging Face Daily Papers（按社区热度排序）。
func FetchHFPapers(ctx context.Context, client *SafeClient) ([]model.RawEntry, string, error) {
	var raw []hfDailyItem
	if err := client.FetchJSON(ctx, "https://huggingface.co/api/daily_papers?limit=50", &raw); err != nil {
		return nil, "", err
	}
	var rows []model.RawEntry
	for _, it := range raw {
		pid := strings.TrimSpace(it.Paper.ID)
		title := CleanSummary(firstNonEmpty(it.Paper.Title, it.Title), 220)
		if pid == "" || title == "" {
			continue
		}
		summary := CleanSummary(firstNonEmpty(it.Paper.Summary, it.Summary), 360)
		var authors []string
		for i, a := range it.Paper.Authors {
			if i >= 6 {
				break
			}
			if name := strings.TrimSpace(a.Name); name != "" {
				authors = append(authors, name)
			}
		}
		upvotes := it.Paper.Upvotes
		codeURL := NormalizeURL(it.Paper.GitHubRepo, "")
		if codeURL == "" {
			codeURL = ExtractGitHubURL(it.Paper.Summary)
		}
		arxivID := ExtractArxivID("https://arxiv.org/abs/"+pid, pid)
		if arxivID == "" {
			arxivID = pid
		}
		rows = append(rows, model.RawEntry{
			Track:      "paper",
			Title:      title,
			URL:        "https://huggingface.co/papers/" + url.PathEscape(pid),
			Date:       ParseISODate(firstNonEmpty(it.Paper.PublishedAt, it.PublishedAt)),
			Summary:    summary,
			Authors:    authors,
			Author:     strings.Join(authors, ", "),
			ArxivID:    arxivID,
			CodeURL:    codeURL,
			Heat:       &upvotes,
			HeatUnit:   "upvotes",
			SourceID:   "hf-papers",
			SourceName: "HF Daily Papers",
			GroupID:    "hf-papers",
			Tier:       "papers",
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		hi, hj := 0, 0
		if rows[i].Heat != nil {
			hi = *rows[i].Heat
		}
		if rows[j].Heat != nil {
			hj = *rows[j].Heat
		}
		return hi > hj
	})
	if len(rows) > 35 {
		rows = rows[:35]
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows, "", nil
}

type arxivFeed struct {
	Entries []arxivEntry `xml:"entry"`
}

type arxivEntry struct {
	ID         string          `xml:"id"`
	Title      string          `xml:"title"`
	Summary    string          `xml:"summary"`
	Published  string          `xml:"published"`
	Updated    string          `xml:"updated"`
	Authors    []arxivAuthor   `xml:"author"`
	Categories []arxivCategory `xml:"category"`
	Links      []arxivLink     `xml:"link"`
}

type arxivAuthor struct {
	Name string `xml:"name"`
}

type arxivCategory struct {
	Term string `xml:"term,attr"`
}

type arxivLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

// FetchArxivCategory 拉取指定 arXiv 分类最新论文。
func FetchArxivCategory(ctx context.Context, client *SafeClient, category string, maxResults int) ([]model.RawEntry, string, error) {
	if maxResults <= 0 {
		maxResults = 18
	}
	q := fmt.Sprintf("cat:%s", category)
	return fetchArxivAPI(ctx, client, "arxiv-cat-"+strings.ToLower(strings.ReplaceAll(category, ".", "-")), "arXiv "+category, q, maxResults)
}

// FetchArxivQuery 按用户配置的细分方向关键词直连 arXiv 检索（如伪造检测、自进化、RL后训练等）。
func FetchArxivQuery(ctx context.Context, client *SafeClient, idx int, qcfg config.ArxivQueryConfig) ([]model.RawEntry, string, error) {
	maxResults := qcfg.MaxResults
	if maxResults <= 0 {
		maxResults = 15
	}
	sid := fmt.Sprintf("arxiv-query-%d", idx+1)
	return fetchArxivAPI(ctx, client, sid, qcfg.Name, qcfg.Query, maxResults)
}

func fetchArxivAPI(ctx context.Context, client *SafeClient, sourceID, sourceName, searchQuery string, maxResults int) ([]model.RawEntry, string, error) {
	endpoint := fmt.Sprintf(
		"https://export.arxiv.org/api/query?search_query=%s&sortBy=submittedDate&sortOrder=descending&max_results=%d",
		url.QueryEscape(searchQuery),
		maxResults,
	)

	var xmlText string
	var err error
	// arXiv API 偶尔限流，最多重试 1 次
	for attempt := 0; attempt < 2; attempt++ {
		xmlText, err = client.FetchText(ctx, endpoint, nil)
		if err == nil {
			break
		}
		if attempt == 0 {
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-time.After(1500 * time.Millisecond):
			}
		}
	}
	if err != nil {
		return nil, "", err
	}

	var feed arxivFeed
	if err := xml.Unmarshal([]byte(xmlText), &feed); err != nil {
		return nil, "", fmt.Errorf("解析 arXiv Atom XML 失败: %w", err)
	}

	var rows []model.RawEntry
	for idx, entry := range feed.Entries {
		title := CleanSummary(entry.Title, 220)
		link := ""
		for _, l := range entry.Links {
			if l.Rel == "alternate" && l.Href != "" {
				link = l.Href
				break
			}
		}
		if link == "" {
			link = entry.ID
		}
		link = NormalizeURL(link, "")
		if title == "" || link == "" {
			continue
		}
		arxivID := ExtractArxivID(link, entry.ID)
		if arxivID != "" {
			link = "https://arxiv.org/abs/" + arxivID
		}
		var authors []string
		for i, a := range entry.Authors {
			if i >= 6 {
				break
			}
			if name := strings.TrimSpace(a.Name); name != "" {
				authors = append(authors, name)
			}
		}
		var cats []string
		for _, c := range entry.Categories {
			if t := strings.TrimSpace(c.Term); t != "" {
				cats = append(cats, t)
			}
		}
		rawSummary := DecodeHTMLText(entry.Summary)
		codeURL := ExtractGitHubURL(rawSummary)

		rows = append(rows, model.RawEntry{
			Track:      "paper",
			Title:      title,
			URL:        link,
			Date:       ParseISODate(firstNonEmpty(entry.Published, entry.Updated)),
			Summary:    CleanSummary(rawSummary, 360),
			Authors:    authors,
			Author:     strings.Join(authors, ", "),
			ArxivID:    arxivID,
			Categories: cats,
			CodeURL:    codeURL,
			Rank:       idx + 1,
			SourceID:   sourceID,
			SourceName: sourceName,
			GroupID:    "arxiv-papers",
			Tier:       "papers",
		})
	}
	return rows, "", nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type openReviewResp struct {
	Notes []struct {
		ID      string `json:"id"`
		Cdate   int64  `json:"cdate"`
		Tmdate  int64  `json:"tmdate"`
		Content struct {
			Title    struct{ Value string `json:"value"` } `json:"title"`
			Abstract struct{ Value string `json:"value"` } `json:"abstract"`
			Authors  struct{ Value []string `json:"value"` } `json:"authors"`
			Venue    struct{ Value string `json:"value"` } `json:"venue"`
		} `json:"content"`
	} `json:"notes"`
}

// FetchOpenReview 从 OpenReview API v2 公开端点抓取最新 ICLR/NeurIPS/ICML 公开论文。
func FetchOpenReview(ctx context.Context, client *SafeClient) ([]model.RawEntry, string, error) {
	endpoint := "https://api2.openreview.net/notes?content.venueid=ICLR.cc/2026/Conference&limit=25&sort=tmdate:desc"
	var resp openReviewResp
	if err := client.FetchJSON(ctx, endpoint, &resp); err != nil {
		return nil, "", err
	}
	if len(resp.Notes) == 0 {
		// 若当年 venue 尚未开放，自动尝试通用最新公开 notes
		endpoint = "https://api2.openreview.net/notes?domain=ICLR.cc&limit=25&sort=tmdate:desc"
		if err := client.FetchJSON(ctx, endpoint, &resp); err != nil {
			return nil, "", err
		}
	}
	var rows []model.RawEntry
	for idx, n := range resp.Notes {
		title := CleanSummary(n.Content.Title.Value, 220)
		if title == "" || n.ID == "" {
			continue
		}
		ts := n.Tmdate
		if ts <= 0 {
			ts = n.Cdate
		}
		dateISO := ""
		if ts > 0 {
			dateISO = time.UnixMilli(ts).UTC().Format(time.RFC3339)
		}
		authors := n.Content.Authors.Value
		if len(authors) > 6 {
			authors = authors[:6]
		}
		rawAbs := DecodeHTMLText(n.Content.Abstract.Value)
		rows = append(rows, model.RawEntry{
			Track:      "paper",
			Title:      title,
			URL:        "https://openreview.net/forum?id=" + url.QueryEscape(n.ID),
			Date:       dateISO,
			Summary:    CleanSummary(rawAbs, 340),
			Authors:    authors,
			Author:     strings.Join(authors, ", "),
			CodeURL:    ExtractGitHubURL(rawAbs),
			Rank:       idx + 1,
			SourceID:   "openreview",
			SourceName: "OpenReview 顶会",
			GroupID:    "openreview-papers",
			Tier:       "papers",
		})
	}
	if len(rows) == 0 {
		return nil, "", fmt.Errorf("OpenReview 返回条目为空")
	}
	return rows, "", nil
}
