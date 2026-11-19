package storage

import (
	"encoding/json"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"
)

var (
	bucketJobs    = []byte("crawl_jobs")
	bucketVisited = []byte("visited_urls")
	bucketQueue   = []byte("crawl_queue")
)

type CrawlJob struct {
	ID           string    `json:"id"`
	TargetURL    string    `json:"target_url"`
	MaxDepth     int       `json:"max_depth"`
	MaxPages     int       `json:"max_pages"`
	RateLimitMs  int       `json:"rate_limit_ms"`
	RenderJS     bool      `json:"render_js"`
	Status       string    `json:"status"` // "queued", "running", "completed", "failed"
	PagesVisited int       `json:"pages_visited"`
	QueueSize    int       `json:"queue_size"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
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
		for _, b := range [][]byte{bucketJobs, bucketVisited, bucketQueue} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return fmt.Errorf("create bucket %s: %w", string(b), err)
			}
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
