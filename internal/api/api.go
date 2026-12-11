package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"auraseek/internal/cli"
	"auraseek/internal/crawler"
	"auraseek/internal/indexer"
	"auraseek/internal/logger"
	"auraseek/internal/storage"
)

type Server struct {
	indexer *indexer.Indexer
	crawler *crawler.Crawler
	store   *storage.Store
}

func NewServer(idx *indexer.Indexer, crw *crawler.Crawler, st *storage.Store) *Server {
	return &Server{
		indexer: idx,
		crawler: crw,
		store:   st,
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/search", s.handleSearch)
	mux.HandleFunc("GET /api/suggest", s.handleSuggest)
	mux.HandleFunc("POST /api/crawl", s.handleStartCrawl)
	mux.HandleFunc("POST /api/crawl/batch", s.handleStartCrawlBatch)
	mux.HandleFunc("POST /api/crawl/stop", s.handleStopCrawl)
	mux.HandleFunc("POST /api/crawl/resume", s.handleResumeCrawl)
	mux.HandleFunc("GET /api/crawl/status", s.handleCrawlStatus)
	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("GET /api/graph", s.handleGraph)
	mux.HandleFunc("GET /api/recent", s.handleRecent)
	mux.HandleFunc("GET /api/domains/discovered", s.handleDiscoveredDomains)
	mux.HandleFunc("POST /api/domains/queue", s.handleQueueDiscoveredDomain)
	mux.HandleFunc("POST /api/domains/dismiss", s.handleDismissDiscoveredDomain)
	mux.HandleFunc("GET /api/blocklist", s.handleGetBlocklist)
	mux.HandleFunc("POST /api/blocklist/add", s.handleAddBlocklist)
	mux.HandleFunc("POST /api/blocklist/remove", s.handleRemoveBlocklist)
	mux.HandleFunc("POST /api/blocklist/bulk-add", s.handleBulkAddBlocklist)
	mux.HandleFunc("GET /api/allowlist", s.handleGetAllowlist)
	mux.HandleFunc("POST /api/allowlist/add", s.handleAddAllowlist)
	mux.HandleFunc("POST /api/allowlist/remove", s.handleRemoveAllowlist)
	mux.HandleFunc("POST /api/allowlist/bulk-add", s.handleBulkAddAllowlist)
	mux.HandleFunc("GET /api/filter-mode", s.handleGetFilterMode)
	mux.HandleFunc("POST /api/filter-mode", s.handleSetFilterMode)
	mux.HandleFunc("GET /api/icon", s.handleFaviconIcon)
	mux.HandleFunc("GET /api/image-proxy", s.handleImageProxy)
	mux.HandleFunc("GET /api/snapshot", s.handleSnapshot)
	mux.HandleFunc("GET /api/pagerank", s.handleGetPageRank)
	mux.HandleFunc("POST /api/pagerank/recompute", s.handleRecomputePageRank)
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("GET /api/logs", s.handleGetLogs)
	mux.HandleFunc("GET /api/logs/stream", s.handleStreamLogs)
	mux.HandleFunc("POST /api/logs/clear", s.handleClearLogs)
	mux.HandleFunc("GET /api/crashes", s.handleGetCrashes)
	mux.HandleFunc("POST /api/crashes/clear", s.handleClearCrashes)
	mux.HandleFunc("GET /api/recrawl-policies", s.handleListRecrawlPolicies)
	mux.HandleFunc("POST /api/recrawl-policies", s.handleSaveRecrawlPolicy)
	mux.HandleFunc("DELETE /api/recrawl-policies", s.handleDeleteRecrawlPolicy)
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"version":    cli.Version,
		"commit":     cli.Commit,
		"build_date": cli.BuildDate,
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	searchType := strings.ToLower(r.URL.Query().Get("type"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	domain := r.URL.Query().Get("domain")
	sortBy := strings.ToLower(r.URL.Query().Get("sort"))

	var sinceTime time.Time
	switch strings.ToLower(r.URL.Query().Get("since")) {
	case "24h":
		sinceTime = time.Now().Add(-24 * time.Hour)
	case "7d":
		sinceTime = time.Now().Add(-7 * 24 * time.Hour)
	case "30d":
		sinceTime = time.Now().Add(-30 * 24 * time.Hour)
	}

	searchOpts := indexer.SearchOptions{
		Query:  q,
		Domain: domain,
		Since:  sinceTime,
		SortBy: sortBy,
		Page:   page,
		Limit:  limit,
		Ranker: s.store.GetPageRank,
	}

	var resp *indexer.SearchResponse
	var err error

	if searchType == "image" || searchType == "images" {
		resp, err = s.indexer.SearchImagesWithOptions(r.Context(), searchOpts)
	} else {
		resp, err = s.indexer.SearchWithOptions(r.Context(), searchOpts)
	}

	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if resp.Total > 0 && strings.TrimSpace(q) != "" {
		_ = s.store.RecordQuery(q)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []string{}})
		return
	}

	history := s.store.SuggestQueries(q, 5)
	titles, _ := s.indexer.SuggestTitles(r.Context(), q, 5)

	seen := make(map[string]bool)
	var suggestions []string
	for _, item := range append(history, titles...) {
		lower := strings.ToLower(strings.TrimSpace(item))
		if lower != "" && !seen[lower] {
			seen[lower] = true
			suggestions = append(suggestions, item)
			if len(suggestions) >= 8 {
				break
			}
		}
	}

	if suggestions == nil {
		suggestions = []string{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"query":       q,
		"suggestions": suggestions,
	})
}

func (s *Server) handleStartCrawl(w http.ResponseWriter, r *http.Request) {
	var req crawler.CrawlRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	job, err := s.crawler.StartJob(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusAccepted, job)
}

type BatchCrawlRequest struct {
	TargetURLs           []string `json:"target_urls"`
	MaxDepth             int      `json:"max_depth"`
	MaxPages             *int     `json:"max_pages"`
	UnlimitedPages       bool     `json:"unlimited_pages"`
	RateLimitMs          int      `json:"rate_limit_ms"`
	RenderJS             bool     `json:"render_js"`
	Concurrency          int      `json:"concurrency"`
	IncludePaths         string   `json:"include_paths"`
	ExcludePaths         string   `json:"exclude_paths"`
	FollowSubdomains     bool     `json:"follow_subdomains"`
	UserAgent            string   `json:"user_agent"`
	TimeoutSeconds       int      `json:"timeout_seconds"`
	SkipImages           bool     `json:"skip_images"`
	AutoCrawlDiscovered  bool     `json:"auto_crawl_discovered"`
	MaxDiscoveredDomains int      `json:"max_discovered_domains"`
}

func (s *Server) handleStartCrawlBatch(w http.ResponseWriter, r *http.Request) {
	var batchReq BatchCrawlRequest
	if err := json.NewDecoder(r.Body).Decode(&batchReq); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if len(batchReq.TargetURLs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target_urls cannot be empty"})
		return
	}

	var jobs []*storage.CrawlJob
	var errs []string

	for _, rawURL := range batchReq.TargetURLs {
		target := strings.TrimSpace(rawURL)
		if target == "" {
			continue
		}
		req := crawler.CrawlRequest{
			TargetURL:            target,
			MaxDepth:             batchReq.MaxDepth,
			MaxPages:             batchReq.MaxPages,
			UnlimitedPages:       batchReq.UnlimitedPages,
			RateLimitMs:          batchReq.RateLimitMs,
			RenderJS:             batchReq.RenderJS,
			Concurrency:          batchReq.Concurrency,
			IncludePaths:         batchReq.IncludePaths,
			ExcludePaths:         batchReq.ExcludePaths,
			FollowSubdomains:     batchReq.FollowSubdomains,
			UserAgent:            batchReq.UserAgent,
			TimeoutSeconds:       batchReq.TimeoutSeconds,
			SkipImages:           batchReq.SkipImages,
			AutoCrawlDiscovered:  batchReq.AutoCrawlDiscovered,
			MaxDiscoveredDomains: batchReq.MaxDiscoveredDomains,
		}
		job, err := s.crawler.StartJob(req)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %s", target, err.Error()))
		} else {
			jobs = append(jobs, job)
		}
	}

	if len(jobs) == 0 && len(errs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":  "failed to queue any target URLs",
			"errors": errs,
		})
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"queued": len(jobs),
		"jobs":   jobs,
		"errors": errs,
	})
}

