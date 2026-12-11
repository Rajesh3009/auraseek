package indexer

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/blugelabs/bluge"
	"github.com/blugelabs/bluge/search"
	"github.com/blugelabs/bluge/search/aggregations"
)

type IndexedPage struct {
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Domain      string    `json:"domain"`
	Body        string    `json:"body"`
	Favicon     string    `json:"favicon,omitempty"`
	OGImage     string    `json:"og_image,omitempty"`
	CrawledAt   time.Time `json:"crawled_at"`
}

type IndexedImage struct {
	ImageURL  string    `json:"image_url"`
	PageURL   string    `json:"page_url"`
	PageTitle string    `json:"page_title"`
	Domain    string    `json:"domain"`
	Alt       string    `json:"alt"`
	Title     string    `json:"title"`
	Caption   string    `json:"caption"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	CrawledAt time.Time `json:"crawled_at"`
}

type SearchResultItem struct {
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Snippet   string    `json:"snippet"`
	Score     float64   `json:"score"`
	Domain    string    `json:"domain"`
	Favicon   string    `json:"favicon,omitempty"`
	OGImage   string    `json:"og_image,omitempty"`
	CrawledAt time.Time `json:"crawled_at"`
}

type ImageSearchResultItem struct {
	ImageURL  string    `json:"image_url"`
	PageURL   string    `json:"page_url"`
	PageTitle string    `json:"page_title"`
	Domain    string    `json:"domain"`
	Alt       string    `json:"alt"`
	Title     string    `json:"title"`
	Caption   string    `json:"caption"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Score     float64   `json:"score"`
	CrawledAt time.Time `json:"crawled_at"`
}

type FacetItem struct {
	Term  string `json:"term"`
	Count int    `json:"count"`
}

type SearchOptions struct {
	Query  string
	Domain string
	Since  time.Time
	SortBy string // "relevance" or "date"
	Page   int
	Limit  int
	Ranker func(domain string) float64
}

type SearchResponse struct {
	Query         string                  `json:"query"`
	Type          string                  `json:"type"`
	Total         int                     `json:"total"`
	Page          int                     `json:"page"`
	Limit         int                     `json:"limit"`
	TookMs        int64                   `json:"took_ms"`
	FuzzyFallback bool                    `json:"fuzzy_fallback,omitempty"`
	Facets        map[string][]FacetItem  `json:"facets,omitempty"`
	Results       []SearchResultItem      `json:"results,omitempty"`
	Images        []ImageSearchResultItem `json:"images,omitempty"`
}

type Indexer struct {
	writer    *bluge.Writer
	indexPath string
	mu        sync.RWMutex
}

func Open(indexPath string) (*Indexer, error) {
	cfg := bluge.DefaultConfig(indexPath)
	writer, err := bluge.OpenWriter(cfg)
	if err != nil {
		return nil, fmt.Errorf("open bluge writer: %w", err)
	}

	return &Indexer{
		writer:    writer,
		indexPath: indexPath,
	}, nil
}

// DiskSize returns the total on-disk size of all search index segment files in bytes
func (idx *Indexer) DiskSize() (int64, error) {
	idx.mu.RLock()
	dir := idx.indexPath
	idx.mu.RUnlock()
	if dir == "" {
		return 0, nil
	}
	var total int64
	err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total, err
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
		AddField(bluge.NewKeywordField("doc_type", "page").StoreValue()).
		AddField(bluge.NewKeywordField("url", page.URL).StoreValue()).
		AddField(bluge.NewTextField("title", page.Title).StoreValue().HighlightMatches()).
		AddField(bluge.NewTextField("body", page.Body).StoreValue().HighlightMatches()).
		AddField(bluge.NewTextField("description", page.Description).StoreValue()).
		AddField(bluge.NewKeywordField("domain", domain).StoreValue()).
		AddField(bluge.NewDateTimeField("crawled_at", crawledAt).StoreValue())

	if page.Favicon != "" {
		doc.AddField(bluge.NewKeywordField("favicon", page.Favicon).StoreValue())
	}
	if page.OGImage != "" {
		doc.AddField(bluge.NewKeywordField("og_image", page.OGImage).StoreValue())
	}

	if splitText := splitIdentifiers(page.Title + " " + page.Description + " " + page.Body); splitText != "" {
		doc.AddField(bluge.NewTextField("split_text", splitText))
	}

	return idx.writer.Update(doc.ID(), doc)
}

