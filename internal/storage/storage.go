package storage

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

var (
	bucketJobs       = []byte("crawl_jobs")
	bucketVisited    = []byte("visited_urls")
	bucketQueue      = []byte("crawl_queue")
	bucketEdges      = []byte("site_edges")
	bucketDiscovered = []byte("discovered_domains")
	bucketMetrics    = []byte("system_metrics")
	bucketBlocklist  = []byte("universal_blocklist")
	bucketAllowlist  = []byte("universal_allowlist")
	bucketPageRank     = []byte("pagerank_scores")
	bucketFavicons     = []byte("cached_favicons")
	bucketSnapshots       = []byte("cached_snapshots")
	bucketQueryHistory    = []byte("query_history")
	bucketRecrawlPolicies = []byte("recrawl_policies")
	bucketHTTPMeta        = []byte("page_http_meta")
)

type BlocklistEntry struct {
	Domain  string    `json:"domain"`
	Reason  string    `json:"reason,omitempty"`
	AddedAt time.Time `json:"added_at"`
}

type AllowlistEntry struct {
	Domain  string    `json:"domain"`
	Reason  string    `json:"reason,omitempty"`
	AddedAt time.Time `json:"added_at"`
}

type DiscoveredDomain struct {
	Domain       string    `json:"domain"`
	SourceDomain string    `json:"source_domain"`
	InboundCount int       `json:"inbound_count"`
	Status       string    `json:"status"` // "uncrawled", "queued", "crawled", "dismissed"
	FirstSeenAt  time.Time `json:"first_seen_at"`
	LastSeenAt   time.Time `json:"last_seen_at"`
}

type GraphNode struct {
	ID        string `json:"id"`
	Domain    string `json:"domain"`
	IsTarget  bool   `json:"is_target"`
	InDegree  int    `json:"in_degree"`
	OutDegree int    `json:"out_degree"`
}

type GraphEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Weight int    `json:"weight"`
}

type GraphData struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