func (s *Server) handleStopCrawl(w http.ResponseWriter, r *http.Request) {
	jobID := r.URL.Query().Get("id")
	if jobID == "" {
		jobID = r.URL.Query().Get("job_id")
	}

	if jobID == "" && r.Body != nil {
		var req struct {
			JobID string `json:"job_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		jobID = req.JobID
	}

	jobID = strings.TrimSpace(jobID)

	// If jobID is "all", stop all active jobs
	if strings.EqualFold(jobID, "all") {
		stoppedCount := s.crawler.StopAllJobs()
		writeJSON(w, http.StatusOK, map[string]any{
			"stopped":       true,
			"stopped_count": stoppedCount,
			"message":       fmt.Sprintf("Stopped %d active crawler jobs", stoppedCount),
		})
		return
	}

	if jobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}

	stopped := s.crawler.StopJob(jobID)
	if !stopped {
		// Job might be in queued state or already stopped in memory; ensure store reflects cancellation
		job, err := s.store.GetJob(jobID)
		if err == nil && job != nil && (job.Status == "running" || job.Status == "queued") {
			job.Status = "cancelled"
			job.QueueSize = 0
			_ = s.store.SaveJob(job)
			writeJSON(w, http.StatusOK, map[string]any{"stopped": true, "job_id": jobID, "status": "cancelled"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"stopped": false, "message": "job was not actively running or already completed"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"stopped": true, "job_id": jobID, "status": "cancelled"})
}

func (s *Server) handleCrawlStatus(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.store.ListJobs()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Double-check active jobs: any job in store as running or queued that isn't actively executing in memory is interrupted
	for i := range jobs {
		if (jobs[i].Status == "running" || jobs[i].Status == "queued") && !s.crawler.IsJobActive(jobs[i].ID) {
			jobs[i].Status = "interrupted"
			jobs[i].QueueSize = 0
			_ = s.store.SaveJob(jobs[i])
		}
	}

	totalPages, _ := s.indexer.TotalPages(r.Context())
	totalImages, _ := s.indexer.TotalImages(r.Context())
	activeCount := s.crawler.ActiveJobsCount()
	totalDbBytes, bboltBytes, indexBytes := s.getStorageSizes()
	dataUsageBytes, _ := s.store.GetTotalDataUsage()

	writeJSON(w, http.StatusOK, map[string]any{
		"jobs": jobs,
		"stats": map[string]any{
			"indexed_pages":        totalPages,
			"indexed_images":       totalImages,
			"active_jobs":          activeCount,
			"db_size_bytes":        totalDbBytes,
			"db_size_formatted":    formatBytes(totalDbBytes),
			"bbolt_size_bytes":     bboltBytes,
			"bbolt_size_formatted": formatBytes(bboltBytes),
			"index_size_bytes":     indexBytes,
			"index_size_formatted": formatBytes(indexBytes),
			"data_usage_bytes":     dataUsageBytes,
			"data_usage_formatted": formatBytes(dataUsageBytes),
		},
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	totalPages, err := s.indexer.TotalPages(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	totalImages, _ := s.indexer.TotalImages(r.Context())
	totalDbBytes, bboltBytes, indexBytes := s.getStorageSizes()
	dataUsageBytes, _ := s.store.GetTotalDataUsage()

	writeJSON(w, http.StatusOK, map[string]any{
		"indexed_pages":        totalPages,
		"indexed_images":       totalImages,
		"active_jobs":          s.crawler.ActiveJobsCount(),
		"db_size_bytes":        totalDbBytes,
		"db_size_formatted":    formatBytes(totalDbBytes),
		"bbolt_size_bytes":     bboltBytes,
		"bbolt_size_formatted": formatBytes(bboltBytes),
		"index_size_bytes":     indexBytes,
		"index_size_formatted": formatBytes(indexBytes),
		"data_usage_bytes":     dataUsageBytes,
		"data_usage_formatted": formatBytes(dataUsageBytes),
	})
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func (s *Server) getStorageSizes() (totalBytes, bboltBytes, indexBytes int64) {
	if s.store != nil {
		bboltBytes, _ = s.store.DiskSize()
	}
	if s.indexer != nil {
		indexBytes, _ = s.indexer.DiskSize()
	}
	totalBytes = bboltBytes + indexBytes
	return totalBytes, bboltBytes, indexBytes
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	graph, err := s.store.GetGraph()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, graph)
}

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	pageLimit := 8
	imageLimit := 12
	if p := r.URL.Query().Get("page_limit"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n <= 50 {
			pageLimit = n
		}
	}
	if img := r.URL.Query().Get("image_limit"); img != "" {
		if n, err := strconv.Atoi(img); err == nil && n > 0 && n <= 50 {
			imageLimit = n
		}
	}

	pages, images, err := s.indexer.GetRecent(r.Context(), pageLimit, imageLimit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pages":  pages,
		"images": images,
	})
}

func (s *Server) handleDiscoveredDomains(w http.ResponseWriter, r *http.Request) {
	sortField := r.URL.Query().Get("sort")
	order := r.URL.Query().Get("order")
	statusFilter := r.URL.Query().Get("status")
	search := r.URL.Query().Get("q")

	domains, counts, err := s.store.ListDiscoveredDomainsFiltered(sortField, order, statusFilter, search)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if domains == nil {
		domains = []storage.DiscoveredDomain{}
	}

	filterMode, _ := s.store.GetFilterMode()
	if filterMode == "" {
		filterMode = "blocklist"
	}

	type DiscoveredDomainWithMode struct {
		storage.DiscoveredDomain
		IsAllowed bool `json:"is_allowed"`
	}

	var enriched []DiscoveredDomainWithMode
	for _, d := range domains {
		allowed, _ := s.store.IsDomainAllowed(d.Domain)
		enriched = append(enriched, DiscoveredDomainWithMode{
			DiscoveredDomain: d,
			IsAllowed:        allowed,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"domains":     enriched,
		"count":       len(domains),
		"counts":      counts,
		"filter_mode": filterMode,
	})
}

type QueueDiscoveredRequest struct {
	Domain      string   `json:"domain"`
	Domains     []string `json:"domains"`
	MaxDepth    int      `json:"max_depth"`
	MaxPages    *int     `json:"max_pages"`
	Concurrency int      `json:"concurrency"`
	RenderJS    bool     `json:"render_js"`
}

func (s *Server) handleQueueDiscoveredDomain(w http.ResponseWriter, r *http.Request) {
	var req QueueDiscoveredRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	targets := req.Domains
	if len(targets) == 0 && req.Domain != "" {
		targets = append(targets, req.Domain)
	}
	if len(targets) == 0 {
		if d := r.URL.Query().Get("domain"); d != "" {
			targets = append(targets, d)
		}
	}

	if len(targets) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain or domains parameter required"})
		return
	}

	depth := req.MaxDepth
	if depth <= 0 {
		depth = 2
	}
	pages := 50
	if req.MaxPages != nil && *req.MaxPages > 0 {
		pages = *req.MaxPages
	}

	var jobs []*storage.CrawlJob
	var errs []string

	for _, d := range targets {
		domain := strings.TrimSpace(d)
		if domain == "" {
			continue
		}
		targetURL := domain
		if !strings.HasPrefix(strings.ToLower(targetURL), "http://") && !strings.HasPrefix(strings.ToLower(targetURL), "https://") {
			targetURL = "https://" + targetURL
		}

		crawlReq := crawler.CrawlRequest{
			TargetURL:   targetURL,
			MaxDepth:    depth,
			MaxPages:    &pages,
			Concurrency: req.Concurrency,
			RenderJS:    req.RenderJS,
		}
		job, err := s.crawler.StartJob(crawlReq)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %s", domain, err.Error()))
		} else {
			jobs = append(jobs, job)
			_ = s.store.UpdateDiscoveredDomainStatus(domain, "queued")
		}
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"queued": len(jobs),
		"jobs":   jobs,
		"errors": errs,
	})
}

func (s *Server) handleDismissDiscoveredDomain(w http.ResponseWriter, r *http.Request) {
	var targets []string
	if r.Body != nil {
		var req struct {
			Domain  string   `json:"domain"`
			Domains []string `json:"domains"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		targets = req.Domains
		if len(targets) == 0 && req.Domain != "" {
			targets = append(targets, req.Domain)
		}
	}
	if len(targets) == 0 {
		if d := r.URL.Query().Get("domain"); d != "" {
			targets = append(targets, d)
		}
	}

	if len(targets) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain or domains parameter required"})
		return
	}

	dismissed := 0
	for _, d := range targets {
		norm := strings.TrimSpace(d)
		if norm != "" {
			if err := s.store.DismissDiscoveredDomain(norm); err == nil {
				dismissed++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"dismissed": true,
		"count":     dismissed,
	})
}

func (s *Server) handleGetBlocklist(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListBlocklist()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if list == nil {
		list = []storage.BlocklistEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"blocklist": list,
		"count":     len(list),
	})
}

