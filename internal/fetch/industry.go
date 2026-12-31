package fetch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

const followBuildersBase = "https://raw.githubusercontent.com/zarazhangrui/follow-builders/main/"

type ainavSite struct {
	ID   string
	Name string
}

var ainavSites = []ainavSite{
	{ID: "36kr", Name: "36氪"},
	{ID: "liangziwei", Name: "量子位"},
	{ID: "jiqizhixing", Name: "机器之心"},
	{ID: "baai", Name: "智源社区"},
	{ID: "hellogithub", Name: "HelloGitHub"},
	{ID: "xinzhiyuan", Name: "新智元"},
	{ID: "aibase", Name: "AIbase"},
	{ID: "ithome", Name: "IT之家"},
	{ID: "jikegongyuan", Name: "极客公园"},
}

type ainavResp struct {
	Items []struct {
		Title       string `json:"title"`
		Link        string `json:"link"`
		PubDate     string `json:"pubDate"`
		Description string `json:"description"`
	} `json:"items"`
}

// FetchAinavSite 拉取 ainav 单站静态 JSON，若当日 404 则自动回退前一日。
func FetchAinavSite(ctx context.Context, client *SafeClient, siteID, siteName, targetDate string) ([]model.RawEntry, string, error) {
	dates := []string{targetDate}
	if t, err := time.Parse("2006-01-02", targetDate); err == nil {
		dates = append(dates, t.AddDate(0, 0, -1).Format("2006-01-02"))
	}

	var lastErr error
	for idx, day := range dates {
		endpoint := fmt.Sprintf("https://www.ainav.cn/news/json/%s_%s.json", siteID, day)
		var resp ainavResp
		err := client.FetchJSON(ctx, endpoint, &resp)
		if err != nil {
			lastErr = err
			var he *HTTPError
			if errors.As(err, &he) && he.Code == 404 && idx == 0 {
				continue
			}
			break
		}
		if len(resp.Items) == 0 {
			lastErr = errors.New("返回条目为空")
			continue
		}
		tier := "media"
		if siteID == "hellogithub" {
			tier = "opensource"
		} else if siteID == "baai" {
			tier = "papers"
		}
		var rows []model.RawEntry
		for rank, item := range resp.Items {
			if rank >= 25 {
				break
			}
			title := CleanSummary(item.Title, 200)
			link := NormalizeURL(item.Link, "")
			if title == "" || link == "" {
				continue
			}
			d := ParseISODate(item.PubDate)
			if d == "" {
				d = day + "T04:00:00Z"
			}
			rows = append(rows, model.RawEntry{
				Track:      "industry",
				Title:      title,
				URL:        link,
				Date:       d,
				Summary:    CleanSummary(item.Description, 220),
				Rank:       rank + 1,
				SourceID:   "ainav-" + siteID,
				SourceName: siteName,
				GroupID:    "cn-ai",
				Tier:       tier,
			})
		}
		note := ""
		if idx > 0 {
			note = fmt.Sprintf("当日未生成，已自动回退 %s", day)
		}
		return rows, note, nil
	}
	return nil, "", lastErr
}

type buildersXResp struct {
	X []struct {
		Name   string `json:"name"`
		Handle string `json:"handle"`
		Bio    string `json:"bio"`
		Tweets []struct {
			Text      string `json:"text"`
			URL       string `json:"url"`
			CreatedAt string `json:"createdAt"`
			Likes     *int   `json:"likes"`
		} `json:"tweets"`
	} `json:"x"`
}

