package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"k8s-event-watcher/internal/config"
	"k8s-event-watcher/internal/watcher"
)

//go:embed dashboard.html
var dashboardFS embed.FS

var (
	configPath  = flag.String("config", "config.yaml", "配置文件路径")
	kubeconfig  = flag.String("kubeconfig", "", "kubeconfig 文件路径 (覆盖配置文件)")
	showVersion = flag.Bool("version", false, "显示版本信息")
)

var (
	Version   = "1.0.0"
	BuildTime = "unknown"
	GitCommit = "unknown"
)

func main() {
	flag.Parse()

	if *showVersion {
		fmt.Printf("k8s-event-watcher %s\n", Version)
		fmt.Printf("  Build time: %s\n", BuildTime)
		fmt.Printf("  Git commit: %s\n", GitCommit)
		os.Exit(0)
	}

	// 加载配置
	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("Failed to load config", "error", err)
		os.Exit(1)
	}

	// 命令行参数覆盖配置
	if *kubeconfig != "" {
		cfg.Kubernetes.Kubeconfig = *kubeconfig
	}

	// 设置日志
	setupLogging(cfg.Logging)

	slog.Info("Starting k8s-event-watcher",
		"version", Version,
		"config", *configPath,
	)

	// 创建事件监听器
	w, err := watcher.NewEventWatcher(cfg)
	if err != nil {
		slog.Error("Failed to create event watcher", "error", err)
		os.Exit(1)
	}

	// 创建上下文
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 启动 HTTP 服务
	go startHTTPServer(cfg, w)

	// 启动事件监听
	go func() {
		if err := w.Start(ctx); err != nil {
			slog.Error("Event watcher failed", "error", err)
			cancel()
		}
	}()

	// 等待信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		slog.Info("Received signal, shutting down", "signal", sig)
		cancel()
	case <-ctx.Done():
	}

	slog.Info("Shutdown complete")
}

func setupLogging(cfg config.LoggingConfig) {
	var level slog.Level
	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if cfg.Format == "json" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	slog.SetDefault(slog.New(handler))
}

func startHTTPServer(cfg *config.Config, w *watcher.EventWatcher) {
	mux := http.NewServeMux()

	// 健康检查
	mux.HandleFunc("/health", func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
		rw.Write([]byte("OK"))
	})

	// 就绪检查
	mux.HandleFunc("/ready", func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
		rw.Write([]byte("Ready"))
	})

	// ========== API 路由 (统一处理，避免路由冲突) ==========
	mux.HandleFunc("/api/v1/", func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(rw, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		path := r.URL.Path
		switch {
		case path == "/api/v1/events":
			handleEventsList(rw, r, w)
		case strings.HasPrefix(path, "/api/v1/events/"):
			handleEventDetail(rw, r, w)
		case path == "/api/v1/stats":
			handleStats(rw, r, w)
		case path == "/api/v1/analysis":
			handleAnalysis(rw, r, w)
		default:
			http.Error(rw, "Not found", http.StatusNotFound)
		}
	})

	// GET /metrics
	mux.HandleFunc("/metrics", func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
		rw.Write([]byte("# Metrics endpoint - integrate with Prometheus if needed\n"))
	})

	// Dashboard 看板 (放最后，只匹配未命中的路径)
	sub, _ := fs.Sub(dashboardFS, ".")
	fileServer := http.FileServer(http.FS(sub))
	mux.HandleFunc("/dashboard", func(rw http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/dashboard.html"
		fileServer.ServeHTTP(rw, r)
	})
	mux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			r.URL.Path = "/dashboard.html"
		}
		fileServer.ServeHTTP(rw, r)
	})

	addr := ":8080"
	slog.Info("Starting HTTP server", "address", addr)

	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server failed", "error", err)
	}
}

func writeJSON(rw http.ResponseWriter, data interface{}) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(rw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		slog.Error("Failed to encode JSON", "error", err)
	}
}

