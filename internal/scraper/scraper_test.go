package scraper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRecommendedHTML_FromHAR(t *testing.T) {
	harPath := filepath.Join("..", "..", "steam-tracker.com.har")
	raw, err := os.ReadFile(harPath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("steam-tracker.com.har not present; skipping HAR integration test")
		}
		t.Fatalf("read har: %v", err)
	}

	var har struct {
		Log struct {
			Entries []struct {
				Request struct {
					URL string `json:"url"`
				} `json:"request"`
				Response struct {
					Content struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	if err := json.Unmarshal(raw, &har); err != nil {
		t.Fatalf("unmarshal har: %v", err)
	}

	var htmlText string
	for _, e := range har.Log.Entries {
		if strings.Contains(e.Request.URL, "/apps/at-risk") {
			htmlText = e.Response.Content.Text
			break
		}
	}
	if htmlText == "" {
		t.Fatal("failed to locate /apps/at-risk HTML in HAR")
	}

	games, err := ParseRecommendedHTML(strings.NewReader(htmlText))
	if err != nil {
		t.Fatalf("ParseRecommendedHTML failed: %v", err)
	}

	if len(games) != 321 {
		t.Fatalf("expected 321 recommended games from HAR, got %d", len(games))
	}

	byID := make(map[string]Game, len(games))
	for _, g := range games {
		if g.ItemType != ItemTypeRecommended {
			t.Errorf("unexpected item type %q for app %s", g.ItemType, g.AppID)
		}
		if g.AppID == "" || g.Name == "" {
			t.Errorf("missing AppID or Name in parsed game: %+v", g)
		}
		wantStore := "https://store.steampowered.com/app/" + g.AppID
		if g.StoreURL != wantStore {
			t.Errorf("app %s: StoreURL = %q, want %q", g.AppID, g.StoreURL, wantStore)
		}
		byID[g.AppID] = g
	}

	// Known Recommended app from HAR
	nba, ok := byID["4356430"]
	if !ok {
		t.Fatal("expected Recommended app 4356430 (NBA 2K27) to be present")
	}
	if nba.Name != "NBA 2K27" {
		t.Errorf("app 4356430 name = %q, want NBA 2K27", nba.Name)
	}
	if nba.Estimate != "December 31, 2028" {
		t.Errorf("app 4356430 estimate = %q, want December 31, 2028", nba.Estimate)
	}

	// Known Not recommended (data-itemtype='1') and Informational (data-itemtype='2') must be excluded
	if _, found := byID["5324480"]; found {
		t.Error("Not recommended app 5324480 should have been filtered out")
	}
	if _, found := byID["4266320"]; found {
		t.Error("Informational app 4266320 should have been filtered out")
	}
}

func TestParseRecommendedHTML_ErrorsOnInvalidOrBlockedPage(t *testing.T) {
	cases := []struct {
		name string
		html string
	}{
		{
			name: "cloudflare challenge page",
			html: "<html><body><h1>Just a moment...</h1></body></html>",
		},
		{
			name: "empty table",
			html: "<html><body><table id='delisted-apps'><tbody></tbody></table></body></html>",
		},
		{
			name: "only non-recommended rows",
			html: `<html><body><table id='delisted-apps'><tbody>
				<tr data-appid='100' data-itemtype='1'><td>100</td><td>Foo</td><td>Bar</td></tr>
				<tr data-appid='200' data-itemtype='2'><td>200</td><td>Baz</td><td>Qux</td></tr>
			</tbody></table></body></html>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseRecommendedHTML(strings.NewReader(tc.html)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