// FetchBuildersX 借力 follow-builders 仓库免登录拉取海外一线 AI 建设者 X 推文。
func FetchBuildersX(ctx context.Context, client *SafeClient) ([]model.RawEntry, string, error) {
	var resp buildersXResp
	if err := client.FetchJSON(ctx, followBuildersBase+"feed-x.json", &resp); err != nil {
		return nil, "", err
	}
	var rows []model.RawEntry
	for _, b := range resp.X {
		author := firstNonEmpty(b.Name, b.Handle)
		role := CleanSummary(strings.Split(b.Bio, "\n")[0], 70)
		for _, tw := range b.Tweets {
			rawText := strings.TrimSpace(tw.Text)
			link := NormalizeURL(tw.URL, "")
			if rawText == "" || link == "" {
				continue
			}
			firstLine := CleanSummary(strings.Split(rawText, "\n")[0], 110)
			title := firstLine
			if author != "" && !strings.Contains(strings.ToLower(firstLine), strings.ToLower(author)) {
				title = author + "：" + firstLine
			}
			rows = append(rows, model.RawEntry{
				Track:      "industry",
				Title:      title,
				URL:        link,
				Date:       ParseISODate(tw.CreatedAt),
				Summary:    CleanSummary(rawText, 220),
				Heat:       tw.Likes,
				HeatUnit:   "赞",
				Author:     author,
				Role:       role,
				SourceID:   "builders-x",
				SourceName: "X · 建设者",
				GroupID:    "builders-x",
				Tier:       "builders",
			})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date > rows[j].Date
		}
		hi, hj := 0, 0
		if rows[i].Heat != nil {
			hi = *rows[i].Heat
		}
		if rows[j].Heat != nil {
			hj = *rows[j].Heat
		}
		return hi > hj
	})
	if len(rows) > 25 {
		rows = rows[:25]
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows, "", nil
}

type buildersPodcastsResp struct {
	Podcasts []struct {
		Name        string `json:"name"`
		Title       string `json:"title"`
		URL         string `json:"url"`
		PublishedAt string `json:"publishedAt"`
		Transcript  string `json:"transcript"`
	} `json:"podcasts"`
}

// FetchBuildersPodcasts 拉取海外一线 AI 建设者播客摘录。
func FetchBuildersPodcasts(ctx context.Context, client *SafeClient) ([]model.RawEntry, string, error) {
	var resp buildersPodcastsResp
	if err := client.FetchJSON(ctx, followBuildersBase+"feed-podcasts.json", &resp); err != nil {
		return nil, "", err
	}
	var rows []model.RawEntry
	for idx, p := range resp.Podcasts {
		if idx >= 15 {
			break
		}
		title := CleanSummary(p.Title, 180)
		link := NormalizeURL(p.URL, "")
		if title == "" || link == "" {
			continue
		}
		name := strings.TrimSpace(p.Name)
		fullTitle := title
		if name != "" {
			fullTitle = fmt.Sprintf("【播客 · %s】%s", name, title)
		}
		rows = append(rows, model.RawEntry{
			Track:      "industry",
			Title:      fullTitle,
			URL:        link,
			Date:       ParseISODate(p.PublishedAt),
			Summary:    CleanSummary(p.Transcript, 220),
			Author:     name,
			Role:       "AI 建设者播客",
			Rank:       idx + 1,
			SourceID:   "builders-podcasts",
			SourceName: "播客 · 建设者",
			GroupID:    "builders-podcasts",
			Tier:       "builders",
		})
	}
	return rows, "", nil
}

var (
	reArticleBlock = regexp.MustCompile(`<article class="Box-row">[\s\S]*?</article>`)
	reRepoHref     = regexp.MustCompile(`<h2[\s\S]*?<a[^>]*href="([^"]+)"`)
	reStarsToday   = regexp.MustCompile(`([\d,]+)\s+stars?\s+today`)
	reRepoDesc     = regexp.MustCompile(`<p class="[^"]*">([\s\S]*?)</p>`)
	reAIHint       = regexp.MustCompile(`(?i)\b(ai|llm|agent|agents|gpt|claude|gemini|mcp|rag|vla|robot|embodied|diffusion|transformer|inference|cuda|tensor|kernel|mlx|gguf|ollama|openai|anthropic|deepseek|qwen|eval|benchmark|model|voice|tts|vision|multimodal|deepfake|forgery|watermark|rlhf|grpo|post-training|coding|swe|self-evolving)\b`)
)

