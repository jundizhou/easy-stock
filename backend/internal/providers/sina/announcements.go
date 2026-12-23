package sina

import (
	"context"
	"fmt"
	htmlstd "html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"easy-stock/backend/internal/foundation"
	"golang.org/x/net/html"
)

const (
	sinaAnnouncementMaxRunes     = 8_000
	sinaAnnouncementMaxWorkers   = 4
	sinaAnnouncementMaxBodyBytes = 4 << 20
)

var sinaBulletinRowPattern = regexp.MustCompile(`(?is)(\d{4}-\d{2}-\d{2})\s*(?:&nbsp;|\s)*<a[^>]+href=['"]([^'"]*vCB_AllBulletinDetail\.php[^'"]+)['"][^>]*>(.*?)</a>`)

type sinaBulletinEntry struct {
	ID          string
	Title       string
	Normalized  string
	PublishedAt time.Time
	URL         string
}

// StockAnnouncementList loads recent corporate announcements for an A-share
// stock from Sina Finance's bulletin listing page.
func (c *Client) StockAnnouncementList(ctx context.Context, symbol string) ([]foundation.MarketResearchItem, error) {
	code, canonical, ok := sinaAShareCode(symbol)
	if !ok {
		return nil, fmt.Errorf("sina announcements only support A-share stocks")
	}
	entries, listURL, err := c.fetchBulletinEntries(ctx, code)
	if err != nil {
		return nil, err
	}
	meta := foundation.SourceMeta{Source: "sina:announcement", SourceURL: listURL, FetchedAt: time.Now()}
	items := make([]foundation.MarketResearchItem, 0, len(entries))
	for _, entry := range entries {
		items = append(items, foundation.MarketResearchItem{
			Kind:        "announcement",
			ID:          fmt.Sprintf("sina:%s:%s", code, entry.ID),
			Symbol:      canonical,
			Title:       entry.Title,
			Category:    "公司公告",
			PublishedAt: entry.PublishedAt,
			URL:         entry.URL,
			Meta:        meta,
		})
	}
	return items, nil
}

// StockAnnouncementContent fetches and extracts the text body of a single Sina
// corporate bulletin detail page.
func (c *Client) StockAnnouncementContent(ctx context.Context, symbol, bulletinID string) (string, error) {
	code, _, ok := sinaAShareCode(symbol)
	if !ok {
		return "", fmt.Errorf("sina announcements only support A-share stocks")
	}
	id := strings.TrimSpace(bulletinID)
	if id == "" || len(id) > 40 {
		return "", fmt.Errorf("invalid sina bulletin id")
	}
	for _, ch := range id {
		if ch < '0' || ch > '9' {
			return "", fmt.Errorf("invalid sina bulletin id")
		}
	}
	base := strings.TrimRight(c.bulletinBaseURL, "/")
	if base == "" {
		base = "https://vip.stock.finance.sina.com.cn"
	}
	detailURL := fmt.Sprintf("%s/corp/view/vCB_AllBulletinDetail.php?stockid=%s&id=%s", base, url.QueryEscape(code), url.QueryEscape(id))
	doc, err := c.fetchBulletinHTML(ctx, detailURL)
	if err != nil {
		return "", err
	}
	text := extractSinaBulletinContent(doc)
	if text == "" {
		return "", fmt.Errorf("sina announcement body unavailable")
	}
	return trimRunes(text, sinaAnnouncementMaxRunes), nil
}

// MarketAnnouncementContent supports direct lookup for "sina:<code>:<id>" IDs.
func (c *Client) MarketAnnouncementContent(ctx context.Context, id string) (string, error) {
	parts := strings.Split(strings.TrimSpace(id), ":")
	if len(parts) != 3 || parts[0] != "sina" {
		return "", fmt.Errorf("unsupported sina announcement id")
	}
	return c.StockAnnouncementContent(ctx, parts[1], parts[2])
}

