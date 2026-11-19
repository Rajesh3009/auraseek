package crawler

import (
	"context"
)

type FetchResult struct {
	URL         string
	StatusCode  int
	BodyHTML    string
	ContentType string
	IsDynamic   bool
}

type Fetcher interface {
	Fetch(ctx context.Context, targetURL string) (*FetchResult, error)
}