// FetchGitHubTrending 抓取 GitHub Trending AI 相关与今日高星开源仓库。
func FetchGitHubTrending(ctx context.Context, client *SafeClient) ([]model.RawEntry, string, error) {
	page, err := client.FetchText(ctx, "https://github.com/trending", nil)
	if err != nil {
		return nil, "", err
	}
	blocks := reArticleBlock.FindAllString(page, 30)
	var rows []model.RawEntry
	nowISO := time.Now().UTC().Format(time.RFC3339)

	for idx, block := range blocks {
		mHref := reRepoHref.FindStringSubmatch(block)
		if len(mHref) < 2 {
			continue
		}
		href := strings.TrimSpace(mHref[1])
		repoName := strings.ReplaceAll(strings.TrimPrefix(href, "/"), "/", " / ")
		desc := ""
		if mDesc := reRepoDesc.FindStringSubmatch(block); len(mDesc) > 1 {
			desc = CleanSummary(mDesc[1], 200)
		}
		var starsPtr *int
		starsVal := 0
		if mStars := reStarsToday.FindStringSubmatch(block); len(mStars) > 1 {
			if n, convErr := strconv.Atoi(strings.ReplaceAll(mStars[1], ",", "")); convErr == nil {
				starsVal = n
				v := n
				starsPtr = &v
			}
		}
		if !reAIHint.MatchString(repoName+" "+desc) && starsVal < 400 {
			continue
		}
		link := NormalizeURL(href, "https://github.com/")
		if link == "" {
			continue
		}
		if desc == "" {
			desc = "GitHub 今日热门开源仓库"
		}
		rows = append(rows, model.RawEntry{
			Track:      "industry",
			Title:      "GitHub 热榜：" + repoName,
			URL:        link,
			Date:       nowISO,
			Summary:    desc,
			CodeURL:    link,
			Heat:       starsPtr,
			HeatUnit:   "今日Star",
			Rank:       idx + 1,
			SourceID:   "hot-github",
			SourceName: "GitHub Trending",
			GroupID:    "dev-hot",
			Tier:       "opensource",
		})
		if len(rows) >= 15 {
			break
		}
	}
	return rows, "", nil
}

type hnResp struct {
	Hits []struct {
		ObjectID    string `json:"objectID"`
		Title       string `json:"title"`
		URL         string `json:"url"`
		CreatedAt   string `json:"created_at"`
		Points      *int   `json:"points"`
		NumComments *int   `json:"num_comments"`
		Author      string `json:"author"`
	} `json:"hits"`
}

// FetchHackerNews 走 Algolia 公开接口拉取 Hacker News 首页 AI 相关讨论。
func FetchHackerNews(ctx context.Context, client *SafeClient) ([]model.RawEntry, string, error) {
	var resp hnResp
	if err := client.FetchJSON(ctx, "https://hn.algolia.com/api/v1/search?tags=front_page&hitsPerPage=35", &resp); err != nil {
		return nil, "", err
	}
	var rows []model.RawEntry
	for idx, hit := range resp.Hits {
		title := CleanSummary(hit.Title, 200)
		if title == "" || !reAIHint.MatchString(title) {
			continue
		}
		link := NormalizeURL(hit.URL, "")
		if link == "" {
			link = "https://news.ycombinator.com/item?id=" + hit.ObjectID
		}
		summary := ""
		if hit.NumComments != nil && hit.Points != nil {
			summary = fmt.Sprintf("Hacker News 热门讨论（%d 条评论，%d points）", *hit.NumComments, *hit.Points)
		}
		rows = append(rows, model.RawEntry{
			Track:      "industry",
			Title:      title,
			URL:        link,
			Date:       ParseISODate(hit.CreatedAt),
			Summary:    summary,
			Heat:       hit.Points,
			HeatUnit:   "pts",
			Author:     hit.Author,
			Rank:       idx + 1,
			SourceID:   "hot-hn",
			SourceName: "Hacker News",
			GroupID:    "dev-hot",
			Tier:       "opensource",
		})
		if len(rows) >= 15 {
			break
		}
	}
	return rows, "", nil
}

