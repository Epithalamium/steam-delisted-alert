package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Epithalamium/steam-delisted-alert/internal/scraper"
)

func TestDiffAndMerge_IncrementalOnlyNew(t *testing.T) {
	t1 := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	initialFetched := []scraper.Game{
		{AppID: "100", Name: "Game A", StoreURL: "https://store.steampowered.com/app/100", PostedSort: "2026-12-10 00:00:00"},
		{AppID: "200", Name: "Game B", StoreURL: "https://store.steampowered.com/app/200", PostedSort: "2026-12-12 00:00:00"},
	}

	res1 := DiffAndMerge(RetentionList{Apps: map[string]KnownApp{}}, false, initialFetched, t1)
	if !res1.NewSnapshot.IsInitial {
		t.Fatal("expected IsInitial=true on first run")
	}
	if res1.NewSnapshot.Count != 2 || res1.UpdatedRetention.Total != 2 {
		t.Fatalf("unexpected first run counts: new=%d total=%d", res1.NewSnapshot.Count, res1.UpdatedRetention.Total)
	}
	// Sorted by PostedSort descending: 200 before 100
	if res1.NewSnapshot.Games[0].AppID != "200" {
		t.Errorf("expected newest posted app 200 first, got %s", res1.NewSnapshot.Games[0].AppID)
	}

	// Second run: 100 was delisted (no longer in fetched), 200 remains, 300 is newly added.
	t2 := t1.Add(7 * 24 * time.Hour)
	secondFetched := []scraper.Game{
		{AppID: "200", Name: "Game B", StoreURL: "https://store.steampowered.com/app/200", PostedSort: "2026-12-12 00:00:00"},
		{AppID: "300", Name: "Game C", StoreURL: "https://store.steampowered.com/app/300", PostedSort: "2026-12-18 00:00:00"},
	}

	res2 := DiffAndMerge(res1.UpdatedRetention, true, secondFetched, t2)
	if res2.NewSnapshot.IsInitial {
		t.Fatal("expected IsInitial=false on second run")
	}
	if res2.NewSnapshot.Count != 1 {
		t.Fatalf("expected exactly 1 newly added game, got %d", res2.NewSnapshot.Count)
	}
	if res2.NewSnapshot.Games[0].AppID != "300" {
		t.Fatalf("expected newly added game 300, got %s", res2.NewSnapshot.Games[0].AppID)
	}
	// Retention list must keep 100, 200, and 300 (never lose historical entries)
	if res2.UpdatedRetention.Total != 3 {
		t.Fatalf("expected retention list total 3, got %d", res2.UpdatedRetention.Total)
	}
	if _, ok := res2.UpdatedRetention.Apps["100"]; !ok {
		t.Error("retention list lost previously seen app 100")
	}
}

func TestSaveAndVerify_RollbackOnFailure(t *testing.T) {
	dir := t.TempDir()
	retentionPath := filepath.Join(dir, "data", "known_apps.json")
	newAppsPath := filepath.Join(dir, "data", "new_apps.json")
	readmePath := filepath.Join(dir, "README.md")

	t1 := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	initial := DiffAndMerge(
		RetentionList{Apps: map[string]KnownApp{}},
		false,
		[]scraper.Game{{AppID: "100", Name: "Baseline Game", StoreURL: "https://store.steampowered.com/app/100"}},
		t1,
	)
	initialReadme := []byte("# Baseline README\n")

	if err := SaveAndVerify(retentionPath, newAppsPath, readmePath, initial, initialReadme, nil); err != nil {
		t.Fatalf("initial SaveAndVerify failed: %v", err)
	}

	origRetention, _ := os.ReadFile(retentionPath)
	origNewApps, _ := os.ReadFile(newAppsPath)
	origReadme, _ := os.ReadFile(readmePath)

	// Attempt an update whose verification hook fails -> must roll back all three files!
	t2 := t1.Add(24 * time.Hour)
	update := DiffAndMerge(
		initial.UpdatedRetention,
		true,
		[]scraper.Game{
			{AppID: "100", Name: "Baseline Game", StoreURL: "https://store.steampowered.com/app/100"},
			{AppID: "999", Name: "Corrupted Run Game", StoreURL: "https://store.steampowered.com/app/999"},
		},
		t2,
	)
	updatedReadme := []byte("# Updated README that should be rolled back\n")

	err := SaveAndVerify(retentionPath, newAppsPath, readmePath, update, updatedReadme, func() error {
		return errors.New("simulated verification failure")
	})
	if err == nil {
		t.Fatal("expected SaveAndVerify to fail when verification hook returns error")
	}

	afterRetention, _ := os.ReadFile(retentionPath)
	afterNewApps, _ := os.ReadFile(newAppsPath)
	afterReadme, _ := os.ReadFile(readmePath)

	if !bytes.Equal(origRetention, afterRetention) {
		t.Error("known_apps.json was NOT rolled back to original contents")
	}
	if !bytes.Equal(origNewApps, afterNewApps) {
		t.Error("new_apps.json was NOT rolled back to original contents")
	}
	if !bytes.Equal(origReadme, afterReadme) {
		t.Error("README.md was NOT rolled back to original contents")
	}
}