// FillStockAnnouncementBodies fetches Sina's bulletin listing once for symbol,
// matches the requested target indices by normalized title and publication date,
// and fills their Content concurrently with bounded concurrency.
func (c *Client) FillStockAnnouncementBodies(ctx context.Context, symbol string, items []foundation.MarketResearchItem, targetIndices []int) int {
	code, _, ok := sinaAShareCode(symbol)
	if !ok || len(items) == 0 || len(targetIndices) == 0 {
		return 0
	}
	entries, _, err := c.fetchBulletinEntries(ctx, code)
	if err != nil || len(entries) == 0 {
		return 0
	}
	type match struct {
		itemIndex int
		entry     sinaBulletinEntry
	}
	matches := make([]match, 0, len(targetIndices))
	seen := make(map[int]bool, len(targetIndices))
	for _, idx := range targetIndices {
		if idx < 0 || idx >= len(items) || seen[idx] {
			continue
		}
		seen[idx] = true
		if content := strings.TrimSpace(items[idx].Content); content != "" && content != strings.TrimSpace(items[idx].Title) {
			continue
		}
		if entry, found := matchSinaBulletinEntry(items[idx], entries); found {
			matches = append(matches, match{itemIndex: idx, entry: entry})
		}
	}
	if len(matches) == 0 {
		return 0
	}
	workers := make(chan struct{}, sinaAnnouncementMaxWorkers)
	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		fetched int
	)
	for _, m := range matches {
		wg.Add(1)
		go func(m match) {
			defer wg.Done()
			select {
			case workers <- struct{}{}:
				defer func() { <-workers }()
			case <-ctx.Done():
				return
			}
			body, err := c.StockAnnouncementContent(ctx, code, m.entry.ID)
			if err != nil || strings.TrimSpace(body) == "" {
				return
			}
			mu.Lock()
			items[m.itemIndex].Content = body
			if items[m.itemIndex].URL == "" {
				items[m.itemIndex].URL = m.entry.URL
			}
			if items[m.itemIndex].Meta.Source == "" {
				items[m.itemIndex].Meta.Source = "sina:announcement"
			} else if !strings.Contains(items[m.itemIndex].Meta.Source, "sina") {
				items[m.itemIndex].Meta.FallbackReason = "公告正文由新浪财经公告通道补齐"
			}
			fetched++
			mu.Unlock()
		}(m)
	}
	wg.Wait()
	return fetched
}

func (c *Client) fetchBulletinEntries(ctx context.Context, code string) ([]sinaBulletinEntry, string, error) {
	base := strings.TrimRight(c.bulletinBaseURL, "/")
	if base == "" {
		base = "https://vip.stock.finance.sina.com.cn"
	}
	listURL := fmt.Sprintf("%s/corp/go.php/vCB_AllBulletin/stockid/%s.phtml", base, url.PathEscape(code))
	doc, err := c.fetchBulletinHTML(ctx, listURL)
	if err != nil {
		return nil, listURL, err
	}
	matches := sinaBulletinRowPattern.FindAllStringSubmatch(doc, 60)
	entries := make([]sinaBulletinEntry, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, m := range matches {
		dateStr, href, rawTitle := strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), strings.TrimSpace(m[3])
		parsedHref, err := url.Parse(htmlstd.UnescapeString(href))
		if err != nil {
			continue
		}
		bulletinID := strings.TrimSpace(parsedHref.Query().Get("id"))
		if bulletinID == "" || seen[bulletinID] {
			continue
		}
		seen[bulletinID] = true
		title := strings.Join(strings.Fields(htmlstd.UnescapeString(stripInlineTags(rawTitle))), " ")
		if title == "" {
			continue
		}
		publishedAt, _ := time.ParseInLocation("2006-01-02", dateStr, foundation.AStockLocation)
		fullURL := href
		if !strings.HasPrefix(fullURL, "http://") && !strings.HasPrefix(fullURL, "https://") {
			fullURL = base + "/" + strings.TrimLeft(fullURL, "/")
		}
		entries = append(entries, sinaBulletinEntry{
			ID:          bulletinID,
			Title:       title,
			Normalized:  normalizeAnnouncementTitle(title),
			PublishedAt: publishedAt,
			URL:         fullURL,
		})
	}
	return entries, listURL, nil
}

