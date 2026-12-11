package crawler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"auraseek/internal/extractor"
	"auraseek/internal/indexer"
	"auraseek/internal/storage"
)

type CrawlRequest struct {
	TargetURL            string `json:"target_url"`
	MaxDepth             int    `json:"max_depth"`
	MaxPages             *int   `json:"max_pages"`
	UnlimitedPages       bool   `json:"unlimited_pages"`
	RateLimitMs          int    `json:"rate_limit_ms"`
	RenderJS             bool   `json:"render_js"`
	Concurrency          int    `json:"concurrency"`
	IncludePaths         string `json:"include_paths"`
	ExcludePaths         string `json:"exclude_paths"`
	FollowSubdomains     bool   `json:"follow_subdomains"`
	UserAgent            string `json:"user_agent"`
	TimeoutSeconds       int    `json:"timeout_seconds"`
	SkipImages           bool   `json:"skip_images"`
	AutoSitemap          bool   `json:"auto_sitemap"`
	AutoCrawlDiscovered  bool   `json:"auto_crawl_discovered"`
	MaxDiscoveredDomains int    `json:"max_discovered_domains"`
	IsChildDiscovery     bool   `json:"is_child_discovery"`
}

var ignoredDiscoveryDomains = map[string]bool{
	"facebook.com":   true,
	"twitter.com":    true,
	"x.com":          true,
	"instagram.com":  true,
	"youtube.com":    true,
	"youtu.be":       true,
	"linkedin.com":   true,
	"google.com":     true,
	"apple.com":      true,
	"tiktok.com":     true,
	"pinterest.com":  true,
	"reddit.com":     true,
	"schema.org":     true,
	"w3.org":         true,
	"cloudflare.com": true,
}

func isIgnoredDiscoveryDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return true
	}
	if ignoredDiscoveryDomains[domain] {
		return true
	}
	for blocked := range ignoredDiscoveryDomains {
		if strings.HasSuffix(domain, "."+blocked) {
			return true
		}
	}
	return false
}

type Crawler struct {
	store          *storage.Store
	indexer        *indexer.Indexer
	staticFetcher  *StaticFetcher
	dynamicFetcher *DynamicFetcher
	activeJobsMu   sync.Mutex
	activeJobIDs   map[string]context.CancelFunc
}

func New(
	store *storage.Store,
	indexer *indexer.Indexer,
	staticFetcher *StaticFetcher,
	dynamicFetcher *DynamicFetcher,
) *Crawler {
	c := &Crawler{
		store:          store,
		indexer:        indexer,
		staticFetcher:  staticFetcher,
		dynamicFetcher: dynamicFetcher,
		activeJobIDs:   make(map[string]context.CancelFunc),
	}
	c.recoverStaleJobs()
	go c.runRecrawlScheduler()
	return c
}

func (c *Crawler) runRecrawlScheduler() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		policies, err := c.store.ListRecrawlPolicies()
		if err != nil {
			continue
		}
		now := time.Now()
		for _, p := range policies {
			if !p.Enabled || p.NextRunAt.After(now) {
				continue
			}

			// Check if a job for this domain is already active
			parsed, err := url.Parse(p.TargetURL)
			if err == nil && parsed.Hostname() != "" && c.hasActiveJobForDomain(parsed.Hostname()) {
				p.NextRunAt = now.Add(time.Duration(p.IntervalHours) * time.Hour)
				_ = c.store.SaveRecrawlPolicy(p)
				continue
			}

			maxPages := p.MaxPages
			req := CrawlRequest{
				TargetURL: p.TargetURL,
				MaxDepth:  p.MaxDepth,
				MaxPages:  &maxPages,
				RenderJS:  p.RenderJS,
			}
			if _, err := c.StartJob(req); err != nil {
				log.Printf("[scheduler] failed to start recrawl for %s: %v", p.TargetURL, err)
			} else {
				log.Printf("[scheduler] triggered scheduled recrawl for %s (every %dh)", p.TargetURL, p.IntervalHours)
			}

			p.LastRunAt = now
			p.NextRunAt = now.Add(time.Duration(p.IntervalHours) * time.Hour)
			_ = c.store.SaveRecrawlPolicy(p)
		}
	}
}

func (c *Crawler) hasActiveJobForDomain(domain string) bool {
	jobs, err := c.store.ListJobs()
	if err != nil {
		return false
	}
	c.activeJobsMu.Lock()
	defer c.activeJobsMu.Unlock()
	for _, j := range jobs {
		if _, active := c.activeJobIDs[j.ID]; active {
			if parsed, err := url.Parse(j.TargetURL); err == nil {
				if strings.EqualFold(parsed.Hostname(), domain) {
					return true
				}
			}
		}
	}
	return false
}

