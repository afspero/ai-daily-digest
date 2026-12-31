package fetch

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"daily-digest/internal/config"
	"daily-digest/internal/model"
)

type fetchTask struct {
	sourceID   string
	sourceName string
	groupID    string
	track      string
	fn         func(ctx context.Context) ([]model.RawEntry, string, error)
}

// CollectResult 并发采集的原始汇总结果。
type CollectResult struct {
	PaperEntries    []model.RawEntry
	IndustryEntries []model.RawEntry
	Telemetry       []model.SourceTelemetry
	OKSources       int
	TotalSources    int
}

// CollectAll 根据配置并发拉取论文轨与行业轨全部启用信源（带 SWR 本地缓存容错）。
func CollectAll(ctx context.Context, cfg config.Config, targetDate, cachePath string, useCache, forceRefresh bool) CollectResult {
	client := NewSafeClient(time.Duration(cfg.Sources.HTTPTimeoutSec) * time.Second)
	cache := NewSourceCache(cachePath, useCache)
	enabled := make(map[string]bool)
	for _, g := range cfg.Sources.EnabledGroups {
		enabled[g] = true
	}

	var tasks []fetchTask

	// 1. 论文轨信源
	if enabled["hf-papers"] {
		tasks = append(tasks, fetchTask{
			sourceID:   "hf-papers",
			sourceName: "HF Daily Papers",
			groupID:    "hf-papers",
			track:      "paper",
			fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchHFPapers(c, client) },
		})
	}
	if enabled["openreview-papers"] {
		tasks = append(tasks, fetchTask{
			sourceID:   "openreview",
			sourceName: "OpenReview 顶会",
			groupID:    "openreview-papers",
			track:      "paper",
			fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchOpenReview(c, client) },
		})
	}
	if enabled["arxiv-papers"] {
		// arXiv 限流敏感，用一个信号量把 arXiv 并发限制在 2
		arxivSem := make(chan struct{}, 2)
		for _, cat := range cfg.Sources.ArxivCategories {
			catCopy := cat
			tasks = append(tasks, fetchTask{
				sourceID:   "arxiv-cat-" + strings.ToLower(strings.ReplaceAll(catCopy, ".", "-")),
				sourceName: "arXiv " + catCopy,
				groupID:    "arxiv-papers",
				track:      "paper",
				fn: func(c context.Context) ([]model.RawEntry, string, error) {
					arxivSem <- struct{}{}
					defer func() { <-arxivSem }()
					return FetchArxivCategory(c, client, catCopy, 18)
				},
			})
		}
		for i, q := range cfg.Sources.ArxivQueries {
			idxCopy, qCopy := i, q
			tasks = append(tasks, fetchTask{
				sourceID:   fmt.Sprintf("arxiv-query-%d", idxCopy+1),
				sourceName: qCopy.Name,
				groupID:    "arxiv-papers",
				track:      "paper",
				fn: func(c context.Context) ([]model.RawEntry, string, error) {
					arxivSem <- struct{}{}
					defer func() { <-arxivSem }()
					return FetchArxivQuery(c, client, idxCopy, qCopy)
				},
			})
		}
	}

	// 2. 行业轨信源
	if enabled["cn-ai"] {
		for _, site := range ainavSites {
			s := site
			tasks = append(tasks, fetchTask{
				sourceID:   "ainav-" + s.ID,
				sourceName: s.Name,
				groupID:    "cn-ai",
				track:      "industry",
				fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchAinavSite(c, client, s.ID, s.Name, targetDate) },
			})
		}
	}
	if enabled["builders-x"] {
		tasks = append(tasks, fetchTask{
			sourceID:   "builders-x",
			sourceName: "X · 建设者",
			groupID:    "builders-x",
			track:      "industry",
			fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchBuildersX(c, client) },
		})
	}
	if enabled["builders-podcasts"] {
		tasks = append(tasks, fetchTask{
			sourceID:   "builders-podcasts",
			sourceName: "播客 · 建设者",
			groupID:    "builders-podcasts",
			track:      "industry",
			fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchBuildersPodcasts(c, client) },
		})
	}
	if enabled["dev-hot"] {
		tasks = append(tasks,
			fetchTask{
				sourceID:   "hot-github",
				sourceName: "GitHub Trending",
				groupID:    "dev-hot",
				track:      "industry",
				fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchGitHubTrending(c, client) },
			},
			fetchTask{
				sourceID:   "hot-hn",
				sourceName: "Hacker News",
				groupID:    "dev-hot",
				track:      "industry",
				fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchHackerNews(c, client) },
			},
		)
	}
	if enabled["rss-curated"] {
		for _, f := range cfg.Sources.CustomRSS {
			fc := f
			tasks = append(tasks, fetchTask{
				sourceID:   fc.ID,
				sourceName: fc.Title,
				groupID:    "rss-curated",
				track:      "industry",
				fn:         func(c context.Context) ([]model.RawEntry, string, error) { return FetchRSSFeed(c, client, fc) },
			})
		}
	}

	beijing := time.FixedZone("CST", 8*3600)
	nowStr := time.Now().In(beijing).Format("2006-01-02 15:04:05")
	cacheTTL := int64(cfg.Sources.CacheTTLSec)

	type taskOutcome struct {
		telemetry model.SourceTelemetry
		entries   []model.RawEntry
	}

	outcomes := make([]taskOutcome, len(tasks))
	workers := cfg.Sources.MaxWorkers
	if workers <= 0 {
		workers = 10
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup

	for i, t := range tasks {
		wg.Add(1)
		go func(idx int, task fetchTask) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			cacheKey := task.sourceID
			if strings.HasPrefix(task.sourceID, "ainav-") {
				cacheKey = task.sourceID + ":" + targetDate
			}
			existing, hasCache := cache.Get(cacheKey, task.sourceID)

			if useCache && !forceRefresh && hasCache && existing.FetchedDay == targetDate {
				if time.Now().Unix()-existing.FetchedTS < cacheTTL {
					outcomes[idx] = taskOutcome{
						telemetry: model.SourceTelemetry{
							SourceID:     task.sourceID,
							SourceName:   task.sourceName,
							GroupID:      task.groupID,
							Track:        task.track,
							ArticleCount: len(existing.Entries),
							Status:       "cached",
							Note:         "命中近2小时本地缓存",
							FetchedAt:    existing.FetchedAt,
						},
						entries: existing.Entries,
					}
					return
				}
			}

			entries, note, err := task.fn(ctx)
			if err == nil {
				cache.Set(cacheKey, task.sourceID, cachedSource{
					FetchedDay: targetDate,
					FetchedTS:  time.Now().Unix(),
					FetchedAt:  nowStr,
					Entries:    entries,
				})
				outcomes[idx] = taskOutcome{
					telemetry: model.SourceTelemetry{
						SourceID:     task.sourceID,
						SourceName:   task.sourceName,
						GroupID:      task.groupID,
						Track:        task.track,
						ArticleCount: len(entries),
						Status:       "ok",
						Note:         note,
						FetchedAt:    nowStr,
					},
					entries: entries,
				}
				return
			}

			errMsg := TranslateError(err)
			if useCache && hasCache {
				outcomes[idx] = taskOutcome{
					telemetry: model.SourceTelemetry{
						SourceID:     task.sourceID,
						SourceName:   task.sourceName,
						GroupID:      task.groupID,
						Track:        task.track,
						ArticleCount: len(existing.Entries),
						Status:       "fallback_cache",
						Note:         fmt.Sprintf("实时拉取异常（%s），已回退上次缓存快照", errMsg),
						FetchedAt:    existing.FetchedAt,
					},
					entries: existing.Entries,
				}
				return
			}

			outcomes[idx] = taskOutcome{
				telemetry: model.SourceTelemetry{
					SourceID:     task.sourceID,
					SourceName:   task.sourceName,
					GroupID:      task.groupID,
					Track:        task.track,
					ArticleCount: 0,
					Status:       "error",
					Note:         errMsg,
					FetchedAt:    nowStr,
				},
			}
		}(i, t)
	}
	wg.Wait()
	_ = cache.Save()

	res := CollectResult{
		TotalSources: len(outcomes),
	}
	for _, out := range outcomes {
		res.Telemetry = append(res.Telemetry, out.telemetry)
		if out.telemetry.Status == "ok" || out.telemetry.Status == "cached" || out.telemetry.Status == "fallback_cache" {
			res.OKSources++
		}
		for _, e := range out.entries {
			if e.Track == "paper" {
				res.PaperEntries = append(res.PaperEntries, e)
			} else {
				res.IndustryEntries = append(res.IndustryEntries, e)
			}
		}
	}
	return res
}