type AddBlocklistRequest struct {
	Domain string `json:"domain"`
	Reason string `json:"reason"`
}

func (s *Server) handleAddBlocklist(w http.ResponseWriter, r *http.Request) {
	var req AddBlocklistRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Domain == "" {
		req.Domain = r.URL.Query().Get("domain")
	}
	if req.Reason == "" {
		req.Reason = r.URL.Query().Get("reason")
	}

	norm := storage.NormalizeDomain(req.Domain)
	if norm == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain is required"})
		return
	}

	// 1. Add to persistent blocklist & cancel matching jobs in storage
	if err := s.store.AddToBlocklist(norm, req.Reason); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// 2. Abort active memory crawler jobs for this domain
	stoppedJobs := s.crawler.StopJobsForDomain(norm)

	// 3. Purge existing indexed documents from search index
	purgedDocs, err := s.indexer.DeleteByDomain(r.Context(), norm)
	if err != nil {
		log.Printf("[api] warning: purge index for %s failed: %v", norm, err)
	}

	// 4. Purge cached snapshots from bbolt
	_, _ = s.store.DeleteSnapshotsByDomain(norm)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "blocked",
		"domain":       norm,
		"stopped_jobs": stoppedJobs,
		"purged_docs":  purgedDocs,
	})
}