func (c *Crawler) StartJob(req CrawlRequest) (*storage.CrawlJob, error) {
	targetURL := strings.TrimSpace(req.TargetURL)
	if !strings.HasPrefix(strings.ToLower(targetURL), "http://") && !strings.HasPrefix(strings.ToLower(targetURL), "https://") {
		targetURL = "https://" + targetURL
	}
	req.TargetURL = targetURL

	parsed, err := url.Parse(req.TargetURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid target url (must start with http:// or https://): %s", req.TargetURL)
	}

	// Auto-add any submitted crawl domain to the universal allowlist (unless blocked)
	if blocked, _ := c.store.IsDomainBlocked(parsed.Hostname()); !blocked {
		_ = c.store.AddToAllowlist(parsed.Hostname(), "Auto-added on crawl submission")
	}

	if permitted, _ := c.store.IsDomainPermitted(parsed.Hostname()); !permitted {
		mode, _ := c.store.GetFilterMode()
		return nil, fmt.Errorf("domain %s is not permitted under %s mode", parsed.Hostname(), mode)
	}

	if req.MaxDepth <= 0 {
		req.MaxDepth = 2
	}
	maxPages := 50
	if req.UnlimitedPages {
		maxPages = 0 // 0 indicates unlimited pages
	} else if req.MaxPages != nil {
		if *req.MaxPages <= 0 {
			maxPages = 0 // 0 indicates unlimited pages
		} else {
			maxPages = *req.MaxPages
		}
	}
	if req.RateLimitMs <= 0 {
		req.RateLimitMs = 500
	}
	if req.Concurrency <= 0 {
		req.Concurrency = 1
	}
	if req.Concurrency > 10 {
		req.Concurrency = 10
	}
	if req.TimeoutSeconds <= 0 {
		req.TimeoutSeconds = 15
	}
	if req.TimeoutSeconds > 60 {
		req.TimeoutSeconds = 60
	}
	if req.MaxDiscoveredDomains <= 0 {
		req.MaxDiscoveredDomains = 10
	}
	if req.MaxDiscoveredDomains > 50 {
		req.MaxDiscoveredDomains = 50
	}

	jobID := fmt.Sprintf("job_%d", time.Now().UnixNano())
	job := &storage.CrawlJob{
		ID:                   jobID,
		TargetURL:            req.TargetURL,
		MaxDepth:             req.MaxDepth,
		MaxPages:             maxPages,
		RateLimitMs:          req.RateLimitMs,
		RenderJS:             req.RenderJS,
		Concurrency:          req.Concurrency,
		IncludePaths:         strings.TrimSpace(req.IncludePaths),
		ExcludePaths:         strings.TrimSpace(req.ExcludePaths),
		FollowSubdomains:     req.FollowSubdomains,
		UserAgent:            strings.TrimSpace(req.UserAgent),
		TimeoutSeconds:       req.TimeoutSeconds,
		SkipImages:           req.SkipImages,
		AutoCrawlDiscovered:  req.AutoCrawlDiscovered,
		MaxDiscoveredDomains: req.MaxDiscoveredDomains,
		Status:               "queued",
		PagesVisited:         0,
		QueueSize:            1,
		CreatedAt:            time.Now(),
		UpdatedAt:            time.Now(),
	}

	if err := c.store.SaveJob(job); err != nil {
		return nil, fmt.Errorf("save job: %w", err)
	}

	// Update domain status in discovered domains catalog if present
	_ = c.store.UpdateDiscoveredDomainStatus(parsed.Hostname(), "crawled")

	// Enqueue root item
	if err := c.store.Enqueue(storage.QueueItem{
		JobID: jobID,
		URL:   req.TargetURL,
		Depth: 0,
	}); err != nil {
		return nil, fmt.Errorf("enqueue root url: %w", err)
	}

	// Ingest sitemap URLs if enabled (default true when not explicitly set false)
	if req.AutoSitemap {
		go func(targetURL, jID, incPaths, excPaths string) {
			smCtx, smCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer smCancel()
			smURLs, err := DiscoverSitemapURLs(smCtx, targetURL, 300)
			if err == nil && len(smURLs) > 0 {
				for _, u := range smURLs {
					if isAllowedPath(u, incPaths, excPaths) {
						_ = c.store.Enqueue(storage.QueueItem{
							JobID: jID,
							URL:   u,
							Depth: 1,
						})
					}
				}
			}
		}(req.TargetURL, jobID, job.IncludePaths, job.ExcludePaths)
	}

	// Launch async background worker for this crawl job
	jobCtx, cancel := context.WithCancel(context.Background())
	c.activeJobsMu.Lock()
	c.activeJobIDs[jobID] = cancel
	c.activeJobsMu.Unlock()

	go c.runJob(jobCtx, jobID, req.IsChildDiscovery)

	return job, nil
}

// ResumeJob resumes an interrupted, cancelled, or failed Crawl Job from its persisted queue and visited state.
func (c *Crawler) ResumeJob(jobID string) (*storage.CrawlJob, error) {
	job, err := c.store.GetJob(jobID)
	if err != nil || job == nil {
		return nil, fmt.Errorf("job %s not found", jobID)
	}
	if job.Status != "interrupted" && job.Status != "cancelled" && job.Status != "failed" {
		return nil, fmt.Errorf("job %s cannot be resumed (status: %s)", jobID, job.Status)
	}

	c.activeJobsMu.Lock()
	if _, active := c.activeJobIDs[jobID]; active {
		c.activeJobsMu.Unlock()
		return nil, fmt.Errorf("job %s is already running", jobID)
	}
	jobCtx, cancel := context.WithCancel(context.Background())
	c.activeJobIDs[jobID] = cancel
	c.activeJobsMu.Unlock()

	job.Status = "running"
	job.ErrorMessage = ""
	if err := c.store.SaveJob(job); err != nil {
		return nil, fmt.Errorf("save resumed job: %w", err)
	}

	log.Printf("[crawler] resuming crawl job %s for %s (queue=%d, visited=%d)", job.ID, job.TargetURL, c.store.GetQueueSize(job.ID), job.PagesVisited)
	go c.runJob(jobCtx, jobID, false)
	return job, nil
}

func (c *Crawler) runJob(ctx context.Context, jobID string, isChildDiscovery bool) {
	defer func() {
		c.activeJobsMu.Lock()
		delete(c.activeJobIDs, jobID)
		c.activeJobsMu.Unlock()

		// Automatically recalculate PageRank weights when a crawl job finishes
		go func() {
			_, _, _ = c.store.ComputePageRank()
		}()
	}()

	job, err := c.store.GetJob(jobID)
	if err != nil {
		log.Printf("[crawler] failed to load job %s: %v", jobID, err)
		return
	}

	job.Status = "running"
	_ = c.store.SaveJob(job)

	concurrency := job.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}
	if concurrency > 10 {
		concurrency = 10
	}

	timeoutSec := job.TimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = 15
	}

	targetParsed, _ := url.Parse(job.TargetURL)
	targetBaseHost := ""
	if targetParsed != nil {
		targetBaseHost = targetParsed.Hostname()
	}

	delay := time.Duration(job.RateLimitMs) * time.Millisecond
	if delay < 50*time.Millisecond {
		delay = 50 * time.Millisecond
	}

	log.Printf("[crawler] starting crawl job %s for %s (depth=%d, max_pages=%d, concurrency=%d, subdomains=%v)",
		jobID, job.TargetURL, job.MaxDepth, job.MaxPages, concurrency, job.FollowSubdomains)

	var wg sync.WaitGroup
	var mu sync.Mutex
	var spawnedChildMu sync.Mutex
	spawnedChildCount := 0
	maxChildDomains := job.MaxDiscoveredDomains
	if maxChildDomains <= 0 {
		maxChildDomains = 10
	}
	stopSignal := make(chan struct{})
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			close(stopSignal)
		})
	}

	worker := func(workerID int) {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[crawler] worker %d recovered from panic on job %s: %v", workerID, jobID, r)
			}
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopSignal:
				return
			default:
			}

			mu.Lock()
			if job.MaxPages > 0 && job.PagesVisited >= job.MaxPages {
				mu.Unlock()
				stop()
				return
			}
			item, err := c.store.Dequeue(jobID)
			mu.Unlock()

			if err != nil || item == nil {
				time.Sleep(100 * time.Millisecond)
				mu.Lock()
				qSize := c.store.GetQueueSize(jobID)
				mu.Unlock()
				if qSize == 0 {
					time.Sleep(400 * time.Millisecond)
					mu.Lock()
					qSize = c.store.GetQueueSize(jobID)
					mu.Unlock()
					if qSize == 0 {
						stop()
						return
					}
				}
				continue
			}

			mu.Lock()
			if c.store.IsVisited(jobID, item.URL) {
				mu.Unlock()
				continue
			}
			_ = c.store.MarkVisited(jobID, item.URL)
			mu.Unlock()

			// Check path whitelist & blacklist filter
			if !isAllowedPath(item.URL, job.IncludePaths, job.ExcludePaths) {
				log.Printf("[crawler] skipping URL outside path filter: %s", item.URL)
				continue
			}

			parsedURL, err := url.Parse(item.URL)
			if err != nil {
				continue
			}

			// Check domain permission against active filter mode
			if permitted, _ := c.store.IsDomainPermitted(parsedURL.Hostname()); !permitted {
				continue
			}

			fetchCtx, fetchCancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)

			// Perform Fetch
			var result *FetchResult
			var fetchErr error

			if job.RenderJS && c.dynamicFetcher != nil {
				result, fetchErr = c.dynamicFetcher.Fetch(fetchCtx, item.URL)
			} else {
				httpMeta, _ := c.store.GetHTTPMeta(item.URL)
				result, fetchErr = c.staticFetcher.FetchConditional(fetchCtx, item.URL, job.UserAgent, httpMeta.ETag, httpMeta.LastModified)
				if fetchErr == nil && result.NotModified {
					fetchCancel()
					log.Printf("[crawler] 304 Not Modified (skipping re-index): %s", item.URL)
					continue
				}
				if fetchErr == nil && c.dynamicFetcher != nil {
					content, err := extractor.Extract(result.BodyHTML, parsedURL)
					if err == nil && content.LooksLikeSPA {
						log.Printf("[crawler] SPA detected on %s, falling back to dynamic fetcher", item.URL)
						if dynResult, dynErr := c.dynamicFetcher.Fetch(fetchCtx, item.URL); dynErr == nil {
							result = dynResult
						}
					}
				}
			}
			fetchCancel()

			if fetchErr != nil {
				log.Printf("[crawler] fetch failed for %s: %v", item.URL, fetchErr)
				continue
			}

			// Record downloaded network bandwidth
			bytesDown := result.BytesDownloaded
			if bytesDown <= 0 {
				bytesDown = int64(len(result.BodyHTML))
			}
			mu.Lock()
			job.BytesDownloaded += bytesDown
			mu.Unlock()
			_, _ = c.store.RecordDataUsage(bytesDown)

			if result.StatusCode >= 400 {
				log.Printf("[crawler] skipping HTTP %d response for %s", result.StatusCode, item.URL)
				continue
			}

			content, err := extractor.Extract(result.BodyHTML, parsedURL)
			if err != nil {
				log.Printf("[crawler] extraction failed for %s: %v", item.URL, err)
				continue
			}

			// Compute Content Fingerprint (SHA-256 of extracted body)
			sum := sha256.Sum256([]byte(content.Body))
			contentHash := hex.EncodeToString(sum[:])
			existingMeta, hasMeta := c.store.GetHTTPMeta(content.URL)
			contentUnchanged := hasMeta && existingMeta.ContentHash != "" && existingMeta.ContentHash == contentHash

			// Save conditional HTTP headers + content hash
			if result.ETag != "" || result.LastModified != "" || contentHash != "" {
				_ = c.store.SaveHTTPMeta(content.URL, storage.HTTPMeta{
					ETag:         result.ETag,
					LastModified: result.LastModified,
					ContentHash:  contentHash,
				})
			}

			if contentUnchanged {
				log.Printf("[crawler] content fingerprint unchanged (skipping re-index): %s", content.URL)
			} else {
				// Persist Gzipped HTML Snapshot
				if err := c.store.SaveSnapshot(content.URL, result.BodyHTML); err != nil {
					log.Printf("[crawler] warning: snapshot save failed for %s: %v", content.URL, err)
				}

				// Index Page into Bluge
				err = c.indexer.IndexPage(indexer.IndexedPage{
					URL:         content.URL,
					Title:       content.Title,
					Description: content.Description,
					Domain:      parsedURL.Hostname(),
					Body:        content.Body,
					Favicon:     content.Favicon,
					OGImage:     content.OGImage,
					CrawledAt:   time.Now(),
				})
				if err != nil {
					log.Printf("[crawler] indexing failed for %s: %v", content.URL, err)
					continue
				}

				// Index images unless SkipImages is set
				if !job.SkipImages {
					for _, img := range content.Images {
						_ = c.indexer.IndexImage(indexer.IndexedImage{
							ImageURL:  img.ImageURL,
							PageURL:   content.URL,
							PageTitle: content.Title,
							Domain:    parsedURL.Hostname(),
							Alt:       img.Alt,
							Title:     img.Title,
							Caption:   img.Caption,
							Width:     img.Width,
							Height:    img.Height,
							CrawledAt: time.Now(),
						})
					}
				}
			}

			// Record outbound domain connectivity graph edges and discovered domains
			for _, outDomain := range content.OutboundDomains {
				_ = c.store.RecordEdge(parsedURL.Hostname(), outDomain)

				// Skip noise/social/tracker platforms and current site's own host / subdomains
				if isIgnoredDiscoveryDomain(outDomain) || strings.EqualFold(outDomain, targetBaseHost) || (job.FollowSubdomains && strings.HasSuffix(strings.ToLower(outDomain), "."+targetBaseHost)) {
					continue
				}

				// Skip if not permitted under active filter mode
				if permitted, _ := c.store.IsDomainPermitted(outDomain); !permitted {
					continue
				}

				// Record discovered domain in persistent catalog
				rec, _ := c.store.RecordDiscoveredDomain(outDomain, parsedURL.Hostname(), "uncrawled")

				// If AutoCrawlDiscovered is enabled on this job and not a child cascade, auto-spawn child job
				if job.AutoCrawlDiscovered && !isChildDiscovery && rec != nil && rec.Status == "uncrawled" {
					spawnedChildMu.Lock()
					canSpawn := spawnedChildCount < maxChildDomains
					if canSpawn {
						spawnedChildCount++
					}
					spawnedChildMu.Unlock()

					if canSpawn {
						pagesCap := 25
						childReq := CrawlRequest{
							TargetURL:            fmt.Sprintf("https://%s", outDomain),
							MaxDepth:             1,
							MaxPages:             &pagesCap,
							RateLimitMs:          job.RateLimitMs,
							RenderJS:             job.RenderJS,
							Concurrency:          1,
							UserAgent:            job.UserAgent,
							TimeoutSeconds:       job.TimeoutSeconds,
							SkipImages:           job.SkipImages,
							AutoCrawlDiscovered:  false,
							IsChildDiscovery:     true, // Prevent cascading discovery
						}
						childJob, err := c.StartJob(childReq)
						if err == nil && childJob != nil {
							_ = c.store.UpdateDiscoveredDomainStatus(outDomain, "queued")
							log.Printf("[crawler] auto-spawned child crawl job %s for discovered domain %s (spawned %d/%d)", childJob.ID, outDomain, spawnedChildCount, maxChildDomains)
						}
					}
				}
			}

			mu.Lock()
			job.PagesVisited++
			if job.MaxPages > 0 {
				log.Printf("[crawler] [%d/%d] indexed: %s (%s)", job.PagesVisited, job.MaxPages, content.Title, content.URL)
			} else {
				log.Printf("[crawler] [%d/∞] indexed: %s (%s)", job.PagesVisited, content.Title, content.URL)
			}

			// Discover and enqueue internal / subdomain links
			if item.Depth < job.MaxDepth {
				for _, link := range content.Links {
					if isAllowedDomain(link, targetBaseHost, job.FollowSubdomains) && !c.store.IsVisited(jobID, link) {
						_ = c.store.Enqueue(storage.QueueItem{
							JobID: jobID,
							URL:   link,
							Depth: item.Depth + 1,
						})
					}
				}
			}

			job.QueueSize = c.store.GetQueueSize(jobID)
			_ = c.store.SaveJob(job)
			mu.Unlock()

			time.Sleep(delay)
		}
	}

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go worker(i)
	}

	wg.Wait()

	mu.Lock()
	if ctx.Err() != nil {
		job.Status = "cancelled"
	} else {
		job.Status = "completed"
	}
	job.QueueSize = 0
	_ = c.store.SaveJob(job)
	log.Printf("[crawler] job %s ended with status %s! total indexed: %d", jobID, job.Status, job.PagesVisited)
	mu.Unlock()
}

