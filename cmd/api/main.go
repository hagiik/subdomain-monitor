package main

import (
	"context"
	"embed"
	"encoding/json"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yourname/domain-monitor/internal/config"
	"github.com/yourname/domain-monitor/internal/discovery"
	dnsr "github.com/yourname/domain-monitor/internal/dns"
	"github.com/yourname/domain-monitor/internal/httpcheck"
	"github.com/yourname/domain-monitor/internal/scheduler"
	"github.com/yourname/domain-monitor/internal/store"
)

//go:embed templates/*.gohtml
var tplFS embed.FS


type ScanProgress struct {
	Stage     string `json:"stage"`
	Total     int    `json:"total"`
	Processed int    `json:"processed"`
	Found     int    `json:"found"`
	Matched   int    `json:"matched"`
	Current   string `json:"current"`
	Done      bool   `json:"done"`
	Err       string `json:"err,omitempty"`
}

type progressHub struct {
	mu   sync.RWMutex
	subs map[chan ScanProgress]struct{}
	last ScanProgress
}

func newHub() *progressHub { return &progressHub{subs: make(map[chan ScanProgress]struct{})} }

func (h *progressHub) Broadcast(p ScanProgress) {
	h.mu.Lock()
	h.last = p
	for ch := range h.subs {
		select { case ch <- p: default: }
	}
	h.mu.Unlock()
}

func (h *progressHub) Subscribe() (ch chan ScanProgress, cancel func()) {
	h.mu.Lock()
	ch = make(chan ScanProgress, 16)
	h.subs[ch] = struct{}{}
	if (h.last != (ScanProgress{})) && !h.last.Done {
		ch <- h.last
	}
	h.mu.Unlock()
	cancel = func() {
		h.mu.Lock()
		delete(h.subs, ch)
		close(ch)
		h.mu.Unlock()
	}
	return
}


type scanGate struct {
	mu      sync.Mutex
	running bool
}
func (g *scanGate) TryStart() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running { return false }
	g.running = true
	return true
}
func (g *scanGate) Done() {
	g.mu.Lock()
	g.running = false
	g.mu.Unlock()
}


type liveCfg struct {
	mu  sync.RWMutex
	cfg config.Config
}

func (l *liveCfg) Get() config.Config {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.cfg
}
func (l *liveCfg) Update(apply func(*config.Config)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	apply(&l.cfg)
}