type BulkBlocklistRequest struct {
	Domains []string `json:"domains"`
	Reason  string   `json:"reason"`
}

func (s *Server) handleBulkAddBlocklist(w http.ResponseWriter, r *http.Request) {
	var req BulkBlocklistRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if len(req.Domains) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domains list cannot be empty"})
		return
	}

	blockedCount := 0
	totalPurged := 0
	totalStopped := 0

	for _, d := range req.Domains {
		norm := storage.NormalizeDomain(d)
		if norm == "" {
			continue
		}
		if err := s.store.AddToBlocklist(norm, req.Reason); err == nil {
			blockedCount++
			stopped := s.crawler.StopJobsForDomain(norm)
			totalStopped += stopped
			purged, _ := s.indexer.DeleteByDomain(r.Context(), norm)
			totalPurged += purged
			_, _ = s.store.DeleteSnapshotsByDomain(norm)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "blocked",
		"count":        blockedCount,
		"stopped_jobs": totalStopped,
		"purged_docs":  totalPurged,
	})
}

func (s *Server) handleRemoveBlocklist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Domain == "" {
		req.Domain = r.URL.Query().Get("domain")
	}

	norm := storage.NormalizeDomain(req.Domain)
	if norm == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain is required"})
		return
	}

	if err := s.store.RemoveFromBlocklist(norm); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "unblocked",
		"domain": norm,
	})
}

