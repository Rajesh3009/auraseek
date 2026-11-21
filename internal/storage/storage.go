package storage

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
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
)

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
		for _, b := range [][]byte{bucketJobs, bucketVisited, bucketQueue, bucketEdges, bucketDiscovered, bucketMetrics} {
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