func main() {
	envCfg := config.Parse()
	if envCfg.TargetDomain == "" || envCfg.DatabaseURL == "" {
		log.Fatal("TARGET_DOMAIN and DATABASE_URL are required")
	}

	ctx := context.Background()
	st, err := store.New(ctx, envCfg.DatabaseURL)
	if err != nil { log.Fatal(err) }
	defer st.Close()

	envCfg = applySettingsFromDB(ctx, st, envCfg)
	live := &liveCfg{cfg: envCfg}

	hub := newHub()
	gate := &scanGate{}

	job := func(ctx context.Context) error {
		if !gate.TryStart() {
			log.Printf("scan skipped: already running")
			return nil
		}
		defer gate.Done()
		return oneScanWithProgress(ctx, st, live.Get(), live.Get().TargetDomain, hub)
	}
	cron, err := scheduler.Start(ctx, live.Get().CronSpec, job)
	if err != nil { log.Fatal(err) }

	r := gin.Default()
	funcMap := template.FuncMap{"join": strings.Join}
	tpl := template.Must(template.New("").Funcs(funcMap).ParseFS(tplFS, "templates/*.gohtml"))
	r.SetHTMLTemplate(tpl)

	// Dashboard
	r.GET("/", func(c *gin.Context) {
		cfg := live.Get()
		items, _ := st.ListHostsWithIPsByDomain(c.Request.Context(), cfg.TargetDomain)
		usedIPs := effectiveTargetIPs(c.Request.Context(), cfg, cfg.TargetDomain)
		c.HTML(http.StatusOK, "base", gin.H{
			"cfg":   cfg,
			"items": items,
			"ips":   usedIPs,
		})
	})

	// Save settings (runtime, no restart)
	r.POST("/config", func(c *gin.Context) {
		targetDomain := strings.TrimSpace(c.PostForm("target_domain"))
		filterByIP := c.PostForm("filter_by_ip") == "on"
		extraHostsStr := strings.TrimSpace(c.PostForm("extra_hosts"))
		wordlist := strings.TrimSpace(c.PostForm("wordlist_file"))
		cronSpec := strings.TrimSpace(c.PostForm("scan_cron"))
		if targetDomain == "" { c.Redirect(http.StatusFound, "/"); return }

		reqctx := c.Request.Context()
		_ = st.UpsertSetting(reqctx, "target_domain", targetDomain)
		_ = st.UpsertSetting(reqctx, "filter_by_ip", boolToStr(filterByIP))
		_ = st.UpsertSetting(reqctx, "extra_hosts", extraHostsStr)
		if wordlist != "" { _ = st.UpsertSetting(reqctx, "wordlist_file", wordlist) }
		if cronSpec != "" { _ = st.UpsertSetting(reqctx, "scan_cron", cronSpec) }

		old := live.Get()
		live.Update(func(cfg *config.Config) {
			cfg.TargetDomain = targetDomain
			cfg.FilterByIP = filterByIP
			cfg.ExtraHosts = splitCSV(extraHostsStr)
			if wordlist != "" { cfg.WordlistFile = wordlist }
			if cronSpec != "" { cfg.CronSpec = cronSpec }
		})

		if cronSpec != "" && cronSpec != old.CronSpec {
			cron.Stop()
			cron, _ = scheduler.Start(context.Background(), live.Get().CronSpec, job)
		}
		c.Redirect(http.StatusFound, "/")
	})

	// Trigger scan (ASYNC) + guard 409 
	r.POST("/scan", func(c *gin.Context) {
		var body struct{ Domain string `json:"domain"` }
		_ = c.BindJSON(&body)
		if strings.TrimSpace(body.Domain) == "" {
			body.Domain = live.Get().TargetDomain
		}
		if !gate.TryStart() {
			c.JSON(http.StatusConflict, gin.H{"ok": false, "reason": "scan_in_progress"})
			return
		}
		go func(domain string) {
			defer gate.Done()
			_ = oneScanWithProgress(context.Background(), st, live.Get(), strings.TrimSpace(domain), hub)
		}(body.Domain)
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// SSE stream
	r.GET("/scan/stream", func(c *gin.Context) {
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.Header().Set("Cache-Control", "no-cache")
		c.Writer.Header().Set("Connection", "keep-alive")

		ch, cancel := hub.Subscribe()
		defer cancel()

		c.Stream(func(w io.Writer) bool {
			p, ok := <-ch
			if !ok { return false }
			b, _ := json.Marshal(p)
			c.SSEvent("progress", string(b))
			return true
		})
	})

	addr := ":" + live.Get().AppPort
	log.Printf("listening on %s (Go %s, workers=%d, filterByIP=%v autoIP=%v)",
		addr, runtime.Version(), live.Get().MaxWorkers, live.Get().FilterByIP, live.Get().AutoIP)
	if err := r.Run(addr); err != nil { log.Fatal(err) }
}

func applySettingsFromDB(ctx context.Context, st *store.Store, base config.Config) config.Config {
	m, err := st.GetSettingsMap(ctx)
	if err != nil || len(m) == 0 { return base }
	merge := base
	if v := strings.TrimSpace(m["target_domain"]); v != "" { merge.TargetDomain = v }
	if v := strings.TrimSpace(m["filter_by_ip"]); v != "" { merge.FilterByIP = asBool(v) }
	if v := strings.TrimSpace(m["extra_hosts"]); v != "" { merge.ExtraHosts = splitCSV(v) }
	if v := strings.TrimSpace(m["wordlist_file"]); v != "" { merge.WordlistFile = v }
	if v := strings.TrimSpace(m["scan_cron"]); v != "" { merge.CronSpec = v }
	return merge
}

func boolToStr(b bool) string { if b { return "true" } ; return "false" }

func asBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on": return true
	default: return false
	}
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" { return nil }
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p); if p != "" { out = append(out, p) }
	}
	return out
}

func effectiveTargetIPs(ctx context.Context, cfg config.Config, domain string) []string {
	if !cfg.AutoIP && len(cfg.TargetIPs) > 0 { return cfg.TargetIPs }
	ips1, _ := dnsr.ResolveA(ctx, domain)
	ips2, _ := dnsr.ResolveA(ctx, "www."+domain)
	return union(ips1, ips2)
}