func (idx *Indexer) IndexImage(img IndexedImage) error {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	parsed, _ := url.Parse(img.PageURL)
	domain := img.Domain
	if domain == "" && parsed != nil {
		domain = parsed.Hostname()
	}

	crawledAt := img.CrawledAt
	if crawledAt.IsZero() {
		crawledAt = time.Now()
	}

	docID := fmt.Sprintf("img:%s:%s", img.ImageURL, img.PageURL)

	doc := bluge.NewDocument(docID).
		AddField(bluge.NewKeywordField("doc_type", "image").StoreValue()).
		AddField(bluge.NewKeywordField("image_url", img.ImageURL).StoreValue()).
		AddField(bluge.NewKeywordField("page_url", img.PageURL).StoreValue()).
		AddField(bluge.NewTextField("page_title", img.PageTitle).StoreValue()).
		AddField(bluge.NewKeywordField("domain", domain).StoreValue()).
		AddField(bluge.NewTextField("alt", img.Alt).StoreValue()).
		AddField(bluge.NewTextField("title", img.Title).StoreValue()).
		AddField(bluge.NewTextField("caption", img.Caption).StoreValue()).
		AddField(bluge.NewNumericField("width", float64(img.Width)).StoreValue()).
		AddField(bluge.NewNumericField("height", float64(img.Height)).StoreValue()).
		AddField(bluge.NewDateTimeField("crawled_at", crawledAt).StoreValue())

	if splitText := splitIdentifiers(img.Alt + " " + img.Title + " " + img.Caption + " " + img.PageTitle); splitText != "" {
		doc.AddField(bluge.NewTextField("split_text", splitText))
	}

	return idx.writer.Update(doc.ID(), doc)
}

func (idx *Indexer) Search(ctx context.Context, queryString string, page, limit int) (*SearchResponse, error) {
	return idx.SearchWithOptions(ctx, SearchOptions{
		Query: queryString,
		Page:  page,
		Limit: limit,
	})
}

