package crawler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type StaticFetcher struct {
	client    *http.Client
	userAgent string
}

func NewStaticFetcher(timeout time.Duration, userAgent string) *StaticFetcher {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if userAgent == "" {
		userAgent = "GoSearchEngine/1.0 (+https://github.com/example/auraseek)"
	}

	return &StaticFetcher{
		client: &http.Client{
			Timeout: timeout,
		},
		userAgent: userAgent,
	}
}

func (f *StaticFetcher) Fetch(ctx context.Context, targetURL string) (*FetchResult, error) {
	return f.FetchWithUserAgent(ctx, targetURL, "")
}

func (f *StaticFetcher) FetchWithUserAgent(ctx context.Context, targetURL, customUA string) (*FetchResult, error) {
	return f.FetchConditional(ctx, targetURL, customUA, "", "")
}

func (f *StaticFetcher) FetchConditional(ctx context.Context, targetURL, customUA, etag, lastModified string) (*FetchResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	ua := f.userAgent
	if customUA != "" {
		ua = customUA
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		req.Header.Set("If-Modified-Since", lastModified)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return &FetchResult{
			URL:         resp.Request.URL.String(),
			StatusCode:  http.StatusNotModified,
			NotModified: true,
		}, nil
	}

	contentType := resp.Header.Get("Content-Type")
	// Verify content type is HTML-like
	if !strings.Contains(strings.ToLower(contentType), "text/html") &&
		!strings.Contains(strings.ToLower(contentType), "xhtml") &&
		contentType != "" {
		return nil, fmt.Errorf("skipping non-html content type: %s", contentType)
	}

	// Limit read to 5 MB
	limitReader := io.LimitReader(resp.Body, 5*1024*1024)
	bodyBytes, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	bytesRead := int64(len(bodyBytes))
	// Add approximate response header size
	for k, vv := range resp.Header {
		bytesRead += int64(len(k) + 2)
		for _, v := range vv {
			bytesRead += int64(len(v) + 2)
		}
	}

	finalURL := resp.Request.URL.String()

	return &FetchResult{
		URL:             finalURL,
		StatusCode:      resp.StatusCode,
		BodyHTML:        string(bodyBytes),
		ContentType:     contentType,
		IsDynamic:       false,
		BytesDownloaded: bytesRead,
		ETag:            resp.Header.Get("ETag"),
		LastModified:    resp.Header.Get("Last-Modified"),
	}, nil
}