func (s *Server) handleGetFilterMode(w http.ResponseWriter, r *http.Request) {
	mode, err := s.store.GetFilterMode()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": mode,
	})
}

func (s *Server) handleSetFilterMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Mode == "" {
		req.Mode = r.URL.Query().Get("mode")
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "blocklist" && mode != "allowlist" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mode must be 'blocklist' or 'allowlist'"})
		return
	}

	if err := s.store.SetFilterMode(mode); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	stopped := 0
	if mode == "allowlist" {
		stopped = s.crawler.StopJobsForUnpermittedDomains()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mode":         mode,
		"stopped_jobs": stopped,
	})
}

func (s *Server) handleGetAllowlist(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListAllowlist()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if list == nil {
		list = []storage.AllowlistEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"allowlist": list,
		"count":     len(list),
	})
}

type AddAllowlistRequest struct {
	Domain string `json:"domain"`
	Reason string `json:"reason"`
}

func (s *Server) handleAddAllowlist(w http.ResponseWriter, r *http.Request) {
	var req AddAllowlistRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Domain == "" {
		req.Domain = r.URL.Query().Get("domain")
	}
	if req.Reason == "" {
		req.Reason = r.URL.Query().Get("reason")
	}

	norm := storage.NormalizeDomain(req.Domain)
	if norm == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain is required"})
		return
	}

	if err := s.store.AddToAllowlist(norm, req.Reason); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "allowed",
		"domain": norm,
	})
}