func pathMatches(urlPath, pattern string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(urlPath, prefix)
	}
	if strings.HasPrefix(pattern, "*") {
		suffix := strings.TrimPrefix(pattern, "*")
		return strings.HasSuffix(urlPath, suffix)
	}
	return strings.Contains(urlPath, pattern)
}

func isAllowedPath(targetURL string, includeStr, excludeStr string) bool {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return false
	}
	uPath := parsed.Path
	if uPath == "" {
		uPath = "/"
	}

	// Check Excludes first
	if excludeStr != "" {
		for _, ex := range strings.Split(excludeStr, ",") {
			ex = strings.TrimSpace(ex)
			if ex != "" && pathMatches(uPath, ex) {
				return false
			}
		}
	}

	// Check Includes
	if includeStr != "" {
		matched := false
		for _, in := range strings.Split(includeStr, ",") {
			in = strings.TrimSpace(in)
			if in != "" && pathMatches(uPath, in) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	return true
}

func isAllowedDomain(linkURL, targetBaseHost string, followSubdomains bool) bool {
	parsed, err := url.Parse(linkURL)
	if err != nil {
		return false
	}
	linkHost := strings.ToLower(parsed.Hostname())
	targetHost := strings.ToLower(targetBaseHost)

	if strings.EqualFold(linkHost, targetHost) {
		return true
	}
	if followSubdomains && (strings.HasSuffix(linkHost, "."+targetHost) || strings.EqualFold(linkHost, targetHost)) {
		return true
	}
	return false
}

func (c *Crawler) IsJobActive(jobID string) bool {
	c.activeJobsMu.Lock()
	defer c.activeJobsMu.Unlock()
	_, exists := c.activeJobIDs[jobID]
	return exists
}

func (c *Crawler) recoverStaleJobs() {
	jobs, err := c.store.ListJobs()
	if err != nil {
		return
	}
	recovered := 0
	for _, job := range jobs {
		if job.Status == "running" || job.Status == "queued" {
			log.Printf("[crawler] recovered stale job %s (%s) from previous server session -> marking as interrupted", job.ID, job.TargetURL)
			job.Status = "interrupted"
			job.QueueSize = 0
			_ = c.store.SaveJob(job)
			recovered++
		}
	}
	if recovered > 0 {
		log.Printf("[crawler] cleaned up %d stale jobs from previous server run", recovered)
	}
}

func (c *Crawler) ActiveJobsCount() int {
	c.activeJobsMu.Lock()
	defer c.activeJobsMu.Unlock()
	return len(c.activeJobIDs)
}

func (c *Crawler) StopJob(jobID string) bool {
	c.activeJobsMu.Lock()
	cancel, exists := c.activeJobIDs[jobID]
	c.activeJobsMu.Unlock()
	if exists && cancel != nil {
		cancel()
		return true
	}
	return false
}

func (c *Crawler) StopAllJobs() int {
	c.activeJobsMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(c.activeJobIDs))
	for _, cancel := range c.activeJobIDs {
		cancels = append(cancels, cancel)
	}
	c.activeJobsMu.Unlock()

	for _, cancel := range cancels {
		if cancel != nil {
			cancel()
		}
	}
	return len(cancels)
}

