package scraper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	DefaultURL = "https://steam-tracker.com/apps/at-risk"
	// ItemTypeRecommended corresponds to `value="0"` on `name="itemtype-filter"`
	// (the "Recommended" checkbox in steam-tracker.com's frontend filter).
	ItemTypeRecommended = "0"
)

// Game represents a single at-risk Steam app entry parsed from steam-tracker.com.
type Game struct {
	AppID        string `json:"appid"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	StoreURL     string `json:"store_url"`
	SteamDBURL   string `json:"steamdb_url"`
	TrackerURL   string `json:"tracker_url"`
	SourceURL    string `json:"source_url,omitempty"`
	ItemType     string `json:"item_type"`
	ReleaseState string `json:"release_state"`
	Released     string `json:"released,omitempty"`
	Posted       string `json:"posted,omitempty"`
	PostedSort   string `json:"posted_sort,omitempty"`
	Estimate     string `json:"estimate,omitempty"`
	Diff         string `json:"diff,omitempty"`
}

// FetchOptions configures HTTP fetching behavior.
type FetchOptions struct {
	URL        string
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
	UserAgent  string
}

// DefaultFetchOptions returns sensible defaults modeled after the HAR request.
func DefaultFetchOptions() FetchOptions {
	return FetchOptions{
		URL:        DefaultURL,
		Timeout:    30 * time.Second,
		MaxRetries: 3,
		RetryDelay: 3 * time.Second,
		UserAgent:  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.2 Safari/605.1.15",
	}
}

// FetchAndParse downloads the at-risk page with retries and parses only Recommended games.
func FetchAndParse(ctx context.Context, opts FetchOptions) ([]Game, error) {
	if opts.URL == "" {
		opts.URL = DefaultURL
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.MaxRetries <= 0 {
		opts.MaxRetries = 3
	}
	if opts.RetryDelay <= 0 {
		opts.RetryDelay = 3 * time.Second
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultFetchOptions().UserAgent
	}

	client := &http.Client{
		Timeout: opts.Timeout,
	}

	var lastErr error
	for attempt := 1; attempt <= opts.MaxRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		games, err := fetchOnce(ctx, client, opts)
		if err == nil {
			return games, nil
		}
		lastErr = err

		if attempt < opts.MaxRetries {
			backoff := opts.RetryDelay * time.Duration(attempt)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
	}

	return nil, fmt.Errorf("failed after %d attempts: %w", opts.MaxRetries, lastErr)
}

func fetchOnce(ctx context.Context, client *http.Client, opts FetchOptions) ([]Game, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, opts.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", opts.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,zh-TW;q=0.8")
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status: %d %s", resp.StatusCode, resp.Status)
	}

	return ParseRecommendedHTML(resp.Body)
}

// ParseRecommendedHTML parses the HTML document from steam-tracker.com/apps/at-risk
// and returns only entries matching data-itemtype="0" (Recommended).
func ParseRecommendedHTML(r io.Reader) ([]Game, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	table := findElementByID(doc, "table", "delisted-apps")
	if table == nil {
		return nil, errors.New("table#delisted-apps not found in HTML (page layout changed or blocked)")
	}

	tbody := findFirstChildTag(table, "tbody")
	if tbody == nil {
		tbody = table
	}

	var (
		totalRows int
		games     []Game
		seen      = make(map[string]struct{})
	)

	for tr := tbody.FirstChild; tr != nil; tr = tr.NextSibling {
		if tr.Type != html.ElementNode || tr.Data != "tr" {
			continue
		}

		appID := strings.TrimSpace(getAttr(tr, "data-appid"))
		if appID == "" {
			continue
		}
		totalRows++

		itemType := strings.TrimSpace(getAttr(tr, "data-itemtype"))
		if itemType != ItemTypeRecommended {
			continue
		}

		if _, dup := seen[appID]; dup {
			continue
		}

		game, ok := parseRow(tr, appID, itemType)
		if !ok {
			continue
		}

		seen[appID] = struct{}{}
		games = append(games, game)
	}

	if totalRows == 0 {
		return nil, errors.New("no app rows found in table#delisted-apps")
	}
	if len(games) == 0 {
		return nil, errors.New("no recommended (data-itemtype=0) games found in table#delisted-apps")
	}

	return games, nil
}

func parseRow(tr *html.Node, appID, itemType string) (Game, bool) {
	var tds []*html.Node
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "td" {
			tds = append(tds, c)
		}
	}
	if len(tds) < 3 {
		return Game{}, false
	}

	g := Game{
		AppID:        appID,
		ItemType:     itemType,
		ReleaseState: strings.TrimSpace(getAttr(tr, "data-releasestate")),
		StoreURL:     fmt.Sprintf("https://store.steampowered.com/app/%s", appID),
		SteamDBURL:   fmt.Sprintf("https://steamdb.info/app/%s/", appID),
		TrackerURL:   fmt.Sprintf("https://steam-tracker.com/app/%s/", appID),
	}

	// Column 0: AppID / SteamDB link
	if href := findFirstLinkHref(tds[0]); href != "" {
		g.SteamDBURL = href
	}

	// Column 1: Name / steam-tracker link
	g.Name = cleanText(extractText(tds[1]))
	if href := findFirstLinkHref(tds[1]); href != "" {
		g.TrackerURL = href
	}
	if g.Name == "" {
		g.Name = "App " + appID
	}

	// Column 2: Description + optional Source URL
	if title := cleanText(getAttr(tds[2], "title")); title != "" {
		g.Description = title
	} else {
		g.Description = cleanText(extractText(tds[2]))
	}
	g.SourceURL = findLinkByTitle(tds[2], "Source URL")

	// Column 3: Released
	if len(tds) > 3 {
		g.Released = cleanText(extractText(tds[3]))
	}
	// Column 4: Posted
	if len(tds) > 4 {
		g.Posted = cleanText(extractText(tds[4]))
		g.PostedSort = strings.TrimSpace(getAttr(tds[4], "data-sort"))
	}
	// Column 5: Estimate
	if len(tds) > 5 {
		g.Estimate = cleanText(extractText(tds[5]))
	}
	// Column 6: Diff
	if len(tds) > 6 {
		g.Diff = cleanText(extractText(tds[6]))
	}

	return g, true
}

func findElementByID(n *html.Node, tag, id string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag && getAttr(n, "id") == id {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElementByID(c, tag, id); found != nil {
			return found
		}
	}
	return nil
}

func findFirstChildTag(n *html.Node, tag string) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			return c
		}
	}
	return nil
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func findFirstLinkHref(n *html.Node) string {
	if n.Type == html.ElementNode && n.Data == "a" {
		return strings.TrimSpace(getAttr(n, "href"))
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if href := findFirstLinkHref(c); href != "" {
			return href
		}
	}
	return ""
}

func findLinkByTitle(n *html.Node, title string) string {
	if n.Type == html.ElementNode && n.Data == "a" && getAttr(n, "title") == title {
		return strings.TrimSpace(getAttr(n, "href"))
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if href := findLinkByTitle(c, title); href != "" {
			return href
		}
	}
	return ""
}

func extractText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func cleanText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
