package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDiscoverSitemapURLs(t *testing.T) {
	mux := http.NewServeMux()

	// Child sitemap
	mux.HandleFunc("/sitemap-pages.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
	<url><loc>http://`+r.Host+`/blog/post-1</loc></url>
	<url><loc>http://`+r.Host+`/blog/post-2</loc></url>
</urlset>`)
	})

	// Index sitemap
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
	<sitemap><loc>http://`+r.Host+`/sitemap-pages.xml</loc></sitemap>
</sitemapindex>`)
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	urls, err := DiscoverSitemapURLs(ctx, ts.URL, 50)
	if err != nil {
		t.Fatalf("DiscoverSitemapURLs failed: %v", err)
	}

	if len(urls) != 2 {
		t.Fatalf("expected 2 discovered URLs, got %d: %v", len(urls), urls)
	}
	expected1 := ts.URL + "/blog/post-1"
	if urls[0] != expected1 {
		t.Fatalf("expected %s, got %s", expected1, urls[0])
	}
}
