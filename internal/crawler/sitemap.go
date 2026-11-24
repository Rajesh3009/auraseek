package crawler

import (
	"bufio"
	"context"
	"encoding/xml"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type sitemapURL struct {
	Loc string `xml:"loc"`
}

type urlSet struct {
	XMLName xml.Name     `xml:"urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapIndexEntry struct {
	Loc string `xml:"loc"`
}

type sitemapIndex struct {
	XMLName  xml.Name            `xml:"sitemapindex"`
	Sitemaps []sitemapIndexEntry `xml:"sitemap"`
}

// DiscoverSitemapURLs locates and parses sitemap.xml for targetBaseURL.
// It checks robots.txt first for Sitemap: directives, then falls back to /sitemap.xml and /sitemap_index.xml.
func DiscoverSitemapURLs(ctx context.Context, targetBaseURL string, maxURLs int) ([]string, error) {
	if maxURLs <= 0 {
		maxURLs = 500
	}

	parsed, err := url.Parse(targetBaseURL)
	if err != nil || parsed.Host == "" {
		return nil, err
	}

	origin := parsed.Scheme + "://" + parsed.Host
	client := &http.Client{Timeout: 8 * time.Second}

	var candidateSitemaps []string

	// 1. Check robots.txt for Sitemap: directives
	robotsURL := origin + "/robots.txt"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL, nil)
	if err == nil {
		req.Header.Set("User-Agent", "GoSearchCrawler/1.0 (+http://localhost:8080)")
		if resp, err := client.Do(req); err == nil && resp.StatusCode == http.StatusOK {
			scanner := bufio.NewScanner(resp.Body)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if strings.HasPrefix(strings.ToLower(line), "sitemap:") {
					parts := strings.SplitN(line, ":", 2)
					if len(parts) == 2 {
						smURL := strings.TrimSpace(parts[1])
						if smURL != "" {
							candidateSitemaps = append(candidateSitemaps, smURL)
						}
					}
				}
			}
			_ = resp.Body.Close()
		}
	}

	// 2. Add common default sitemap URLs if none discovered in robots.txt
	if len(candidateSitemaps) == 0 {
		candidateSitemaps = append(candidateSitemaps, origin+"/sitemap.xml", origin+"/sitemap_index.xml")
	}

	var results []string
	seen := make(map[string]bool)

	for _, smURL := range candidateSitemaps {
		if len(results) >= maxURLs {
			break
		}
		urls, err := parseSitemapRecursive(ctx, client, smURL, origin, maxURLs-len(results), 0)
		if err != nil {
			continue
		}
		for _, u := range urls {
			if !seen[u] {
				seen[u] = true
				results = append(results, u)
				if len(results) >= maxURLs {
					break
				}
			}
		}
		if len(results) > 0 {
			break
		}
	}

	log.Printf("[sitemap] Discovered %d URLs from sitemap for %s", len(results), origin)
	return results, nil
}

func parseSitemapRecursive(ctx context.Context, client *http.Client, sitemapURL, origin string, limit, depth int) ([]string, error) {
	if depth > 2 || limit <= 0 {
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sitemapURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "GoSearchCrawler/1.0 (+http://localhost:8080)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024)) // 5 MB max
	if err != nil {
		return nil, err
	}

	// Try unmarshaling as sitemapindex first
	var sIndex sitemapIndex
	if err := xml.Unmarshal(body, &sIndex); err == nil && len(sIndex.Sitemaps) > 0 {
		var collected []string
		for _, child := range sIndex.Sitemaps {
			if len(collected) >= limit {
				break
			}
			childLoc := strings.TrimSpace(child.Loc)
			if childLoc != "" {
				childURLs, _ := parseSitemapRecursive(ctx, client, childLoc, origin, limit-len(collected), depth+1)
				collected = append(collected, childURLs...)
			}
		}
		return collected, nil
	}

	// Try unmarshaling as regular urlset
	var uSet urlSet
	if err := xml.Unmarshal(body, &uSet); err == nil && len(uSet.URLs) > 0 {
		var collected []string
		for _, entry := range uSet.URLs {
			loc := strings.TrimSpace(entry.Loc)
			if loc != "" && (strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://")) {
				collected = append(collected, loc)
				if len(collected) >= limit {
					break
				}
			}
		}
		return collected, nil
	}

	return nil, nil
}