func (s *Server) handleBulkAddAllowlist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domains []string `json:"domains"`
		Reason  string   `json:"reason"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if len(req.Domains) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domains list cannot be empty"})
		return
	}

	addedCount := 0
	for _, d := range req.Domains {
		norm := storage.NormalizeDomain(d)
		if norm == "" {
			continue
		}
		if err := s.store.AddToAllowlist(norm, req.Reason); err == nil {
			addedCount++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "allowed",
		"count":  addedCount,
	})
}

func (s *Server) handleRemoveAllowlist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Domain == "" {
		req.Domain = r.URL.Query().Get("domain")
	}

	norm := storage.NormalizeDomain(req.Domain)
	if norm == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain is required"})
		return
	}

	if err := s.store.RemoveFromAllowlist(norm); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "removed",
		"domain": norm,
	})
}

const fallbackSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#71717a" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/></svg>`

func (s *Server) handleFaviconIcon(w http.ResponseWriter, r *http.Request) {
	domain := storage.NormalizeDomain(r.URL.Query().Get("domain"))
	if domain == "" {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(fallbackSVG))
		return
	}

	// 1. Check cached favicon
	if data, cType, found := s.store.GetFavicon(domain); found && len(data) > 0 {
		w.Header().Set("Content-Type", cType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
		return
	}

	// 2. Fetch from origin with 2-second timeout
	client := &http.Client{Timeout: 2 * time.Second}
	iconURLs := []string{
		"https://" + domain + "/favicon.ico",
		"http://" + domain + "/favicon.ico",
		"https://" + domain + "/favicon.png",
	}

	for _, u := range iconURLs {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; GoSearch/1.0)")
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
			_ = resp.Body.Close()
			if err == nil && len(body) > 0 {
				cType := resp.Header.Get("Content-Type")
				if cType == "" || strings.Contains(cType, "text") || strings.Contains(cType, "html") {
					cType = "image/x-icon"
				}
				_ = s.store.SaveFavicon(domain, body, cType)
				w.Header().Set("Content-Type", cType)
				w.Header().Set("Cache-Control", "public, max-age=86400")
				_, _ = w.Write(body)
				return
			}
		}
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
	}

	// 3. Fallback to clean SVG icon
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(fallbackSVG))
}

func (s *Server) handleGetPageRank(w http.ResponseWriter, r *http.Request) {
	scores, err := s.store.GetAllPageRanks()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scores": scores,
		"count":  len(scores),
	})
}