// ===== Scan with progress =====

func fullScan(ctx context.Context, st *store.Store, cfg config.Config) error {
	return oneScanWithProgress(ctx, st, cfg, cfg.TargetDomain, newHub())
}

func oneScanWithProgress(ctx context.Context, st *store.Store, cfg config.Config, domain string, hub *progressHub) error {
	usedIPs := effectiveTargetIPs(ctx, cfg, domain)
	log.Printf("[scan] start domain=%s filterByIP=%v autoIP=%v used_ips=%v", domain, cfg.FilterByIP, cfg.AutoIP, usedIPs)

	hub.Broadcast(ScanProgress{Stage: "prepare"})
	subs, err := discovery.FetchCT(ctx, domain)
	if err != nil {
		hub.Broadcast(ScanProgress{Stage: "error", Err: err.Error(), Done: true})
		return err
	}
	subs = union(subs, []string{domain, "www." + domain})
	subs = union(subs, cfg.ExtraHosts)
	if fi, err := os.Stat(cfg.WordlistFile); err == nil && !fi.IsDir() {
		if cands, e := discovery.WordlistCandidates(ctx, domain, cfg.WordlistFile); e == nil {
			subs = union(subs, cands)
		}
	}
	total := len(subs)
	if total == 0 {
		hub.Broadcast(ScanProgress{Stage: "done", Total: 0, Processed: 0, Done: true})
		return nil
	}

	type res struct{ host string; ips []string; err error }
	in := make(chan string)
	out := make(chan res)
	var wg sync.WaitGroup

	workers := cfg.MaxWorkers
	if workers < 1 { workers = 40 }
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for h := range in {
				ips, e := dnsr.ResolveA(ctx, h)
				out <- res{host: h, ips: ips, err: e}
			}
		}()
	}
	go func() {
		for _, h := range subs { in <- h }
		close(in)
		wg.Wait()
		close(out)
	}()

	now := time.Now().UTC()
	targetSet := map[string]struct{}{}
	for _, ip := range usedIPs { targetSet[strings.TrimSpace(ip)] = struct{}{} }

	var processed, found, matched int
	hub.Broadcast(ScanProgress{Stage: "resolve", Total: total, Processed: 0, Found: 0, Matched: 0})

	for r := range out {
		processed++
		cur := r.host

		if r.err == nil && len(r.ips) > 0 {
			found++

			hostID, err := st.UpsertHost(ctx, r.host)
			if err == nil {
				for _, ip := range r.ips {
					_ = st.UpsertResolution(ctx, hostID, ip, now)
				}
				if res, err := httpcheck.Check(ctx, r.host, cfg.HTTPTimeoutSec); err == nil {
					_ = st.InsertHTTPCheck(ctx, hostID, res.Status, res.LatencyMS, res.TLSNotAfter, now)
				}
				payload, _ := json.Marshal(map[string]any{"host": r.host, "ips": r.ips, "when": now})
				_ = st.InsertEvent(ctx, "found_host", &hostID, payload)

				if cfg.FilterByIP {
					for _, ip := range r.ips {
						if _, ok := targetSet[ip]; ok {
							matched++
							mpayload, _ := json.Marshal(map[string]any{"host": r.host, "ip": ip, "when": now})
							_ = st.InsertEvent(ctx, "match_target_ip", &hostID, mpayload)
							break
						}
					}
				}
			}
		}

		hub.Broadcast(ScanProgress{
			Stage:     "resolve",
			Total:     total,
			Processed: processed,
			Found:     found,
			Matched:   matched,
			Current:   cur,
		})
	}

	hub.Broadcast(ScanProgress{Stage: "done", Total: total, Processed: processed, Found: found, Matched: matched, Done: true})
	log.Printf("[scan] done domain=%s total=%d found=%d matched=%d", domain, total, found, matched)
	return nil
}

func union(a, b []string) []string {
	set := map[string]struct{}{}
	for _, x := range a { set[x] = struct{}{} }
	for _, x := range b { set[x] = struct{}{} }
	out := make([]string, 0, len(set))
	for k := range set { out = append(out, k) }
	sort.Strings(out)
	return out
}