func parseSince(s string) time.Time {
	now := time.Now()

	// 相对时间: 1h, 30m, 2d, 1w
	if len(s) > 1 {
		val, err := strconv.Atoi(s[:len(s)-1])
		if err == nil {
			unit := s[len(s)-1]
			switch unit {
			case 'm':
				return now.Add(-time.Duration(val) * time.Minute)
			case 'h':
				return now.Add(-time.Duration(val) * time.Hour)
			case 'd':
				return now.Add(-time.Duration(val) * 24 * time.Hour)
			case 'w':
				return now.Add(-time.Duration(val) * 7 * 24 * time.Hour)
			}
		}
	}

	// 绝对时间: 2026-01-01 或 2026-01-01T15:00:00
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}

	return time.Time{}
}

type kv struct {
	Key   string `json:"key"`
	Value int    `json:"value"`
}

func sortedTopN(m map[string]int, n int) []kv {
	all := make([]kv, 0, len(m))
	for k, v := range m {
		all = append(all, kv{k, v})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Value > all[j].Value })
	if len(all) > n {
		all = all[:n]
	}
	return all
}

func sortedMap(m map[string]int) []kv {
	all := make([]kv, 0, len(m))
	for k, v := range m {
		all = append(all, kv{k, v})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Key < all[j].Key })
	return all
}

// ========== API Handler 函数 ==========

func handleEventsList(rw http.ResponseWriter, r *http.Request, w *watcher.EventWatcher) {
	namespace := r.URL.Query().Get("namespace")
	eventType := r.URL.Query().Get("type")
	sinceStr := r.URL.Query().Get("since")
	limitStr := r.URL.Query().Get("limit")

	var since time.Time
	if sinceStr != "" {
		since = parseSince(sinceStr)
	}

	events, err := w.ListEvents(namespace, eventType, since)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}

	limit := 0
	if limitStr != "" {
		limit, _ = strconv.Atoi(limitStr)
	}

	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}

	writeJSON(rw, map[string]interface{}{
		"total":  len(events),
		"events": events,
	})
}

func handleEventDetail(rw http.ResponseWriter, r *http.Request, w *watcher.EventWatcher) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/events/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		events, err := w.ListEvents("", "", time.Time{})
		if err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(rw, map[string]interface{}{"total": len(events), "events": events})
		return
	}

	namespace := parts[0]
	name := parts[1]
	event, err := w.GetEvent(namespace, name)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusNotFound)
		return
	}

	writeJSON(rw, event)
}

func handleStats(rw http.ResponseWriter, r *http.Request, w *watcher.EventWatcher) {
	stats, err := w.GetEventStore().GetStats()
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(rw, stats)
}

func handleAnalysis(rw http.ResponseWriter, r *http.Request, w *watcher.EventWatcher) {
	namespace := r.URL.Query().Get("namespace")
	eventType := r.URL.Query().Get("type")
	sinceStr := r.URL.Query().Get("since")

	var since time.Time
	if sinceStr != "" {
		since = parseSince(sinceStr)
	}

	events, err := w.ListEvents(namespace, eventType, since)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}

	// 按命名空间统计
	nsCount := map[string]int{}
	// 按类型统计
	typeCount := map[string]int{}
	// 按原因统计 Top10
	reasonCount := map[string]int{}
	// 按资源类型统计
	kindCount := map[string]int{}
	// 按小时统计（时间线）
	hourCount := map[string]int{}

	for _, e := range events {
		nsCount[e.Namespace]++
		typeCount[e.Type]++
		reasonCount[e.Reason]++
		kindCount[e.InvolvedObject.Kind]++

		// 按小时聚合
		t := e.LastTimestamp.Time
		if t.IsZero() {
			t = e.EventTime.Time
		}
		if !t.IsZero() {
			hourKey := t.Format("2006-01-02 15:04")
			hourCount[hourKey]++
		}
	}

	// Top10 Reasons
	topReasons := sortedTopN(reasonCount, 10)
	// 时间线排序
	timeline := sortedMap(hourCount)

	writeJSON(rw, map[string]interface{}{
		"total":        len(events),
		"by_namespace": nsCount,
		"by_type":      typeCount,
		"by_kind":      kindCount,
		"top_reasons":  topReasons,
		"timeline":     timeline,
	})
}
