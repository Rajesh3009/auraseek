package indexer

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/blugelabs/bluge"
)

type IndexedPage struct {
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Domain      string    `json:"domain"`
	Body        string    `json:"body"`
	CrawledAt   time.Time `json:"crawled_at"`
}

type SearchResultItem struct {
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Snippet   string    `json:"snippet"`
	Score     float64   `json:"score"`
	Domain    string    `json:"domain"`
	CrawledAt time.Time `json:"crawled_at"`
}

type SearchResponse struct {
	Query   string             `json:"query"`
	Total   int                `json:"total"`
	Page    int                `json:"page"`
	Limit   int                `json:"limit"`
	TookMs  int64              `json:"took_ms"`
	Results []SearchResultItem `json:"results"`
}

type Indexer struct {
	writer *bluge.Writer
	mu     sync.RWMutex
}

func Open(indexPath string) (*Indexer, error) {
	cfg := bluge.DefaultConfig(indexPath)
	writer, err := bluge.OpenWriter(cfg)
	if err != nil {
		return nil, fmt.Errorf("open bluge writer: %w", err)
	}

	return &Indexer{
		writer: writer,
	}, nil
}

func (idx *Indexer) Close() error {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	return idx.writer.Close()
}

func (idx *Indexer) IndexPage(page IndexedPage) error {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	parsed, _ := url.Parse(page.URL)
	domain := page.Domain
	if domain == "" && parsed != nil {
		domain = parsed.Hostname()
	}

	crawledAt := page.CrawledAt
	if crawledAt.IsZero() {
		crawledAt = time.Now()
	}

	doc := bluge.NewDocument(page.URL).
		AddField(bluge.NewKeywordField("url", page.URL).StoreValue()).
		AddField(bluge.NewTextField("title", page.Title).StoreValue().HighlightMatches()).
		AddField(bluge.NewTextField("body", page.Body).StoreValue().HighlightMatches()).
		AddField(bluge.NewTextField("description", page.Description).StoreValue()).
		AddField(bluge.NewKeywordField("domain", domain).StoreValue()).
		AddField(bluge.NewDateTimeField("crawled_at", crawledAt).StoreValue())

	return idx.writer.Update(doc.ID(), doc)
}

func (idx *Indexer) Search(ctx context.Context, queryString string, page, limit int) (*SearchResponse, error) {
	start := time.Now()

	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	idx.mu.RLock()
	reader, err := idx.writer.Reader()
	idx.mu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("get reader: %w", err)
	}
	defer reader.Close()

	var q bluge.Query
	trimmed := strings.TrimSpace(queryString)
	if trimmed == "" || trimmed == "*" {
		q = bluge.NewMatchAllQuery()
	} else {
		// Boolean disjunction with boost on title
		titleQuery := bluge.NewMatchQuery(trimmed).SetField("title").SetBoost(2.5)
		bodyQuery := bluge.NewMatchQuery(trimmed).SetField("body")
		descQuery := bluge.NewMatchQuery(trimmed).SetField("description").SetBoost(1.5)

		q = bluge.NewBooleanQuery().
			AddShould(titleQuery).
			AddShould(descQuery).
			AddShould(bodyQuery)
	}

	req := bluge.NewTopNSearch(offset+limit, q).WithStandardAggregations()
	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("search error: %w", err)
	}

	var results []SearchResultItem
	count := 0

	match, err := dmi.Next()
	for err == nil && match != nil {
		if count >= offset && len(results) < limit {
			item := SearchResultItem{
				Score: match.Score,
			}
			var bodyText, descText string

			err = match.VisitStoredFields(func(field string, value []byte) bool {
				switch field {
				case "url":
					item.URL = string(value)
				case "title":
					item.Title = string(value)
				case "domain":
					item.Domain = string(value)
				case "description":
					descText = string(value)
				case "body":
					bodyText = string(value)
				case "crawled_at":
					if t, err := bluge.DecodeDateTime(value); err == nil {
						item.CrawledAt = t
					}
				}
				return true
			})
			if err != nil {
				return nil, err
			}

			// Generate snippet
			item.Snippet = generateSnippet(bodyText, descText, trimmed)
			results = append(results, item)
		}
		count++
		match, err = dmi.Next()
	}

	total := int(dmi.Aggregations().Count())
	if total == 0 && count > 0 {
		total = count
	}

	return &SearchResponse{
		Query:   queryString,
		Total:   total,
		Page:    page,
		Limit:   limit,
		TookMs:  time.Since(start).Milliseconds(),
		Results: results,
	}, nil
}

func (idx *Indexer) TotalPages(ctx context.Context) (int, error) {
	idx.mu.RLock()
	reader, err := idx.writer.Reader()
	idx.mu.RUnlock()
	if err != nil {
		return 0, err
	}
	defer reader.Close()

	count, err := reader.Count()
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func generateSnippet(body, description, query string) string {
	text := body
	if strings.TrimSpace(text) == "" {
		text = description
	}
	if strings.TrimSpace(text) == "" {
		return ""
	}

	terms := extractTerms(query)
	if len(terms) == 0 {
		if len(text) > 200 {
			return text[:200] + "..."
		}
		return text
	}

	// Find position of first matching term
	lowerText := strings.ToLower(text)
	firstPos := -1
	for _, term := range terms {
		pos := strings.Index(lowerText, term)
		if pos != -1 && (firstPos == -1 || pos < firstPos) {
			firstPos = pos
		}
	}

	if firstPos == -1 {
		if len(text) > 220 {
			return text[:220] + "..."
		}
		return text
	}

	// Window surrounding match
	start := firstPos - 60
	prefix := "... "
	if start <= 0 {
		start = 0
		prefix = ""
	}

	end := firstPos + 160
	suffix := " ..."
	if end >= len(text) {
		end = len(text)
		suffix = ""
	}

	snippet := text[start:end]

	// Highlight terms in snippet
	for _, term := range terms {
		re := regexp.MustCompile("(?i)\\b(" + regexp.QuoteMeta(term) + ")\\b")
		snippet = re.ReplaceAllString(snippet, "<b>$1</b>")
	}

	return prefix + snippet + suffix
}

func extractTerms(query string) []string {
	words := strings.Fields(strings.ToLower(query))
	var terms []string
	for _, w := range words {
		w = strings.Trim(w, `"'.,!?()[]{}:;`)
		if len(w) > 1 && w != "and" && w != "or" && w != "not" {
			terms = append(terms, w)
		}
	}
	return terms
}