// StopJobsForDomain cancels any active crawl jobs whose target domain matches domain or its subdomains
func (c *Crawler) StopJobsForDomain(domain string) int {
	norm := storage.NormalizeDomain(domain)
	if norm == "" {
		return 0
	}

	c.activeJobsMu.Lock()
	var toCancel []context.CancelFunc
	for jobID, cancel := range c.activeJobIDs {
		job, err := c.store.GetJob(jobID)
		if err == nil && job != nil {
			u, err := url.Parse(job.TargetURL)
			if err == nil {
				h := storage.NormalizeDomain(u.Hostname())
				if h == norm || strings.HasSuffix(h, "."+norm) {
					toCancel = append(toCancel, cancel)
				}
			}
		}
	}
	c.activeJobsMu.Unlock()

	for _, cancel := range toCancel {
		if cancel != nil {
			cancel()
		}
	}
	return len(toCancel)
}

// StopJobsForUnpermittedDomains cancels active crawl jobs targeting domains not permitted under the active filter mode
func (c *Crawler) StopJobsForUnpermittedDomains() int {
	c.activeJobsMu.Lock()
	var toCancel []context.CancelFunc
	for jobID, cancel := range c.activeJobIDs {
		job, err := c.store.GetJob(jobID)
		if err == nil && job != nil {
			u, err := url.Parse(job.TargetURL)
			if err == nil {
				if permitted, _ := c.store.IsDomainPermitted(u.Hostname()); !permitted {
					toCancel = append(toCancel, cancel)
				}
			}
		}
	}
	c.activeJobsMu.Unlock()

	for _, cancel := range toCancel {
		if cancel != nil {
			cancel()
		}
	}
	return len(toCancel)
}
