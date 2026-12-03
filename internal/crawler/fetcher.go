package crawler

import (
	"context"
)

type FetchResult struct {
	URL             string
	StatusCode      int
	BodyHTML        string
	ContentType     string
	IsDynamic       bool
	BytesDownloaded int64
	NotModified     bool
	ETag            string
	LastModified    string
}

type Fetcher interface {
	Fetch(ctx context.Context, targetURL string) (*FetchResult, error)
}
