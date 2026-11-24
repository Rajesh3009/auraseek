package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

type PageRankResult struct {
	Domain string  `json:"domain"`
	Score  float64 `json:"score"`
}

// ComputePageRank calculates domain-level PageRank using power iteration (damping factor 0.85)
// across directed Link Edges in bucketEdges, normalizing scores between 0.0 and 1.0.
func (s *Store) ComputePageRank() (map[string]float64, time.Duration, error) {
	start := time.Now()

	nodeSet := make(map[string]bool)
	type edgeEntry struct {
		src    string
		dst    string
		weight float64
	}
	var edgeList []edgeEntry

	// 1. Gather all nodes and edges from bucketEdges
	err := s.db.View(func(tx *bolt.Tx) error {
		bEdges := tx.Bucket(bucketEdges)
		if bEdges != nil {
			_ = bEdges.ForEach(func(k, v []byte) error {
				parts := bytes.Split(k, []byte{0})
				if len(parts) != 2 {
					return nil
				}
				src := NormalizeDomain(string(parts[0]))
				dst := NormalizeDomain(string(parts[1]))
				if src == "" || dst == "" || src == dst {
					return nil
				}
				w, _ := strconv.ParseFloat(string(v), 64)
				if w <= 0 {
					w = 1.0
				}
				nodeSet[src] = true
				nodeSet[dst] = true
				edgeList = append(edgeList, edgeEntry{src: src, dst: dst, weight: w})
				return nil
			})
		}

		// Also include target domains from jobs and discovered domains as vertices
		bJobs := tx.Bucket(bucketJobs)
		if bJobs != nil {
			_ = bJobs.ForEach(func(k, v []byte) error {
				var job CrawlJob
				if err := parseJSON(v, &job); err == nil && job.TargetURL != "" {
					if u, err := url.Parse(job.TargetURL); err == nil && u.Hostname() != "" {
						d := NormalizeDomain(u.Hostname())
						if d != "" {
							nodeSet[d] = true
						}
					}
				}
				return nil
			})
		}

		bDisc := tx.Bucket(bucketDiscovered)
		if bDisc != nil {
			_ = bDisc.ForEach(func(k, v []byte) error {
				d := NormalizeDomain(string(k))
				if d != "" {
					nodeSet[d] = true
				}
				return nil
			})
		}

		return nil
	})
	if err != nil {
		return nil, 0, err
	}

	nodes := make([]string, 0, len(nodeSet))
	for n := range nodeSet {
		nodes = append(nodes, n)
	}

	N := len(nodes)
	if N == 0 {
		return make(map[string]float64), time.Since(start), nil
	}

	nodeIdx := make(map[string]int, N)
	for i, n := range nodes {
		nodeIdx[n] = i
	}

	if N == 1 {
		singleMap := map[string]float64{nodes[0]: 1.0}
		_ = s.SavePageRanks(singleMap)
		return singleMap, time.Since(start), nil
	}

	// Build adjacency structures
	outWeights := make([]float64, N)
	type inLink struct {
		srcIdx int
		weight float64
	}
	inLinks := make([][]inLink, N)

	for _, e := range edgeList {
		sIdx, ok1 := nodeIdx[e.src]
		dIdx, ok2 := nodeIdx[e.dst]
		if ok1 && ok2 {
			outWeights[sIdx] += e.weight
			inLinks[dIdx] = append(inLinks[dIdx], inLink{srcIdx: sIdx, weight: e.weight})
		}
	}

	// 2. Power Iteration (damping factor 0.85)
	const d = 0.85
	const maxIterations = 30
	const epsilon = 1e-6

	pr := make([]float64, N)
	initialVal := 1.0 / float64(N)
	for i := range pr {
		pr[i] = initialVal
	}

	nextPR := make([]float64, N)

	for iter := 0; iter < maxIterations; iter++ {
		// Calculate dangling node mass
		var danglingMass float64
		for i := 0; i < N; i++ {
			if outWeights[i] == 0 {
				danglingMass += pr[i]
			}
		}

		baseValue := (1.0-d)/float64(N) + (d * danglingMass / float64(N))
		var maxDiff float64

		for i := 0; i < N; i++ {
			var incomingSum float64
			for _, in := range inLinks[i] {
				if outWeights[in.srcIdx] > 0 {
					incomingSum += pr[in.srcIdx] * (in.weight / outWeights[in.srcIdx])
				}
			}
			nextPR[i] = baseValue + (d * incomingSum)
			diff := math.Abs(nextPR[i] - pr[i])
			if diff > maxDiff {
				maxDiff = diff
			}
		}

		copy(pr, nextPR)
		if maxDiff < epsilon {
			break
		}
	}

	// 3. Normalize scores so that maximum PageRank = 1.0
	var maxScore float64
	for _, val := range pr {
		if val > maxScore {
			maxScore = val
		}
	}

	scores := make(map[string]float64, N)
	for i, n := range nodes {
		if maxScore > 0 {
			scores[n] = pr[i] / maxScore
		} else {
			scores[n] = 0.1
		}
	}

	// Save to BoltDB
	err = s.SavePageRanks(scores)
	return scores, time.Since(start), err
}

func parseJSON(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// SavePageRanks persists domain PageRank scores into bucketPageRank
func (s *Store) SavePageRanks(scores map[string]float64) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketPageRank)
		if b == nil {
			return fmt.Errorf("pagerank bucket missing")
		}
		for domain, score := range scores {
			norm := NormalizeDomain(domain)
			if norm == "" {
				continue
			}
			val := []byte(fmt.Sprintf("%.6f", score))
			if err := b.Put([]byte(norm), val); err != nil {
				return err
			}
		}
		return nil
	})
}

// GetPageRank returns the PageRank authority score for a domain (0.0 to 1.0)
func (s *Store) GetPageRank(domain string) float64 {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return 0.0
	}

	var score float64
	_ = s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketPageRank)
		if b == nil {
			return nil
		}
		v := b.Get([]byte(norm))
		if v == nil {
			// Check parent domain
			parts := strings.Split(norm, ".")
			if len(parts) > 2 {
				parent := strings.Join(parts[1:], ".")
				v = b.Get([]byte(parent))
			}
		}
		if v != nil {
			score, _ = strconv.ParseFloat(string(v), 64)
		}
		return nil
	})
	return score
}

// GetAllPageRanks returns all stored domain PageRank scores
func (s *Store) GetAllPageRanks() (map[string]float64, error) {
	results := make(map[string]float64)
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketPageRank)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			val, _ := strconv.ParseFloat(string(v), 64)
			results[string(k)] = val
			return nil
		})
	})
	return results, err
}
