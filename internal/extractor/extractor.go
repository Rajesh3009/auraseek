package extractor

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type PageContent struct {
	URL         string
	Title       string
	Description string
	Body        string
	Links       []string
	LooksLikeSPA bool
}

var skippedTags = map[string]bool{
	"script":   true,
	"style":    true,
	"svg":      true,
	"noscript": true,
	"iframe":   true,
	"nav":      true,
	"footer":   true,
	"header":   true,
}

// Extract parses raw HTML, extracts title, meta description, clean text, and internal links.
func Extract(rawHTML string, base *url.URL) (*PageContent, error) {
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return nil, err
	}

	content := &PageContent{
		URL: base.String(),
	}

	var titleBuilder strings.Builder
	var bodyBuilder strings.Builder
	linkSet := make(map[string]bool)

	inTitle := false

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if skippedTags[tag] {
				return // Skip children of boilerplate tags
			}

			if tag == "title" {
				inTitle = true
			}

			// Extract meta description
			if tag == "meta" {
				var name, prop, metaContent string
				for _, attr := range n.Attr {
					switch strings.ToLower(attr.Key) {
					case "name":
						name = strings.ToLower(attr.Val)
					case "property":
						prop = strings.ToLower(attr.Val)
					case "content":
						metaContent = attr.Val
					}
				}
				if (name == "description" || prop == "og:description") && content.Description == "" {
					content.Description = strings.TrimSpace(metaContent)
				}
			}

			// Extract links
			if tag == "a" {
				for _, attr := range n.Attr {
					if strings.ToLower(attr.Key) == "href" {
						link := resolveLink(attr.Val, base)
						if link != "" && !linkSet[link] {
							linkSet[link] = true
							content.Links = append(content.Links, link)
						}
					}
				}
			}
		}

		if n.Type == html.TextNode {
			text := strings.TrimSpace(n.Data)
			if text != "" {
				if inTitle {
					titleBuilder.WriteString(text)
					titleBuilder.WriteString(" ")
				} else {
					bodyBuilder.WriteString(text)
					bodyBuilder.WriteString(" ")
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}

		if n.Type == html.ElementNode && strings.ToLower(n.Data) == "title" {
			inTitle = false
		}
	}

	walk(doc)

	content.Title = strings.TrimSpace(titleBuilder.String())
	content.Body = strings.Join(strings.Fields(bodyBuilder.String()), " ")

	// Fallback title to URL if empty
	if content.Title == "" {
		content.Title = base.String()
	}

	// Heuristic to detect if static fetch returned an empty SPA shell
	lowerHTML := strings.ToLower(rawHTML)
	hasSPAShell := strings.Contains(lowerHTML, `id="root"`) ||
		strings.Contains(lowerHTML, `id="app"`) ||
		strings.Contains(lowerHTML, `id="__next"`) ||
		strings.Contains(lowerHTML, `__svelte`)
	if len(content.Body) < 120 && hasSPAShell {
		content.LooksLikeSPA = true
	}

	return content, nil
}

// resolveLink normalizes relative URLs to absolute URLs and ensures they match the base host.
func resolveLink(href string, base *url.URL) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "javascript:") || strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "tel:") {
		return ""
	}

	parsed, err := base.Parse(href)
	if err != nil {
		return ""
	}

	// Remove fragment (#section)
	parsed.Fragment = ""

	// Require HTTP or HTTPS
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}

	// Internal link check: must match host
	if !strings.EqualFold(parsed.Hostname(), base.Hostname()) {
		return ""
	}

	// Clean trailing slash if path is not root
	if len(parsed.Path) > 1 && strings.HasSuffix(parsed.Path, "/") {
		parsed.Path = strings.TrimSuffix(parsed.Path, "/")
	}

	return parsed.String()
}