type CrawlJob struct {
	ID               string    `json:"id"`
	TargetURL        string    `json:"target_url"`
	MaxDepth         int       `json:"max_depth"`
	MaxPages         int       `json:"max_pages"`
	RateLimitMs      int       `json:"rate_limit_ms"`
	RenderJS         bool      `json:"render_js"`
	Concurrency      int       `json:"concurrency"`
	IncludePaths     string    `json:"include_paths,omitempty"`
	ExcludePaths     string    `json:"exclude_paths,omitempty"`
	FollowSubdomains bool      `json:"follow_subdomains"`
	UserAgent        string    `json:"user_agent,omitempty"`
	TimeoutSeconds   int       `json:"timeout_seconds"`
	SkipImages           bool      `json:"skip_images"`
	AutoCrawlDiscovered  bool      `json:"auto_crawl_discovered"`
	MaxDiscoveredDomains int       `json:"max_discovered_domains,omitempty"`
	Status               string    `json:"status"` // "queued", "running", "completed", "failed", "cancelled", "interrupted"
	PagesVisited         int       `json:"pages_visited"`
	BytesDownloaded      int64     `json:"bytes_downloaded"`
	QueueSize            int       `json:"queue_size"`
	ErrorMessage         string    `json:"error_message,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type QueueItem struct {
	JobID string `json:"job_id"`
	URL   string `json:"url"`
	Depth int    `json:"depth"`
}

type Store struct {
	db *bolt.DB
}

func Open(dbPath string) (*Store, error) {
	db, err := bolt.Open(dbPath, 0600, &bolt.Options{Timeout: 3 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("open bbolt db: %w", err)
	}

	err = db.Update(func(tx *bolt.Tx) error {
		for _, b := range [][]byte{bucketJobs, bucketVisited, bucketQueue, bucketEdges, bucketDiscovered, bucketMetrics, bucketBlocklist, bucketAllowlist, bucketPageRank, bucketFavicons, bucketSnapshots, bucketQueryHistory, bucketRecrawlPolicies, bucketHTTPMeta} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return fmt.Errorf("create bucket %s: %w", string(b), err)
			}
		}

		// Initialize total_bytes_downloaded metric if missing
		mBucket := tx.Bucket(bucketMetrics)
		dataUsageKey := []byte("total_bytes_downloaded")
		if mBucket.Get(dataUsageKey) == nil {
			var initialBytes int64
			jobsBucket := tx.Bucket(bucketJobs)
			if jobsBucket != nil {
				_ = jobsBucket.ForEach(func(k, v []byte) error {
					var j CrawlJob
					if err := json.Unmarshal(v, &j); err == nil {
						if j.BytesDownloaded > 0 {
							initialBytes += j.BytesDownloaded
						} else if j.PagesVisited > 0 {
							initialBytes += int64(j.PagesVisited) * 45 * 1024
						}
					}
					return nil
				})
			}
			buf := make([]byte, 8)
			binary.BigEndian.PutUint64(buf, uint64(initialBytes))
			_ = mBucket.Put(dataUsageKey, buf)
		}

		// Initialize crawler_filter_mode if missing (default "blocklist")
		filterModeKey := []byte("crawler_filter_mode")
		if mBucket.Get(filterModeKey) == nil {
			_ = mBucket.Put(filterModeKey, []byte("blocklist"))
		}

		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// RecordDataUsage atomically records additional network bandwidth (in bytes)
func (s *Store) RecordDataUsage(bytesDownloaded int64) (int64, error) {
	if bytesDownloaded <= 0 {
		return s.GetTotalDataUsage()
	}
	var newTotal int64
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketMetrics)
		key := []byte("total_bytes_downloaded")
		val := b.Get(key)
		var current int64
		if len(val) == 8 {
			current = int64(binary.BigEndian.Uint64(val))
		}
		newTotal = current + bytesDownloaded
		buf := make([]byte, 8)
		binary.BigEndian.PutUint64(buf, uint64(newTotal))
		return b.Put(key, buf)
	})
	return newTotal, err
}

// GetTotalDataUsage returns total cumulative internet bandwidth downloaded across all crawls
func (s *Store) GetTotalDataUsage() (int64, error) {
	var total int64
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketMetrics)
		if b == nil {
			return nil
		}
		val := b.Get([]byte("total_bytes_downloaded"))
		if len(val) == 8 {
			total = int64(binary.BigEndian.Uint64(val))
		}
		return nil
	})
	return total, err
}

// DiskSize returns the on-disk file size of the bbolt database in bytes
func (s *Store) DiskSize() (int64, error) {
	if s.db == nil {
		return 0, fmt.Errorf("database not open")
	}
	path := s.db.Path()
	if path == "" {
		return 0, nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func (s *Store) SaveJob(job *CrawlJob) error {
	job.UpdatedAt = time.Now()
	data, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketJobs)
		return b.Put([]byte(job.ID), data)
	})
}

func (s *Store) GetJob(id string) (*CrawlJob, error) {
	var job CrawlJob
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketJobs)
		v := b.Get([]byte(id))
		if v == nil {
			return fmt.Errorf("job not found: %s", id)
		}
		return json.Unmarshal(v, &job)
	})
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Store) ListJobs() ([]*CrawlJob, error) {
	var jobs []*CrawlJob
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketJobs)
		c := b.Cursor()
		for k, v := c.Last(); k != nil; k, v = c.Prev() {
			var job CrawlJob
			if err := json.Unmarshal(v, &job); err == nil {
				jobs = append(jobs, &job)
			}
		}
		return nil
	})
	return jobs, err
}

func (s *Store) MarkVisited(jobID, targetURL string) error {
	key := fmt.Sprintf("%s:%s", jobID, targetURL)
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketVisited)
		return b.Put([]byte(key), []byte("1"))
	})
}

func (s *Store) IsVisited(jobID, targetURL string) bool {
	key := fmt.Sprintf("%s:%s", jobID, targetURL)
	var exists bool
	_ = s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketVisited)
		exists = b.Get([]byte(key)) != nil
		return nil
	})
	return exists
}

func (s *Store) Enqueue(item QueueItem) error {
	data, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketQueue)
		id, err := b.NextSequence()
		if err != nil {
			return err
		}
		key := []byte(fmt.Sprintf("%s:%016d", item.JobID, id))
		return b.Put(key, data)
	})
}

func (s *Store) Dequeue(jobID string) (*QueueItem, error) {
	var item QueueItem
	var keyToDelete []byte

	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketQueue)
		c := b.Cursor()
		prefix := []byte(jobID + ":")

		for k, v := c.Seek(prefix); k != nil && string(k[:len(prefix)]) == string(prefix); k, v = c.Next() {
			if err := json.Unmarshal(v, &item); err == nil {
				keyToDelete = append([]byte(nil), k...)
				return b.Delete(k)
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	if keyToDelete == nil {
		return nil, nil // queue empty for this job
	}
	return &item, nil
}

func (s *Store) GetQueueSize(jobID string) int {
	count := 0
	_ = s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketQueue)
		c := b.Cursor()
		prefix := []byte(jobID + ":")
		for k, _ := c.Seek(prefix); k != nil && len(k) >= len(prefix) && string(k[:len(prefix)]) == string(prefix); k, _ = c.Next() {
			count++
		}
		return nil
	})
	return count
}

func (s *Store) RecordEdge(sourceDomain, targetDomain string) error {
	sourceDomain = strings.ToLower(strings.TrimSpace(sourceDomain))
	targetDomain = strings.ToLower(strings.TrimSpace(targetDomain))
	if sourceDomain == "" || targetDomain == "" || sourceDomain == targetDomain {
		return nil
	}
	key := []byte(sourceDomain + "\x00" + targetDomain)
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketEdges)
		if b == nil {
			return nil
		}
		var count int
		v := b.Get(key)
		if v != nil {
			count, _ = strconv.Atoi(string(v))
		}
		count++
		return b.Put(key, []byte(strconv.Itoa(count)))
	})
}

func (s *Store) GetGraph() (*GraphData, error) {
	targetDomains := make(map[string]bool)
	jobs, _ := s.ListJobs()
	for _, j := range jobs {
		if parsed, err := url.Parse(j.TargetURL); err == nil && parsed.Hostname() != "" {
			targetDomains[strings.ToLower(parsed.Hostname())] = true
		}
	}

	nodesMap := make(map[string]*GraphNode)
	var edges []GraphEdge

	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketEdges)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			parts := bytes.Split(k, []byte{0})
			if len(parts) != 2 {
				return nil
			}
			src := string(parts[0])
			dst := string(parts[1])
			weight, _ := strconv.Atoi(string(v))
			if weight <= 0 {
				weight = 1
			}

			if _, ok := nodesMap[src]; !ok {
				nodesMap[src] = &GraphNode{
					ID:       src,
					Domain:   src,
					IsTarget: targetDomains[src],
				}
			}
			if _, ok := nodesMap[dst]; !ok {
				nodesMap[dst] = &GraphNode{
					ID:       dst,
					Domain:   dst,
					IsTarget: targetDomains[dst],
				}
			}

			nodesMap[src].OutDegree++
			nodesMap[dst].InDegree++

			edges = append(edges, GraphEdge{
				Source: src,
				Target: dst,
				Weight: weight,
			})
			return nil
		})
	})
	if err != nil {
		return nil, err
	}

	for td := range targetDomains {
		if _, ok := nodesMap[td]; !ok {
			nodesMap[td] = &GraphNode{
				ID:       td,
				Domain:   td,
				IsTarget: true,
			}
		}
	}

	nodes := make([]GraphNode, 0, len(nodesMap))
	for _, node := range nodesMap {
		nodes = append(nodes, *node)
	}

	return &GraphData{
		Nodes: nodes,
		Edges: edges,
	}, nil
}

func (s *Store) RecordDiscoveredDomain(domain, sourceDomain string, defaultStatus string) (*DiscoveredDomain, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	sourceDomain = strings.ToLower(strings.TrimSpace(sourceDomain))
	if domain == "" {
		return nil, nil
	}

	var result *DiscoveredDomain
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketDiscovered)
		if b == nil {
			return nil
		}

		key := []byte(domain)
		data := b.Get(key)
		if data != nil {
			var d DiscoveredDomain
			if err := json.Unmarshal(data, &d); err == nil {
				d.InboundCount++
				d.LastSeenAt = time.Now()
				if defaultStatus != "" && d.Status == "uncrawled" {
					d.Status = defaultStatus
				}
				buf, _ := json.Marshal(d)
				result = &d
				return b.Put(key, buf)
			}
		}

		if defaultStatus == "" {
			defaultStatus = "uncrawled"
		}

		d := DiscoveredDomain{
			Domain:       domain,
			SourceDomain: sourceDomain,
			InboundCount: 1,
			Status:       defaultStatus,
			FirstSeenAt:  time.Now(),
			LastSeenAt:   time.Now(),
		}
		buf, err := json.Marshal(d)
		if err != nil {
			return err
		}
		result = &d
		return b.Put(key, buf)
	})
	return result, err
}

func (s *Store) ListDiscoveredDomains() ([]DiscoveredDomain, error) {
	var list []DiscoveredDomain
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketDiscovered)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var d DiscoveredDomain
			if err := json.Unmarshal(v, &d); err == nil {
				list = append(list, d)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].InboundCount != list[j].InboundCount {
			return list[i].InboundCount > list[j].InboundCount
		}
		return list[i].LastSeenAt.After(list[j].LastSeenAt)
	})
	return list, nil
}

func (s *Store) UpdateDiscoveredDomainStatus(domain string, status string) error {
	domain = strings.ToLower(strings.TrimSpace(domain))
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketDiscovered)
		if b == nil {
			return nil
		}
		key := []byte(domain)
		data := b.Get(key)
		if data == nil {
			return nil
		}
		var d DiscoveredDomain
		if err := json.Unmarshal(data, &d); err != nil {
			return err
		}
		d.Status = status
		d.LastSeenAt = time.Now()
		buf, err := json.Marshal(d)
		if err != nil {
			return err
		}
		return b.Put(key, buf)
	})
}

func (s *Store) DismissDiscoveredDomain(domain string) error {
	return s.UpdateDiscoveredDomainStatus(domain, "dismissed")
}

// NormalizeDomain strips protocols, path slashes, port suffixes, and wildcard prefixes
func NormalizeDomain(d string) string {
	d = strings.TrimSpace(strings.ToLower(d))
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "https://")
	if idx := strings.Index(d, "/"); idx != -1 {
		d = d[:idx]
	}
	if idx := strings.Index(d, ":"); idx != -1 {
		d = d[:idx]
	}
	d = strings.TrimPrefix(d, "*.")
	d = strings.TrimPrefix(d, ".")
	return d
}

// AddToBlocklist records a domain in universal_blocklist, marks discovered_domains as blocked,
// cancels active/queued crawl jobs targeting the domain, and cleans matching queue items.
func (s *Store) AddToBlocklist(domain, reason string) error {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return fmt.Errorf("domain cannot be empty")
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bList := tx.Bucket(bucketBlocklist)
		if bList == nil {
			return fmt.Errorf("blocklist bucket missing")
		}

		entry := BlocklistEntry{
			Domain:  norm,
			Reason:  strings.TrimSpace(reason),
			AddedAt: time.Now(),
		}
		data, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if err := bList.Put([]byte(norm), data); err != nil {
			return err
		}

		// Update or record in discovered_domains bucket as "blocked"
		bDisc := tx.Bucket(bucketDiscovered)
		if bDisc != nil {
			dData := bDisc.Get([]byte(norm))
			if dData != nil {
				var d DiscoveredDomain
				if err := json.Unmarshal(dData, &d); err == nil {
					d.Status = "blocked"
					d.LastSeenAt = time.Now()
					buf, _ := json.Marshal(d)
					_ = bDisc.Put([]byte(norm), buf)
				}
			} else {
				d := DiscoveredDomain{
					Domain:       norm,
					SourceDomain: "manual",
					InboundCount: 0,
					Status:       "blocked",
					FirstSeenAt:  time.Now(),
					LastSeenAt:   time.Now(),
				}
				buf, _ := json.Marshal(d)
				_ = bDisc.Put([]byte(norm), buf)
			}
		}

		// Cancel any running or queued jobs matching this domain or its subdomains
		bJobs := tx.Bucket(bucketJobs)
		if bJobs != nil {
			_ = bJobs.ForEach(func(k, v []byte) error {
				var job CrawlJob
				if err := json.Unmarshal(v, &job); err == nil {
					if job.Status == "running" || job.Status == "queued" {
						u, err := url.Parse(job.TargetURL)
						if err == nil {
							h := NormalizeDomain(u.Hostname())
							if h == norm || strings.HasSuffix(h, "."+norm) {
								job.Status = "cancelled"
								job.ErrorMessage = "Target domain added to universal blocklist"
								buf, _ := json.Marshal(job)
								_ = bJobs.Put(k, buf)
							}
						}
					}
				}
				return nil
			})
		}

		// Purge any pending crawl_queue items matching this domain
		bQueue := tx.Bucket(bucketQueue)
		if bQueue != nil {
			var keysToDelete [][]byte
			_ = bQueue.ForEach(func(k, v []byte) error {
				var item QueueItem
				if err := json.Unmarshal(v, &item); err == nil {
					u, err := url.Parse(item.URL)
					if err == nil {
						h := NormalizeDomain(u.Hostname())
						if h == norm || strings.HasSuffix(h, "."+norm) {
							keysToDelete = append(keysToDelete, k)
						}
					}
				}
				return nil
			})
			for _, k := range keysToDelete {
				_ = bQueue.Delete(k)
			}
		}

		return nil
	})
}

// RemoveFromBlocklist deletes a domain from the blocklist and resets its status to uncrawled
func (s *Store) RemoveFromBlocklist(domain string) error {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return fmt.Errorf("domain cannot be empty")
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bList := tx.Bucket(bucketBlocklist)
		if bList != nil {
			_ = bList.Delete([]byte(norm))
		}

		bDisc := tx.Bucket(bucketDiscovered)
		if bDisc != nil {
			dData := bDisc.Get([]byte(norm))
			if dData != nil {
				var d DiscoveredDomain
				if err := json.Unmarshal(dData, &d); err == nil {
					if d.Status == "blocked" {
						d.Status = "uncrawled"
						d.LastSeenAt = time.Now()
						buf, _ := json.Marshal(d)
						_ = bDisc.Put([]byte(norm), buf)
					}
				}
			}
		}
		return nil
	})
}

// IsDomainBlocked checks whether a domain or any of its parent domains are in universal_blocklist
func (s *Store) IsDomainBlocked(domain string) (bool, error) {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return false, nil
	}

	var blocked bool
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketBlocklist)
		if b == nil {
			return nil
		}

		// 1. Exact match
		if b.Get([]byte(norm)) != nil {
			blocked = true
			return nil
		}

		// 2. Subdomain check: e.g. sub.foo.com checks foo.com
		parts := strings.Split(norm, ".")
		for i := 1; i < len(parts)-1; i++ {
			parent := strings.Join(parts[i:], ".")
			if b.Get([]byte(parent)) != nil {
				blocked = true
				return nil
			}
		}
		return nil
	})
	return blocked, err
}

// ListBlocklist returns all active universal blocklist rules ordered by added date descending
func (s *Store) ListBlocklist() ([]BlocklistEntry, error) {
	var list []BlocklistEntry
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketBlocklist)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var e BlocklistEntry
			if err := json.Unmarshal(v, &e); err == nil {
				list = append(list, e)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].AddedAt.After(list[j].AddedAt)
	})
	return list, nil
}

// ListDiscoveredDomainsFiltered returns discovered domains matching status/search filters and sorted as requested, along with status counts
func (s *Store) ListDiscoveredDomainsFiltered(sortField, order, statusFilter, search string) ([]DiscoveredDomain, map[string]int, error) {
	var allList []DiscoveredDomain
	counts := map[string]int{
		"all":       0,
		"uncrawled": 0,
		"queued":    0,
		"crawled":   0,
		"dismissed": 0,
		"blocked":   0,
	}

	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketDiscovered)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var d DiscoveredDomain
			if err := json.Unmarshal(v, &d); err == nil {
				counts["all"]++
				if _, ok := counts[d.Status]; ok {
					counts[d.Status]++
				}
				allList = append(allList, d)
			}
			return nil
		})
	})
	if err != nil {
		return nil, nil, err
	}

	search = strings.ToLower(strings.TrimSpace(search))
	statusFilter = strings.ToLower(strings.TrimSpace(statusFilter))

	var filtered []DiscoveredDomain
	for _, d := range allList {
		if statusFilter != "" && statusFilter != "all" && d.Status != statusFilter {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(d.Domain), search) && !strings.Contains(strings.ToLower(d.SourceDomain), search) {
			continue
		}
		filtered = append(filtered, d)
	}

	isAsc := strings.EqualFold(order, "asc")

	sort.Slice(filtered, func(i, j int) bool {
		switch strings.ToLower(sortField) {
		case "domain":
			if isAsc {
				return filtered[i].Domain < filtered[j].Domain
			}
			return filtered[i].Domain > filtered[j].Domain
		case "first_seen":
			if isAsc {
				return filtered[i].FirstSeenAt.Before(filtered[j].FirstSeenAt)
			}
			return filtered[i].FirstSeenAt.After(filtered[j].FirstSeenAt)
		case "last_seen":
			if isAsc {
				return filtered[i].LastSeenAt.Before(filtered[j].LastSeenAt)
			}
			return filtered[i].LastSeenAt.After(filtered[j].LastSeenAt)
		case "status":
			if isAsc {
				return filtered[i].Status < filtered[j].Status
			}
			return filtered[i].Status > filtered[j].Status
		case "inbound":
			fallthrough
		default:
			if filtered[i].InboundCount != filtered[j].InboundCount {
				if isAsc {
					return filtered[i].InboundCount < filtered[j].InboundCount
				}
				return filtered[i].InboundCount > filtered[j].InboundCount
			}
			return filtered[i].LastSeenAt.After(filtered[j].LastSeenAt)
		}
	})

	return filtered, counts, nil
}

// GetFilterMode retrieves the current filter mode ("blocklist" or "allowlist")
func (s *Store) GetFilterMode() (string, error) {
	var mode string
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketMetrics)
		if b == nil {
			mode = "blocklist"
			return nil
		}
		val := b.Get([]byte("crawler_filter_mode"))
		if val == nil {
			mode = "blocklist"
		} else {
			mode = string(val)
		}
		return nil
	})
	return mode, err
}

// SetFilterMode sets the global filter mode ("blocklist" or "allowlist")
func (s *Store) SetFilterMode(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "blocklist" && mode != "allowlist" {
		return fmt.Errorf("invalid filter mode: %s (must be 'blocklist' or 'allowlist')", mode)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketMetrics)
		if b == nil {
			return fmt.Errorf("system_metrics bucket missing")
		}
		return b.Put([]byte("crawler_filter_mode"), []byte(mode))
	})
}

// AddToAllowlist records a domain in universal_allowlist
func (s *Store) AddToAllowlist(domain, reason string) error {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return fmt.Errorf("domain cannot be empty")
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bList := tx.Bucket(bucketAllowlist)
		if bList == nil {
			return fmt.Errorf("allowlist bucket missing")
		}

		entry := AllowlistEntry{
			Domain:  norm,
			Reason:  strings.TrimSpace(reason),
			AddedAt: time.Now(),
		}
		data, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		return bList.Put([]byte(norm), data)
	})
}

// RemoveFromAllowlist deletes a domain from the allowlist
func (s *Store) RemoveFromAllowlist(domain string) error {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return fmt.Errorf("domain cannot be empty")
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bList := tx.Bucket(bucketAllowlist)
		if bList != nil {
			_ = bList.Delete([]byte(norm))
		}
		return nil
	})
}

// ListAllowlist returns all active universal allowlist rules ordered by added date descending
func (s *Store) ListAllowlist() ([]AllowlistEntry, error) {
	var list []AllowlistEntry
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketAllowlist)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var e AllowlistEntry
			if err := json.Unmarshal(v, &e); err == nil {
				list = append(list, e)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].AddedAt.After(list[j].AddedAt)
	})
	return list, nil
}

// IsDomainAllowed checks whether a domain or any of its parent domains are in universal_allowlist
func (s *Store) IsDomainAllowed(domain string) (bool, error) {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return false, nil
	}

	var allowed bool
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketAllowlist)
		if b == nil {
			return nil
		}

		// 1. Exact match
		if b.Get([]byte(norm)) != nil {
			allowed = true
			return nil
		}

		// 2. Subdomain check: e.g. sub.foo.com matches foo.com
		parts := strings.Split(norm, ".")
		for i := 1; i < len(parts)-1; i++ {
			parent := strings.Join(parts[i:], ".")
			if b.Get([]byte(parent)) != nil {
				allowed = true
				return nil
			}
		}
		return nil
	})
	return allowed, err
}

// SaveSnapshot saves gzip-compressed raw HTML for a URL, adhering to a 2MB uncompressed cap
func (s *Store) SaveSnapshot(pageURL string, rawHTML string) error {
	trimmedURL := strings.TrimSpace(pageURL)
	if trimmedURL == "" {
		return fmt.Errorf("empty url for snapshot")
	}

	// Cap at 2MB uncompressed HTML
	const maxSnapshotBytes = 2 * 1024 * 1024
	if len(rawHTML) > maxSnapshotBytes {
		rawHTML = rawHTML[:maxSnapshotBytes]
	}

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write([]byte(rawHTML)); err != nil {
		_ = gw.Close()
		return fmt.Errorf("gzip compress snapshot: %w", err)
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("gzip close: %w", err)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSnapshots)
		if b == nil {
			return fmt.Errorf("snapshots bucket missing")
		}
		return b.Put([]byte(trimmedURL), buf.Bytes())
	})
}

// GetSnapshot retrieves and decompresses the cached HTML snapshot for a given URL
func (s *Store) GetSnapshot(pageURL string) (string, error) {
	trimmedURL := strings.TrimSpace(pageURL)
	if trimmedURL == "" {
		return "", fmt.Errorf("empty url for snapshot")
	}

	var gzippedData []byte
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSnapshots)
		if b == nil {
			return nil
		}
		val := b.Get([]byte(trimmedURL))
		if val != nil {
			gzippedData = make([]byte, len(val))
			copy(gzippedData, val)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(gzippedData) == 0 {
		return "", fmt.Errorf("snapshot not found for %s", trimmedURL)
	}

	gr, err := gzip.NewReader(bytes.NewReader(gzippedData))
	if err != nil {
		return "", fmt.Errorf("decompress gzip snapshot: %w", err)
	}
	defer gr.Close()

	decompressed, err := io.ReadAll(gr)
	if err != nil {
		return "", fmt.Errorf("read decompressed snapshot: %w", err)
	}

	return string(decompressed), nil
}

// DeleteSnapshotsByDomain deletes all cached snapshots for a specific domain
func (s *Store) DeleteSnapshotsByDomain(domain string) (int, error) {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return 0, nil
	}

	deleted := 0
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSnapshots)
		if b == nil {
			return nil
		}
		var keysToDelete [][]byte
		c := b.Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			kStr := string(k)
			if parsed, err := url.Parse(kStr); err == nil {
				if strings.EqualFold(parsed.Hostname(), norm) || strings.HasSuffix(strings.ToLower(parsed.Hostname()), "."+norm) {
					keysToDelete = append(keysToDelete, append([]byte(nil), k...))
				}
			}
		}
		for _, k := range keysToDelete {
			if err := b.Delete(k); err == nil {
				deleted++
			}
		}
		return nil
	})
	return deleted, err
}

// IsDomainPermitted evaluates whether a domain may be crawled based on the active filter mode
func (s *Store) IsDomainPermitted(domain string) (bool, error) {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return false, nil
	}

	mode, err := s.GetFilterMode()
	if err != nil {
		mode = "blocklist"
	}

	// In allowlist mode: must be allowed AND not blocked
	if mode == "allowlist" {
		allowed, err := s.IsDomainAllowed(norm)
		if err != nil || !allowed {
			return false, err
		}
		blocked, err := s.IsDomainBlocked(norm)
		if err != nil || blocked {
			return false, err
		}
		return true, nil
	}

	// In blocklist mode (default): must not be blocked
	blocked, err := s.IsDomainBlocked(norm)
	if err != nil || blocked {
		return false, err
	}
	return true, nil
}

// RecordQuery stores a successful search query in query_history (capped at 500 entries).
func (s *Store) RecordQuery(q string) error {
	trimmed := strings.TrimSpace(q)
	if trimmed == "" || len(trimmed) > 200 {
		return nil
	}
	key := strings.ToLower(trimmed)
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketQueryHistory)
		if b == nil {
			return nil
		}
		ts := make([]byte, 8)
		binary.BigEndian.PutUint64(ts, uint64(time.Now().UnixNano()))
		if err := b.Put([]byte(key), ts); err != nil {
			return err
		}
		// Cap at 500 entries by evicting oldest if needed
		if b.Stats().KeyN > 500 {
			var oldestKey []byte
			var oldestTS uint64 = ^uint64(0)
			_ = b.ForEach(func(k, v []byte) error {
				if len(v) == 8 {
					vts := binary.BigEndian.Uint64(v)
					if vts < oldestTS {
						oldestTS = vts
						oldestKey = append([]byte(nil), k...)
					}
				}
				return nil
			})
			if oldestKey != nil {
				_ = b.Delete(oldestKey)
			}
		}
		return nil
	})
}

// SuggestQueries returns recent queries matching the given prefix, ordered by recency.
func (s *Store) SuggestQueries(prefix string, limit int) []string {
	if limit <= 0 {
		limit = 5
	}
	lowerPrefix := strings.ToLower(strings.TrimSpace(prefix))
	type qItem struct {
		query string
		ts    uint64
	}
	var matches []qItem
	_ = s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketQueryHistory)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			ks := string(k)
			if lowerPrefix == "" || strings.HasPrefix(ks, lowerPrefix) {
				var ts uint64
				if len(v) == 8 {
					ts = binary.BigEndian.Uint64(v)
				}
				matches = append(matches, qItem{query: ks, ts: ts})
			}
			return nil
		})
	})
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].ts > matches[j].ts
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = m.query
	}
	return out
}

type RecrawlPolicy struct {
	TargetURL     string    `json:"target_url"`
	IntervalHours int       `json:"interval_hours"`
	MaxDepth      int       `json:"max_depth"`
	MaxPages      int       `json:"max_pages"`
	RenderJS      bool      `json:"render_js"`
	Enabled       bool      `json:"enabled"`
	LastRunAt     time.Time `json:"last_run_at,omitempty"`
	NextRunAt     time.Time `json:"next_run_at"`
	CreatedAt     time.Time `json:"created_at"`
}

type HTTPMeta struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	ContentHash  string `json:"content_hash,omitempty"`
}

func (s *Store) SaveRecrawlPolicy(p RecrawlPolicy) error {
	p.TargetURL = strings.TrimSpace(p.TargetURL)
	if p.TargetURL == "" {
		return fmt.Errorf("target_url is required")
	}
	if p.IntervalHours <= 0 {
		p.IntervalHours = 24
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	if p.NextRunAt.IsZero() {
		p.NextRunAt = time.Now().Add(time.Duration(p.IntervalHours) * time.Hour)
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketRecrawlPolicies)
		if b == nil {
			return fmt.Errorf("recrawl_policies bucket missing")
		}
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return b.Put([]byte(p.TargetURL), data)
	})
}

func (s *Store) ListRecrawlPolicies() ([]RecrawlPolicy, error) {
	var list []RecrawlPolicy
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketRecrawlPolicies)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var p RecrawlPolicy
			if err := json.Unmarshal(v, &p); err == nil {
				list = append(list, p)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].NextRunAt.Before(list[j].NextRunAt)
	})
	return list, nil
}

func (s *Store) DeleteRecrawlPolicy(targetURL string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketRecrawlPolicies)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(strings.TrimSpace(targetURL)))
	})
}

func (s *Store) SaveHTTPMeta(pageURL string, meta HTTPMeta) error {
	trimmed := strings.TrimSpace(pageURL)
	if trimmed == "" || (meta.ETag == "" && meta.LastModified == "" && meta.ContentHash == "") {
		return nil
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketHTTPMeta)
		if b == nil {
			return nil
		}
		data, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		return b.Put([]byte(trimmed), data)
	})
}

func (s *Store) GetHTTPMeta(pageURL string) (HTTPMeta, bool) {
	var meta HTTPMeta
	var found bool
	_ = s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketHTTPMeta)
		if b == nil {
			return nil
		}
		if v := b.Get([]byte(strings.TrimSpace(pageURL))); v != nil {
			if err := json.Unmarshal(v, &meta); err == nil {
				found = true
			}
		}
		return nil
	})
	return meta, found
}

