package site

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// NewViewerHandler 提供静态站托管 + 轻量内存级实时在线人数心跳接口（/api/online）。
func NewViewerHandler(siteDir string) http.Handler {
	var mu sync.Mutex
	sessions := make(map[string]time.Time)
	fileSrv := http.FileServer(http.Dir(siteDir))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/online", func(w http.ResponseWriter, r *http.Request) {
		sid := strings.TrimSpace(r.URL.Query().Get("sid"))
		if sid == "" {
			sid = r.RemoteAddr
		}
		now := time.Now()
		cutoff := now.Add(-60 * time.Second)

		mu.Lock()
		sessions[sid] = now
		for k, ts := range sessions {
			if ts.Before(cutoff) {
				delete(sessions, k)
			}
		}
		count := len(sessions)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]int{"online": count})
	})
	mux.Handle("/", fileSrv)
	return mux
}