func (s *Server) handleRecomputePageRank(w http.ResponseWriter, r *http.Request) {
	scores, took, err := s.store.ComputePageRank()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "PageRank recomputed successfully",
		"count":   len(scores),
		"took_ms": took.Milliseconds(),
		"scores":  scores,
	})
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	pageURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if pageURL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "url parameter is required"})
		return
	}

	htmlContent, err := s.store.GetSnapshot(pageURL)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("no snapshot available for %s", pageURL)})
		return
	}

	// Security sandbox headers for safe inline rendering
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline' https: http:; img-src data: https: http:; font-src data: https: http:; frame-ancestors 'self'; script-src 'none';")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(htmlContent))
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 100
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}

	entries := logger.GetHub().GetRecentLogs(limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"logs":  entries,
		"count": len(entries),
	})
}

func (s *Server) handleStreamLogs(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch, unsubscribe := logger.GetHub().Subscribe()
	defer unsubscribe()

	// Initial recent logs dump
	for _, entry := range logger.GetHub().GetRecentLogs(50) {
		data, _ := json.Marshal(entry)
		fmt.Fprintf(w, "data: %s\n\n", data)
	}
	flusher.Flush()

	notify := r.Context().Done()
	for {
		select {
		case <-notify:
			return
		case entry, ok := <-ch:
			if !ok {
				return
			}
			data, err := json.Marshal(entry)
			if err == nil {
				fmt.Fprintf(w, "data: %s\n\n", data)
				flusher.Flush()
			}
		}
	}
}

func (s *Server) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	logger.GetHub().ClearLogs()
	writeJSON(w, http.StatusOK, map[string]string{"message": "logs cleared"})
}

func (s *Server) handleGetCrashes(w http.ResponseWriter, r *http.Request) {
	crashes := logger.GetHub().GetCrashes()
	writeJSON(w, http.StatusOK, map[string]any{
		"crashes": crashes,
		"count":   len(crashes),
	})
}

func (s *Server) handleClearCrashes(w http.ResponseWriter, r *http.Request) {
	logger.GetHub().ClearCrashes()
	writeJSON(w, http.StatusOK, map[string]string{"message": "crashes cleared"})
}

func (s *Server) handleResumeCrawl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		JobID string `json:"job_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.JobID == "" {
		req.JobID = r.URL.Query().Get("job_id")
	}
	if strings.TrimSpace(req.JobID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}
	job, err := s.crawler.ResumeJob(strings.TrimSpace(req.JobID))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleListRecrawlPolicies(w http.ResponseWriter, r *http.Request) {
	policies, err := s.store.ListRecrawlPolicies()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if policies == nil {
		policies = []storage.RecrawlPolicy{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policies": policies,
		"count":    len(policies),
	})
}

func (s *Server) handleSaveRecrawlPolicy(w http.ResponseWriter, r *http.Request) {
	var p storage.RecrawlPolicy
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(p.TargetURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target_url is required"})
		return
	}
	if p.MaxDepth <= 0 {
		p.MaxDepth = 2
	}
	if p.MaxPages <= 0 {
		p.MaxPages = 50
	}
	if err := s.store.SaveRecrawlPolicy(p); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleDeleteRecrawlPolicy(w http.ResponseWriter, r *http.Request) {
	targetURL := strings.TrimSpace(r.URL.Query().Get("target_url"))
	if targetURL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target_url query parameter is required"})
		return
	}
	if err := s.store.DeleteRecrawlPolicy(targetURL); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

var imageProxyClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     30 * time.Second,
	},
}

func (s *Server) handleImageProxy(w http.ResponseWriter, r *http.Request) {
	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawURL == "" {
		http.Error(w, "url parameter required", http.StatusBadRequest)
		return
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		http.Error(w, "invalid url scheme", http.StatusBadRequest)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, rawURL, nil)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")

	if ref := strings.TrimSpace(r.URL.Query().Get("ref")); ref != "" {
		if refParsed, err := url.Parse(ref); err == nil && (refParsed.Scheme == "http" || refParsed.Scheme == "https") {
			req.Header.Set("Referer", ref)
		}
	}

	resp, err := imageProxyClient.Do(req)
	if err != nil {
		http.Error(w, "upstream fetch failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		http.Error(w, "upstream status error", http.StatusBadGateway)
		return
	}

	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 10*1024*1024))
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