func (idx *Indexer) SearchWithOptions(ctx context.Context, opts SearchOptions) (*SearchResponse, error) {
	start := time.Now()

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	page := opts.Page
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

	trimmed := strings.TrimSpace(opts.Query)
	boolQ := bluge.NewBooleanQuery()
	boolQ.AddMust(bluge.NewTermQuery("page").SetField("doc_type"))

	// Filter by Domain if specified
	if opts.Domain != "" {
		boolQ.AddMust(bluge.NewTermQuery(strings.ToLower(strings.TrimSpace(opts.Domain))).SetField("domain"))
	}

	// Filter by Since date range if specified
	if !opts.Since.IsZero() {
		boolQ.AddMust(bluge.NewDateRangeInclusiveQuery(opts.Since, time.Now(), true, true).SetField("crawled_at"))
	}

	if trimmed != "" && trimmed != "*" {
		matchQ := buildPageMatchQuery(trimmed)
		boolQ.AddMust(matchQ)
	}

	req := bluge.NewTopNSearch(offset+limit, boolQ).WithStandardAggregations()
	req.AddAggregation("domains", aggregations.NewTermsAggregation(search.Field("domain"), 30))

	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("search error: %w", err)
	}

	fuzzyFallback := false
	if trimmed != "" && trimmed != "*" && len(trimmed) >= 4 && dmi.Aggregations().Count() < 3 {
		fuzzyBoolQ := bluge.NewBooleanQuery()
		fuzzyBoolQ.AddMust(bluge.NewTermQuery("page").SetField("doc_type"))
		if opts.Domain != "" {
			fuzzyBoolQ.AddMust(bluge.NewTermQuery(strings.ToLower(strings.TrimSpace(opts.Domain))).SetField("domain"))
		}
		if !opts.Since.IsZero() {
			fuzzyBoolQ.AddMust(bluge.NewDateRangeInclusiveQuery(opts.Since, time.Now(), true, true).SetField("crawled_at"))
		}
		fuzzyMatchQ := bluge.NewBooleanQuery().
			AddShould(bluge.NewMatchQuery(trimmed).SetField("title").SetFuzziness(1).SetBoost(2.5)).
			AddShould(bluge.NewMatchQuery(trimmed).SetField("description").SetFuzziness(1).SetBoost(1.5)).
			AddShould(bluge.NewMatchQuery(trimmed).SetField("body").SetFuzziness(1))
		fuzzyBoolQ.AddMust(fuzzyMatchQ)

		fuzzyReq := bluge.NewTopNSearch(offset+limit, fuzzyBoolQ).WithStandardAggregations()
		fuzzyReq.AddAggregation("domains", aggregations.NewTermsAggregation(search.Field("domain"), 30))
		if fuzzyDmi, fErr := reader.Search(ctx, fuzzyReq); fErr == nil && fuzzyDmi.Aggregations().Count() > dmi.Aggregations().Count() {
			dmi = fuzzyDmi
			fuzzyFallback = true
		}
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
				case "favicon":
					item.Favicon = string(value)
				case "og_image":
					item.OGImage = string(value)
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

			// Apply PageRank authority weighting
			if opts.Ranker != nil && item.Domain != "" {
				pr := opts.Ranker(item.Domain)
				item.Score = match.Score * (1.0 + 2.0*pr)
			}

			item.Snippet = generateSnippet(bodyText, descText, trimmed)
			results = append(results, item)
		}
		count++
		match, err = dmi.Next()
	}

	// Sort results according to requested strategy
	if opts.SortBy == "date" {
		sort.Slice(results, func(i, j int) bool {
			return results[i].CrawledAt.After(results[j].CrawledAt)
		})
	} else if opts.Ranker != nil {
		sort.Slice(results, func(i, j int) bool {
			return results[i].Score > results[j].Score
		})
	}

	total := int(dmi.Aggregations().Count())
	if total == 0 && count > 0 {
		total = count
	}

	facetsMap := make(map[string][]FacetItem)
	if dmi.Aggregations() != nil {
		var domainFacets []FacetItem
		for _, b := range dmi.Aggregations().Buckets("domains") {
			if b.Count() > 0 && b.Name() != "" {
				domainFacets = append(domainFacets, FacetItem{
					Term:  b.Name(),
					Count: int(b.Count()),
				})
			}
		}
		if len(domainFacets) > 0 {
			facetsMap["domains"] = domainFacets
		}
	}

	return &SearchResponse{
		Query:         opts.Query,
		Type:          "web",
		Total:         total,
		Page:          page,
		Limit:         limit,
		TookMs:        time.Since(start).Milliseconds(),
		FuzzyFallback: fuzzyFallback,
		Facets:        facetsMap,
		Results:       results,
	}, nil
}

// SuggestTitles returns up to `limit` unique indexed page titles matching the given prefix.
func (idx *Indexer) SuggestTitles(ctx context.Context, prefix string, limit int) ([]string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(prefix))
	if trimmed == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}

	idx.mu.RLock()
	reader, err := idx.writer.Reader()
	idx.mu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("get reader: %w", err)
	}
	defer reader.Close()

	q := bluge.NewBooleanQuery().
		AddMust(bluge.NewTermQuery("page").SetField("doc_type")).
		AddMust(bluge.NewPrefixQuery(trimmed).SetField("title"))

	req := bluge.NewTopNSearch(limit*3, q)
	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var titles []string
	match, err := dmi.Next()
	for err == nil && match != nil && len(titles) < limit {
		var title string
		_ = match.VisitStoredFields(func(field string, value []byte) bool {
			if field == "title" {
				title = string(value)
				return false
			}
			return true
		})
		if title != "" && !seen[strings.ToLower(title)] {
			seen[strings.ToLower(title)] = true
			titles = append(titles, title)
		}
		match, err = dmi.Next()
	}
	return titles, nil
}

