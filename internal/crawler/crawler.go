package crawler

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"search_engine_go/internal/extractor"
	"search_engine_go/internal/indexer"
	"search_engine_go/internal/storage"
)

type CrawlRequest struct {
	TargetURL   string `json:"target_url"`
	MaxDepth    int    `json:"max_depth"`
	MaxPages    int    `json:"max_pages"`
	RateLimitMs int    `json:"rate_limit_ms"`
	RenderJS    bool   `json:"render_js"`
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
	return &Crawler{
		store:          store,
		indexer:        indexer,
		staticFetcher:  staticFetcher,
		dynamicFetcher: dynamicFetcher,
		activeJobIDs:   make(map[string]context.CancelFunc),
	}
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

	if req.MaxDepth <= 0 {
		req.MaxDepth = 2
	}
	if req.MaxPages <= 0 {
		req.MaxPages = 50
	}
	if req.RateLimitMs <= 0 {
		req.RateLimitMs = 500
	}

	jobID := fmt.Sprintf("job_%d", time.Now().UnixNano())
	job := &storage.CrawlJob{
		ID:           jobID,
		TargetURL:    req.TargetURL,
		MaxDepth:     req.MaxDepth,
		MaxPages:     req.MaxPages,
		RateLimitMs:  req.RateLimitMs,
		RenderJS:     req.RenderJS,
		Status:       "queued",
		PagesVisited: 0,
		QueueSize:    1,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	if err := c.store.SaveJob(job); err != nil {
		return nil, fmt.Errorf("save job: %w", err)
	}

	// Enqueue root item
	if err := c.store.Enqueue(storage.QueueItem{
		JobID: jobID,
		URL:   req.TargetURL,
		Depth: 0,
	}); err != nil {
		return nil, fmt.Errorf("enqueue root url: %w", err)
	}

	// Launch async background worker for this crawl job
	jobCtx, cancel := context.WithCancel(context.Background())
	c.activeJobsMu.Lock()
	c.activeJobIDs[jobID] = cancel
	c.activeJobsMu.Unlock()

	go c.runJob(jobCtx, jobID)

	return job, nil
}

func (c *Crawler) runJob(ctx context.Context, jobID string) {
	defer func() {
		c.activeJobsMu.Lock()
		delete(c.activeJobIDs, jobID)
		c.activeJobsMu.Unlock()
	}()

	job, err := c.store.GetJob(jobID)
	if err != nil {
		log.Printf("[crawler] failed to load job %s: %v", jobID, err)
		return
	}

	job.Status = "running"
	_ = c.store.SaveJob(job)

	delay := time.Duration(job.RateLimitMs) * time.Millisecond
	ticker := time.NewTicker(delay)
	defer ticker.Stop()

	log.Printf("[crawler] starting crawl job %s for %s (depth=%d, max_pages=%d, render_js=%v)",
		jobID, job.TargetURL, job.MaxDepth, job.MaxPages, job.RenderJS)

	for {
		select {
		case <-ctx.Done():
			job.Status = "cancelled"
			_ = c.store.SaveJob(job)
			log.Printf("[crawler] job %s cancelled", jobID)
			return
		case <-ticker.C:
		}

		if job.PagesVisited >= job.MaxPages {
			log.Printf("[crawler] job %s reached page limit (%d)", jobID, job.MaxPages)
			break
		}

		item, err := c.store.Dequeue(jobID)
		if err != nil {
			log.Printf("[crawler] dequeue error in job %s: %v", jobID, err)
			break
		}
		if item == nil {
			// Queue is empty
			break
		}

		if c.store.IsVisited(jobID, item.URL) {
			continue
		}

		_ = c.store.MarkVisited(jobID, item.URL)

		parsedURL, err := url.Parse(item.URL)
		if err != nil {
			continue
		}

		// Perform Fetch
		var result *FetchResult
		var fetchErr error

		if job.RenderJS && c.dynamicFetcher != nil {
			result, fetchErr = c.dynamicFetcher.Fetch(ctx, item.URL)
		} else {
			result, fetchErr = c.staticFetcher.Fetch(ctx, item.URL)
			// Automatic fallback heuristic for SPA
			if fetchErr == nil && c.dynamicFetcher != nil {
				content, err := extractor.Extract(result.BodyHTML, parsedURL)
				if err == nil && content.LooksLikeSPA {
					log.Printf("[crawler] SPA detected on %s, falling back to dynamic fetcher", item.URL)
					if dynResult, dynErr := c.dynamicFetcher.Fetch(ctx, item.URL); dynErr == nil {
						result = dynResult
					}
				}
			}
		}

		if fetchErr != nil {
			log.Printf("[crawler] fetch failed for %s: %v", item.URL, fetchErr)
			continue
		}

		// Content Extraction
		content, err := extractor.Extract(result.BodyHTML, parsedURL)
		if err != nil {
			log.Printf("[crawler] content extraction failed for %s: %v", item.URL, err)
			continue
		}

		// Index Page into Bluge
		err = c.indexer.IndexPage(indexer.IndexedPage{
			URL:         content.URL,
			Title:       content.Title,
			Description: content.Description,
			Domain:      parsedURL.Hostname(),
			Body:        content.Body,
			CrawledAt:   time.Now(),
		})
		if err != nil {
			log.Printf("[crawler] indexing failed for %s: %v", content.URL, err)
			continue
		}

		// Index extracted images into Bluge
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

		// Record outbound domain connectivity graph edges
		for _, outDomain := range content.OutboundDomains {
			_ = c.store.RecordEdge(parsedURL.Hostname(), outDomain)
		}

		job.PagesVisited++
		log.Printf("[crawler] [%d/%d] indexed: %s (%s)", job.PagesVisited, job.MaxPages, content.Title, content.URL)

		// Discover and enqueue internal links
		if item.Depth < job.MaxDepth {
			for _, link := range content.Links {
				if !c.store.IsVisited(jobID, link) {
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
	}

	job.Status = "completed"
	job.QueueSize = 0
	_ = c.store.SaveJob(job)
	log.Printf("[crawler] job %s completed! total indexed: %d", jobID, job.PagesVisited)
}

func (c *Crawler) ActiveJobsCount() int {
	c.activeJobsMu.Lock()
	defer c.activeJobsMu.Unlock()
	return len(c.activeJobIDs)
}