func (c *Client) fetchBulletinHTML(ctx context.Context, targetURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	req.Header.Set("Referer", "https://vip.stock.finance.sina.com.cn/")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("sina bulletin status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, sinaAnnouncementMaxBodyBytes))
	if err != nil {
		return "", err
	}
	return decodeSinaBody(raw, resp.Header.Get("Content-Type")), nil
}

func sinaAShareCode(symbol string) (string, string, bool) {
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return "", "", false
	}
	if normalized.Market == "HK" || foundation.IsListedFundCandidate(normalized.Canonical) {
		return "", "", false
	}
	if len(normalized.RawCode) != 6 {
		return "", "", false
	}
	return normalized.RawCode, normalized.Canonical, true
}

func stripInlineTags(input string) string {
	var b strings.Builder
	inTag := false
	for _, r := range input {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeAnnouncementTitle(title string) string {
	text := strings.TrimSpace(title)
	if idx := strings.IndexAny(text, ":："); idx >= 0 && idx < len(text)-1 {
		prefixRunes := len([]rune(text[:idx]))
		if prefixRunes > 0 && prefixRunes <= 12 {
			text = strings.TrimSpace(text[idx+len(string([]rune(text[idx:])[0])):])
		}
	}
	for _, corpSuffix := range []string{"股份有限公司", "有限责任公司", "有限公司"} {
		if idx := strings.Index(text, corpSuffix); idx > 0 && idx < 60 {
			rest := strings.TrimSpace(text[idx+len(corpSuffix):])
			if len([]rune(rest)) >= 4 {
				text = rest
				break
			}
		}
	}
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func matchSinaBulletinEntry(item foundation.MarketResearchItem, entries []sinaBulletinEntry) (sinaBulletinEntry, bool) {
	target := normalizeAnnouncementTitle(item.Title)
	if target == "" {
		return sinaBulletinEntry{}, false
	}
	bestScore := 0
	var best sinaBulletinEntry
	for _, entry := range entries {
		if entry.Normalized == "" {
			continue
		}
		if !item.PublishedAt.IsZero() && !entry.PublishedAt.IsZero() {
			diff := item.PublishedAt.Sub(entry.PublishedAt)
			if diff < 0 {
				diff = -diff
			}
			if diff > 4*24*time.Hour {
				continue
			}
		}
		score := 0
		if entry.Normalized == target {
			score = 100
		} else {
			shorter, longer := entry.Normalized, target
			if len([]rune(shorter)) > len([]rune(longer)) {
				shorter, longer = target, entry.Normalized
			}
			if len([]rune(shorter)) >= 6 && strings.Contains(longer, shorter) {
				score = 80
			}
		}
		if score > bestScore {
			bestScore = score
			best = entry
		}
	}
	return best, bestScore > 0
}

// extractSinaBulletinContent walks the HTML DOM to collect all readable text
// inside <div id="content">, preserving block breaks while ignoring scripts.
func extractSinaBulletinContent(rawHTML string) string {
	root, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	var contentNode *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if contentNode != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "div" {
			for _, attr := range n.Attr {
				if attr.Key == "id" && attr.Val == "content" {
					contentNode = n
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if contentNode == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript":
				return
			case "br":
				b.WriteByte('\n')
				return
			}
		}
		if n.Type == html.TextNode {
			text := strings.TrimSpace(n.Data)
			if text != "" {
				b.WriteString(text)
				b.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "p", "div", "tr", "li", "h1", "h2", "h3", "h4":
				b.WriteByte('\n')
			}
		}
	}
	walk(contentNode)
	lines := make([]string, 0, 32)
	for _, line := range strings.Split(b.String(), "\n") {
		cleaned := strings.Join(strings.Fields(line), " ")
		if cleaned != "" {
			lines = append(lines, cleaned)
		}
	}
	return strings.Join(lines, "\n")
}

func trimRunes(text string, limit int) string {
	runes := []rune(strings.TrimSpace(text))
	if limit <= 0 || len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}
