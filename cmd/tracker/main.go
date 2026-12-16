package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Epithalamium/steam-delisted-alert/internal/readme"
	"github.com/Epithalamium/steam-delisted-alert/internal/scraper"
	"github.com/Epithalamium/steam-delisted-alert/internal/store"
)

func main() {
	var (
		targetURL = flag.String("url", scraper.DefaultURL, "Target URL to fetch at-risk games from")
		harFile   = flag.String("har", "", "Optional local HAR file path to parse instead of fetching over HTTP")
		htmlFile  = flag.String("html-file", "", "Optional local HTML file path to parse instead of fetching over HTTP")
		dataDir   = flag.String("data-dir", "data", "Directory for storing retention list and latest new apps JSON")
		readmeOut = flag.String("readme", "README.md", "Path to output README.md")
		timeout   = flag.Duration("timeout", 30*time.Second, "HTTP request timeout")
		retries   = flag.Int("retries", 3, "Maximum number of HTTP fetch attempts")
	)
	flag.Parse()

	if err := run(*targetURL, *harFile, *htmlFile, *dataDir, *readmeOut, *timeout, *retries); err != nil {
		log.Fatalf("ERROR: %v", err)
	}
}

func run(targetURL, harFile, htmlFile, dataDir, readmePath string, timeout time.Duration, retries int) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout*time.Duration(retries+1))
	defer cancel()

	var (
		games []scraper.Game
		err   error
	)

	switch {
	case harFile != "":
		log.Printf("Parsing Recommended games from HAR file: %s", harFile)
		games, err = parseFromHAR(harFile)
	case htmlFile != "":
		log.Printf("Parsing Recommended games from HTML file: %s", htmlFile)
		games, err = parseFromHTMLFile(htmlFile)
	default:
		log.Printf("Fetching Recommended games from: %s", targetURL)
		opts := scraper.DefaultFetchOptions()
		opts.URL = targetURL
		opts.Timeout = timeout
		opts.MaxRetries = retries
		games, err = scraper.FetchAndParse(ctx, opts)
	}
	if err != nil {
		return fmt.Errorf("fetch/parse failed (no files were modified): %w", err)
	}
	log.Printf("Parsed %d Recommended games", len(games))

	retentionPath := filepath.Join(dataDir, "known_apps.json")
	newAppsPath := filepath.Join(dataDir, "new_apps.json")

	existing, existed, err := store.LoadRetentionList(retentionPath)
	if err != nil {
		return fmt.Errorf("load retention list failed (no files were modified): %w", err)
	}

	now := time.Now().UTC()
	diff := store.DiffAndMerge(existing, existed, games, now)
	log.Printf("Diff complete: new=%d, total_known=%d (previous=%d, initial=%v)",
		diff.NewSnapshot.Count,
		diff.UpdatedRetention.Total,
		diff.PreviousTotal,
		diff.NewSnapshot.IsInitial,
	)

	readmeContent := readme.Render(diff.NewSnapshot)

	if err := store.SaveAndVerify(retentionPath, newAppsPath, readmePath, diff, readmeContent, nil); err != nil {
		return fmt.Errorf("save failed: %w", err)
	}

	log.Printf("Successfully updated %s, %s, and %s", retentionPath, newAppsPath, readmePath)
	return nil
}

func parseFromHTMLFile(path string) ([]scraper.Game, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open html file: %w", err)
	}
	defer f.Close()
	return scraper.ParseRecommendedHTML(f)
}

type harDocument struct {
	Log struct {
		Entries []struct {
			Request struct {
				URL string `json:"url"`
			} `json:"request"`
			Response struct {
				Content struct {
					MimeType string `json:"mimeType"`
					Text     string `json:"text"`
				} `json:"content"`
			} `json:"response"`
		} `json:"entries"`
	} `json:"log"`
}

func parseFromHAR(path string) ([]scraper.Game, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read har file: %w", err)
	}
	var doc harDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("unmarshal har: %w", err)
	}

	for _, entry := range doc.Log.Entries {
		if strings.Contains(entry.Request.URL, "/apps/at-risk") && entry.Response.Content.Text != "" {
			return scraper.ParseRecommendedHTML(strings.NewReader(entry.Response.Content.Text))
		}
	}
	return nil, errors.New("no /apps/at-risk HTML response found in HAR file")
}