func (idx *Indexer) SearchImages(ctx context.Context, queryString string, page, limit int) (*SearchResponse, error) {
	return idx.SearchImagesWithOptions(ctx, SearchOptions{
		Query: queryString,
		Page:  page,
		Limit: limit,
	})
}

func (idx *Indexer) SearchImagesWithOptions(ctx context.Context, opts SearchOptions) (*SearchResponse, error) {
	start := time.Now()

	limit := opts.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	page := opts.Page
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

	trimmed := strings.TrimSpace(opts.Query)
	boolQ := bluge.NewBooleanQuery()
	boolQ.AddMust(bluge.NewTermQuery("image").SetField("doc_type"))

	if opts.Domain != "" {
		boolQ.AddMust(bluge.NewTermQuery(strings.ToLower(strings.TrimSpace(opts.Domain))).SetField("domain"))
	}

	if trimmed != "" && trimmed != "*" {
		matchQ := buildImageMatchQuery(trimmed)
		boolQ.AddMust(matchQ)
	}

	req := bluge.NewTopNSearch(offset+limit, boolQ).WithStandardAggregations()
	req.AddAggregation("domains", aggregations.NewTermsAggregation(search.Field("domain"), 30))
	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("image search error: %w", err)
	}

	var images []ImageSearchResultItem
	count := 0

	match, err := dmi.Next()
	for err == nil && match != nil {
		if count >= offset && len(images) < limit {
			item := ImageSearchResultItem{
				Score: match.Score,
			}

			err = match.VisitStoredFields(func(field string, value []byte) bool {
				switch field {
				case "image_url":
					item.ImageURL = string(value)
				case "page_url":
					item.PageURL = string(value)
				case "page_title":
					item.PageTitle = string(value)
				case "domain":
					item.Domain = string(value)
				case "alt":
					item.Alt = string(value)
				case "title":
					item.Title = string(value)
				case "caption":
					item.Caption = string(value)
				case "width":
					if w, err := bluge.DecodeNumericFloat64(value); err == nil {
						item.Width = int(w)
					}
				case "height":
					if h, err := bluge.DecodeNumericFloat64(value); err == nil {
						item.Height = int(h)
					}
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

			images = append(images, item)
		}
		count++
		match, err = dmi.Next()
	}

	total := int(dmi.Aggregations().Count())
	if total == 0 && count > 0 {
		total = count
	}

	facetsMap := make(map[string][]FacetItem)
	if dmi.Aggregations() != nil {
		var domainFacets []FacetItem
		for _, b := range dmi.Aggregations().Buckets("domains") {
			if b.Count() > 0 && b.Name() != "" {
				domainFacets = append(domainFacets, FacetItem{
					Term:  b.Name(),
					Count: int(b.Count()),
				})
			}
		}
		if len(domainFacets) > 0 {
			facetsMap["domains"] = domainFacets
		}
	}

	return &SearchResponse{
		Query:  opts.Query,
		Type:   "image",
		Total:  total,
		Page:   page,
		Limit:  limit,
		TookMs: time.Since(start).Milliseconds(),
		Facets: facetsMap,
		Images: images,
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

	req := bluge.NewTopNSearch(1, bluge.NewTermQuery("page").SetField("doc_type")).WithStandardAggregations()
	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return 0, err
	}
	return int(dmi.Aggregations().Count()), nil
}

func (idx *Indexer) TotalImages(ctx context.Context) (int, error) {
	idx.mu.RLock()
	reader, err := idx.writer.Reader()
	idx.mu.RUnlock()
	if err != nil {
		return 0, err
	}
	defer reader.Close()

	req := bluge.NewTopNSearch(1, bluge.NewTermQuery("image").SetField("doc_type")).WithStandardAggregations()
	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return 0, err
	}
	return int(dmi.Aggregations().Count()), nil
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

func (idx *Indexer) GetRecent(ctx context.Context, pageLimit, imageLimit int) ([]SearchResultItem, []ImageSearchResultItem, error) {
	if pageLimit <= 0 {
		pageLimit = 8
	}
	if imageLimit <= 0 {
		imageLimit = 12
	}

	idx.mu.RLock()
	reader, err := idx.writer.Reader()
	idx.mu.RUnlock()
	if err != nil {
		return nil, nil, fmt.Errorf("get reader: %w", err)
	}
	defer reader.Close()

	// 1. Fetch recent pages
	var pages []SearchResultItem
	pageQuery := bluge.NewTermQuery("page").SetField("doc_type")
	pageReq := bluge.NewTopNSearch(pageLimit*4, pageQuery).SortBy([]string{"-crawled_at"})
	dmi, err := reader.Search(ctx, pageReq)
	if err == nil {
		match, err := dmi.Next()
		for err == nil && match != nil {
			item := SearchResultItem{Score: match.Score}
			var bodyText, descText string
			_ = match.VisitStoredFields(func(field string, value []byte) bool {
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
			item.Snippet = generateSnippet(bodyText, descText, "")
			pages = append(pages, item)
			match, err = dmi.Next()
		}
	}

	// 2. Fetch recent images
	var images []ImageSearchResultItem
	imageQuery := bluge.NewTermQuery("image").SetField("doc_type")
	imageReq := bluge.NewTopNSearch(imageLimit*4, imageQuery).SortBy([]string{"-crawled_at"})
	dmiImg, err := reader.Search(ctx, imageReq)
	if err == nil {
		match, err := dmiImg.Next()
		for err == nil && match != nil {
			item := ImageSearchResultItem{Score: match.Score}
			_ = match.VisitStoredFields(func(field string, value []byte) bool {
				switch field {
				case "image_url":
					item.ImageURL = string(value)
				case "page_url":
					item.PageURL = string(value)
				case "page_title":
					item.PageTitle = string(value)
				case "domain":
					item.Domain = string(value)
				case "alt":
					item.Alt = string(value)
				case "title":
					item.Title = string(value)
				case "caption":
					item.Caption = string(value)
				case "width":
					if w, err := bluge.DecodeNumericFloat64(value); err == nil {
						item.Width = int(w)
					}
				case "height":
					if h, err := bluge.DecodeNumericFloat64(value); err == nil {
						item.Height = int(h)
					}
				case "crawled_at":
					if t, err := bluge.DecodeDateTime(value); err == nil {
						item.CrawledAt = t
					}
				}
				return true
			})
			images = append(images, item)
			match, err = dmiImg.Next()
		}
	}

	sort.Slice(pages, func(i, j int) bool {
		return pages[i].CrawledAt.After(pages[j].CrawledAt)
	})
	if len(pages) > pageLimit {
		pages = pages[:pageLimit]
	}

	sort.Slice(images, func(i, j int) bool {
		return images[i].CrawledAt.After(images[j].CrawledAt)
	})
	if len(images) > imageLimit {
		images = images[:imageLimit]
	}

	return pages, images, nil
}

// DeleteByDomain removes all indexed pages and images associated with a domain or its subdomains
func (idx *Indexer) DeleteByDomain(ctx context.Context, domain string) (int, error) {
	domain = strings.TrimSpace(strings.ToLower(domain))
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimPrefix(domain, "https://")
	if slashIdx := strings.Index(domain, "/"); slashIdx != -1 {
		domain = domain[:slashIdx]
	}
	if colonIdx := strings.Index(domain, ":"); colonIdx != -1 {
		domain = domain[:colonIdx]
	}
	domain = strings.TrimPrefix(domain, "*.")
	domain = strings.TrimPrefix(domain, ".")
	if domain == "" {
		return 0, nil
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()

	reader, err := idx.writer.Reader()
	if err != nil {
		return 0, fmt.Errorf("get index reader: %w", err)
	}
	defer reader.Close()

	// Query all documents to find matches
	req := bluge.NewTopNSearch(50000, bluge.NewMatchAllQuery())
	dmi, err := reader.Search(ctx, req)
	if err != nil {
		return 0, fmt.Errorf("search index: %w", err)
	}

	var toDelete []bluge.Identifier
	match, err := dmi.Next()
	for err == nil && match != nil {
		var docDomain string
		var docID string

		_ = match.VisitStoredFields(func(field string, value []byte) bool {
			if field == "_id" {
				docID = string(value)
			} else if field == "domain" {
				docDomain = strings.ToLower(string(value))
			}
			return true
		})

		if docID != "" && (docDomain == domain || strings.HasSuffix(docDomain, "."+domain)) {
			toDelete = append(toDelete, bluge.Identifier(docID))
		}

		match, err = dmi.Next()
	}

	if len(toDelete) == 0 {
		return 0, nil
	}

	batch := bluge.NewBatch()
	for _, id := range toDelete {
		batch.Delete(id)
	}

	if err := idx.writer.Batch(batch); err != nil {
		return 0, fmt.Errorf("batch delete: %w", err)
	}

	return len(toDelete), nil
}

func buildPageMatchQuery(q string) *bluge.BooleanQuery {
	matchQ := bluge.NewBooleanQuery().
		AddShould(bluge.NewMatchQuery(q).SetField("title").SetBoost(2.5)).
		AddShould(bluge.NewMatchQuery(q).SetField("description").SetBoost(1.5)).
		AddShould(bluge.NewMatchQuery(q).SetField("body")).
		AddShould(bluge.NewMatchQuery(q).SetField("split_text").SetBoost(0.8))

	if splitQ := splitIdentifiers(q); splitQ != "" && splitQ != q {
		matchQ.
			AddShould(bluge.NewMatchQuery(splitQ).SetField("title").SetBoost(1.8)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("description").SetBoost(1.1)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("body").SetBoost(0.7)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("split_text").SetBoost(0.6))
	}
	return matchQ
}

func buildImageMatchQuery(q string) *bluge.BooleanQuery {
	matchQ := bluge.NewBooleanQuery().
		AddShould(bluge.NewMatchQuery(q).SetField("alt").SetBoost(3.0)).
		AddShould(bluge.NewMatchQuery(q).SetField("title").SetBoost(2.0)).
		AddShould(bluge.NewMatchQuery(q).SetField("caption").SetBoost(1.5)).
		AddShould(bluge.NewMatchQuery(q).SetField("page_title").SetBoost(1.0)).
		AddShould(bluge.NewMatchQuery(q).SetField("split_text").SetBoost(0.8))

	if splitQ := splitIdentifiers(q); splitQ != "" && splitQ != q {
		matchQ.
			AddShould(bluge.NewMatchQuery(splitQ).SetField("alt").SetBoost(2.0)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("title").SetBoost(1.4)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("caption").SetBoost(1.0)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("page_title").SetBoost(0.7)).
			AddShould(bluge.NewMatchQuery(splitQ).SetField("split_text").SetBoost(0.6))
	}
	return matchQ
}

// splitIdentifiers splits CamelCase, PascalCase, acronym, digit, snake_case, and kebab-case boundaries into space-separated tokens.
func splitIdentifiers(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i, r := range runes {
		if r == '_' || r == '-' {
			b.WriteByte(' ')
			continue
		}
		if i > 0 {
			prev := runes[i-1]
			if prev != '_' && prev != '-' && !unicode.IsSpace(prev) {
				if (unicode.IsLower(prev) && unicode.IsUpper(r)) ||
					(unicode.IsDigit(prev) && unicode.IsLetter(r)) ||
					(unicode.IsLetter(prev) && unicode.IsDigit(r)) ||
					(unicode.IsUpper(prev) && unicode.IsUpper(r) && i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
					b.WriteByte(' ')
				}
			}
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
