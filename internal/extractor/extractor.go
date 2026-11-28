package extractor

import (
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

type ExtractedImage struct {
	ImageURL string `json:"image_url"`
	Alt      string `json:"alt"`
	Title    string `json:"title"`
	Caption  string `json:"caption"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

type PageContent struct {
	URL             string
	Title           string
	Description     string
	Body            string
	Links           []string
	OutboundDomains []string
	Images          []ExtractedImage
	LooksLikeSPA    bool
	Favicon         string
	OGImage         string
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

// Extract parses raw HTML, extracts title, meta description, clean text, internal links, and images.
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
	outboundDomainSet := make(map[string]bool)
	imageSet := make(map[string]bool)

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

			// Extract meta description and og:image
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
				if (name == "og:image" || prop == "og:image" || name == "twitter:image") && content.OGImage == "" {
					if imgURL := resolveLink(metaContent, base); imgURL != "" {
						content.OGImage = imgURL
					}
				}
			}

			// Extract favicon from <link rel="icon">
			if tag == "link" {
				var rel, href string
				for _, attr := range n.Attr {
					switch strings.ToLower(attr.Key) {
					case "rel":
						rel = strings.ToLower(attr.Val)
					case "href":
						href = attr.Val
					}
				}
				if (rel == "icon" || rel == "shortcut icon" || strings.Contains(rel, "icon")) && content.Favicon == "" {
					if favURL := resolveLink(href, base); favURL != "" {
						content.Favicon = favURL
					}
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
						} else {
							// Check if it's an outbound domain link
							if outDomain := extractOutboundDomain(attr.Val, base); outDomain != "" && !outboundDomainSet[outDomain] {
								outboundDomainSet[outDomain] = true
								content.OutboundDomains = append(content.OutboundDomains, outDomain)
							}
						}
					}
				}
			}

			// Extract images
			if tag == "img" {
				var src, alt, title, widthStr, heightStr string
				for _, attr := range n.Attr {
					switch strings.ToLower(attr.Key) {
					case "src", "data-src":
						if src == "" {
							src = strings.TrimSpace(attr.Val)
						}
					case "alt":
						alt = strings.TrimSpace(attr.Val)
					case "title":
						title = strings.TrimSpace(attr.Val)
					case "width":
						widthStr = strings.TrimSpace(attr.Val)
					case "height":
						heightStr = strings.TrimSpace(attr.Val)
					}
				}

				if src != "" && !strings.HasPrefix(src, "data:") {
					imgURL := resolveImageURL(src, base)
					width := parseDimension(widthStr)
					height := parseDimension(heightStr)

					// Filter out tiny icons and tracking pixels (< 32px)
					isTiny := (width > 0 && width < 32 && height > 0 && height < 32)
					lowerSrc := strings.ToLower(src)
					isTracker := strings.Contains(lowerSrc, "1x1") ||
						strings.Contains(lowerSrc, "pixel") ||
						strings.Contains(lowerSrc, "tracker") ||
						strings.Contains(lowerSrc, "badge")

					if imgURL != "" && !imageSet[imgURL] && !isTiny && !isTracker {
						imageSet[imgURL] = true
						caption := findParentCaption(n)

						content.Images = append(content.Images, ExtractedImage{
							ImageURL: imgURL,
							Alt:      alt,
							Title:    title,
							Caption:  caption,
							Width:    width,
							Height:   height,
						})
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

	// Determine Lead Image (og:image -> twitter:image -> first good content image)
	if content.OGImage == "" && len(content.Images) > 0 {
		for _, img := range content.Images {
			if img.Width >= 100 || img.Height >= 100 || (img.Width == 0 && img.Height == 0) {
				content.OGImage = img.ImageURL
				break
			}
		}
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

// resolveImageURL turns relative image paths into absolute URLs.
func resolveImageURL(src string, base *url.URL) string {
	src = strings.TrimSpace(src)
	if src == "" || strings.HasPrefix(src, "data:") || strings.HasPrefix(src, "javascript:") {
		return ""
	}

	parsed, err := base.Parse(src)
	if err != nil {
		return ""
	}

	parsed.Fragment = ""
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}

	return parsed.String()
}

func parseDimension(s string) int {
	s = strings.TrimSuffix(strings.ToLower(s), "px")
	val, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return val
}

// findParentCaption looks for <figcaption> inside a parent <figure> or adjacent caption text.
func findParentCaption(n *html.Node) string {
	curr := n.Parent
	for i := 0; i < 3 && curr != nil; i++ {
		if strings.ToLower(curr.Data) == "figure" {
			for c := curr.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && strings.ToLower(c.Data) == "figcaption" {
					return extractNodeText(c)
				}
			}
		}
		curr = curr.Parent
	}
	return ""
}

func extractNodeText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			sb.WriteString(node.Data)
			sb.WriteString(" ")
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(sb.String())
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

// extractOutboundDomain extracts normalized external hostname from cross-domain hyperlinks.
func extractOutboundDomain(href string, base *url.URL) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "javascript:") || strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "tel:") {
		return ""
	}

	parsed, err := base.Parse(href)
	if err != nil {
		return ""
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" || strings.EqualFold(host, base.Hostname()) || strings.Contains(host, "localhost") || strings.Contains(host, "127.0.0.1") {
		return ""
	}

	return host
}