var (
	reXMLBlock    = regexp.MustCompile(`(?is)<(?:item|entry)\b[\s\S]*?</(?:item|entry)>`)
	reXMLTitle    = regexp.MustCompile(`(?is)<title\b[^>]*>([\s\S]*?)</title>`)
	reXMLLinkTag  = regexp.MustCompile(`(?i)<link\b([^>]*)/?>`)
	reHrefAttr    = regexp.MustCompile(`(?i)href=["']([^"']+)["']`)
	reRelAlt      = regexp.MustCompile(`(?i)rel=["']alternate["']`)
	reRelAny      = regexp.MustCompile(`(?i)rel=`)
	reSummaryTags = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<description\b[^>]*>([\s\S]*?)</description>`),
		regexp.MustCompile(`(?is)<summary\b[^>]*>([\s\S]*?)</summary>`),
		regexp.MustCompile(`(?is)<content:encoded\b[^>]*>([\s\S]*?)</content:encoded>`),
		regexp.MustCompile(`(?is)<content\b[^>]*>([\s\S]*?)</content>`),
	}
	reDateTags = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<pubDate\b[^>]*>([\s\S]*?)</pubDate>`),
		regexp.MustCompile(`(?is)<published\b[^>]*>([\s\S]*?)</published>`),
		regexp.MustCompile(`(?is)<updated\b[^>]*>([\s\S]*?)</updated>`),
		regexp.MustCompile(`(?is)<dc:date\b[^>]*>([\s\S]*?)</dc:date>`),
	}
	reFallbackLinkTags = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<link\b[^>]*>([\s\S]*?)</link>`),
		regexp.MustCompile(`(?is)<guid\b[^>]*>([\s\S]*?)</guid>`),
		regexp.MustCompile(`(?is)<id\b[^>]*>([\s\S]*?)</id>`),
	}
)

// FetchRSSFeed 拉取并兼容解析标准 RSS 2.0 / Atom 1.0 订阅源。
func FetchRSSFeed(ctx context.Context, client *SafeClient, feed config.RSSFeedConfig) ([]model.RawEntry, string, error) {
	xmlText, err := client.FetchText(ctx, feed.URL, nil)
	if err != nil {
		return nil, "", err
	}
	blocks := reXMLBlock.FindAllString(xmlText, 20)
	var rows []model.RawEntry
	for idx, block := range blocks {
		mTitle := reXMLTitle.FindStringSubmatch(block)
		if len(mTitle) < 2 {
			continue
		}
		title := CleanSummary(mTitle[1], 200)
		if title == "" {
			continue
		}

		linkRaw := ""
		for _, lm := range reXMLLinkTag.FindAllStringSubmatch(block, -1) {
			attrs := lm[1]
			if reRelAlt.MatchString(attrs) || !reRelAny.MatchString(attrs) {
				if hm := reHrefAttr.FindStringSubmatch(attrs); len(hm) > 1 {
					linkRaw = DecodeHTMLText(hm[1])
					break
				}
			}
		}
		if linkRaw == "" {
			for _, reTag := range reFallbackLinkTags {
				if tm := reTag.FindStringSubmatch(block); len(tm) > 1 && strings.TrimSpace(tm[1]) != "" {
					linkRaw = DecodeHTMLText(tm[1])
					break
				}
			}
		}
		link := NormalizeURL(linkRaw, feed.URL)
		if link == "" {
			continue
		}

		summary := ""
		for _, reSum := range reSummaryTags {
			if sm := reSum.FindStringSubmatch(block); len(sm) > 1 && strings.TrimSpace(sm[1]) != "" {
				summary = CleanSummary(sm[1], 220)
				break
			}
		}

		pubDate := ""
		for _, reDate := range reDateTags {
			if dm := reDate.FindStringSubmatch(block); len(dm) > 1 && strings.TrimSpace(dm[1]) != "" {
				if parsed := ParseISODate(DecodeHTMLText(dm[1])); parsed != "" {
					pubDate = parsed
					break
				}
			}
		}

		tier := feed.Tier
		if tier == "" {
			tier = "media"
		}
		rows = append(rows, model.RawEntry{
			Track:      "industry",
			Title:      title,
			URL:        link,
			Date:       pubDate,
			Summary:    summary,
			Rank:       idx + 1,
			SourceID:   feed.ID,
			SourceName: feed.Title,
			GroupID:    "rss-curated",
			Tier:       tier,
		})
	}
	if len(rows) == 0 {
		return nil, "", errors.New("订阅源返回条目为空")
	}
	return rows, "", nil
}
