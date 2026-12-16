package readme

import (
	"strings"
	"testing"
	"time"

	"github.com/Epithalamium/steam-delisted-alert/internal/scraper"
	"github.com/Epithalamium/steam-delisted-alert/internal/store"
)

func TestRender_WithGamesAndEscaping(t *testing.T) {
	snap := store.NewAppsSnapshot{
		UpdatedAt:  time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC),
		IsInitial:  false,
		Count:      1,
		TotalKnown: 322,
		Games: []scraper.Game{
			{
				AppID:       "4356430",
				Name:        "NBA 2K27 | Deluxe [Edition]",
				Description: "Online services end | soon",
				StoreURL:    "https://store.steampowered.com/app/4356430",
				SteamDBURL:  "https://steamdb.info/app/4356430/",
				SourceURL:   "https://example.com/source",
				Released:    "09/2026",
				Posted:      "09/2026",
				Estimate:    "December 31, 2028",
				Diff:        "-746 days",
			},
		},
	}

	out := string(Render(snap))
	if !strings.Contains(out, "| Game | AppID | Description | Estimate |") {
		t.Errorf("unexpected table header:\n%s", out)
	}
	if !strings.Contains(out, `[NBA 2K27 \| Deluxe \[Edition\]](https://store.steampowered.com/app/4356430)`) {
		t.Errorf("expected escaped Steam store link in README, got:\n%s", out)
	}
	if !strings.Contains(out, `Online services end \| soon ([Source](https://example.com/source))`) {
		t.Errorf("expected escaped description with source link in README, got:\n%s", out)
	}
	if strings.Contains(out, "Released") || strings.Contains(out, "Posted") || strings.Contains(out, "| Diff |") {
		t.Errorf("Released/Posted/Diff columns should not be present:\n%s", out)
	}
}

func TestRender_EmptyNewGames(t *testing.T) {
	snap := store.NewAppsSnapshot{
		UpdatedAt:  time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		IsInitial:  false,
		Count:      0,
		TotalKnown: 321,
		Games:      []scraper.Game{},
	}

	out := string(Render(snap))
	if !strings.Contains(out, "No newly added games in this check.") {
		t.Errorf("expected empty-state message in README, got:\n%s", out)
	}
}
