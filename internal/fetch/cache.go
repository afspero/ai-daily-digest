package fetch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"daily-digest/internal/model"
)

type cachedSource struct {
	FetchedDay string           `json:"fetched_day"`
	FetchedTS  int64            `json:"fetched_ts"`
	FetchedAt  string           `json:"fetched_at"`
	Entries    []model.RawEntry `json:"entries"`
}

type cachePayload struct {
	Sources map[string]cachedSource `json:"sources"`
}

// SourceCache 单源持久化缓存（支持并发读写与原子落盘）。
type SourceCache struct {
	mu      sync.Mutex
	path    string
	enabled bool
	data    cachePayload
}

func NewSourceCache(path string, enabled bool) *SourceCache {
	sc := &SourceCache{
		path:    path,
		enabled: enabled,
		data:    cachePayload{Sources: make(map[string]cachedSource)},
	}
	if !enabled || path == "" {
		return sc
	}
	raw, err := os.ReadFile(path)
	if err == nil {
		var p cachePayload
		if json.Unmarshal(raw, &p) == nil && p.Sources != nil {
			sc.data = p
		}
	}
	return sc
}

func (c *SourceCache) Get(keys ...string) (cachedSource, bool) {
	if !c.enabled {
		return cachedSource{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range keys {
		if v, ok := c.data.Sources[k]; ok && len(v.Entries) > 0 {
			return v, true
		}
	}
	return cachedSource{}, false
}

func (c *SourceCache) Set(key, alias string, val cachedSource) {
	if !c.enabled {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data.Sources[key] = val
	if alias != "" && alias != key {
		c.data.Sources[alias] = val
	}
}

func (c *SourceCache) Save() error {
	if !c.enabled || c.path == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
