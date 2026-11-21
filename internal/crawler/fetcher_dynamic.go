package crawler

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"
)

type DynamicFetcher struct {
	allocCtx    context.Context
	allocCancel context.CancelFunc
	timeout     time.Duration
	userAgent   string
}

func NewDynamicFetcher(timeout time.Duration, userAgent string) *DynamicFetcher {
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	if userAgent == "" {
		userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 GoSearchEngine/1.0"
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.UserAgent(userAgent),
	)

	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)

	return &DynamicFetcher{
		allocCtx:    allocCtx,
		allocCancel: allocCancel,
		timeout:     timeout,
		userAgent:   userAgent,
	}
}

func (f *DynamicFetcher) Close() {
	if f.allocCancel != nil {
		f.allocCancel()
	}
}

func (f *DynamicFetcher) Fetch(parentCtx context.Context, targetURL string) (*FetchResult, error) {
	// Create context for this specific page run
	ctx, cancel := chromedp.NewContext(f.allocCtx)
	defer cancel()

	// Apply timeout
	ctx, timeCancel := context.WithTimeout(ctx, f.timeout)
	defer timeCancel()

	err := chromedp.Do(ctx,
		chromedp.Navigate(targetURL),
		chromedp.WaitReady("body"),
		chromedp.Sleep(1200*time.Millisecond),
	)
	if err != nil {
		return nil, fmt.Errorf("chromedp navigation failed: %w", err)
	}

	finalURL, _ := chromedp.Run(ctx, chromedp.Location())
	htmlContent, err := chromedp.Run(ctx, chromedp.OuterHTML("html"))
	if err != nil {
		return nil, fmt.Errorf("chromedp outerHTML failed: %w", err)
	}

	if finalURL == "" {
		finalURL = targetURL
	}

	return &FetchResult{
		URL:             finalURL,
		StatusCode:      200,
		BodyHTML:        htmlContent,
		ContentType:     "text/html; charset=utf-8",
		IsDynamic:       true,
		BytesDownloaded: int64(len([]byte(htmlContent))),
	}, nil
}
