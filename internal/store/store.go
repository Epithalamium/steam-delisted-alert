package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Epithalamium/steam-delisted-alert/internal/scraper"
)

// KnownApp represents a previously seen Recommended at-risk game stored in the retention list.
type KnownApp struct {
	AppID       string    `json:"appid"`
	Name        string    `json:"name"`
	StoreURL    string    `json:"store_url"`
	FirstSeenAt time.Time `json:"first_seen_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// RetentionList stores all previously seen Recommended AppIDs so future runs
// only surface newly added games.
type RetentionList struct {
	UpdatedAt time.Time           `json:"updated_at"`
	Total     int                 `json:"total"`
	Apps      map[string]KnownApp `json:"apps"`
}

// NewAppsSnapshot stores only the newly discovered Recommended games from the latest run.
type NewAppsSnapshot struct {
	UpdatedAt  time.Time      `json:"updated_at"`
	IsInitial  bool           `json:"is_initial"`
	Count      int            `json:"count"`
	TotalKnown int            `json:"total_known"`
	Games      []scraper.Game `json:"games"`
}

// DiffResult holds the result of comparing newly scraped games against the retention list.
type DiffResult struct {
	UpdatedRetention RetentionList
	NewSnapshot      NewAppsSnapshot
	PreviousTotal    int
}

// LoadRetentionList loads the existing retention list from path.
// If the file does not exist, it returns an empty RetentionList and existed=false.
func LoadRetentionList(path string) (RetentionList, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return RetentionList{
				Apps: make(map[string]KnownApp),
			}, false, nil
		}
		return RetentionList{}, false, fmt.Errorf("read retention list %s: %w", path, err)
	}

	var list RetentionList
	if err := json.Unmarshal(data, &list); err != nil {
		return RetentionList{}, true, fmt.Errorf("parse retention list %s: %w", path, err)
	}
	if list.Apps == nil {
		list.Apps = make(map[string]KnownApp)
	}
	return list, true, nil
}

// DiffAndMerge compares fetched Recommended games against the existing retention list.
// It keeps ONLY newly added games in NewSnapshot.Games, while merging them into
// UpdatedRetention without ever removing previously retained AppIDs.
func DiffAndMerge(existing RetentionList, existed bool, fetched []scraper.Game, now time.Time) DiffResult {
	nowUTC := now.UTC()
	merged := make(map[string]KnownApp, len(existing.Apps)+len(fetched))
	for id, app := range existing.Apps {
		merged[id] = app
	}

	var newGames []scraper.Game
	for _, g := range fetched {
		if prev, ok := merged[g.AppID]; ok {
			prev.Name = g.Name
			prev.StoreURL = g.StoreURL
			prev.LastSeenAt = nowUTC
			merged[g.AppID] = prev
			continue
		}

		newGames = append(newGames, g)
		merged[g.AppID] = KnownApp{
			AppID:       g.AppID,
			Name:        g.Name,
			StoreURL:    g.StoreURL,
			FirstSeenAt: nowUTC,
			LastSeenAt:  nowUTC,
		}
	}

	// Sort newly added games with most recently posted first, then AppID descending.
	sort.Slice(newGames, func(i, j int) bool {
		if newGames[i].PostedSort != newGames[j].PostedSort {
			return newGames[i].PostedSort > newGames[j].PostedSort
		}
		return newGames[i].AppID > newGames[j].AppID
	})

	if newGames == nil {
		newGames = []scraper.Game{}
	}

	updated := RetentionList{
		UpdatedAt: nowUTC,
		Total:     len(merged),
		Apps:      merged,
	}

	snapshot := NewAppsSnapshot{
		UpdatedAt:  nowUTC,
		IsInitial:  !existed,
		Count:      len(newGames),
		TotalKnown: len(merged),
		Games:      newGames,
	}

	return DiffResult{
		UpdatedRetention: updated,
		NewSnapshot:      snapshot,
		PreviousTotal:    len(existing.Apps),
	}
}

type fileBackup struct {
	path    string
	existed bool
	data    []byte
	perm    os.FileMode
}

// Transaction snapshots target files before modification and restores them
// automatically if any write or post-write verification step fails.
type Transaction struct {
	backups []fileBackup
}

// BeginTransaction captures the exact pre-run state of every target file.
func BeginTransaction(paths ...string) (*Transaction, error) {
	tx := &Transaction{
		backups: make([]fileBackup, 0, len(paths)),
	}

	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				tx.backups = append(tx.backups, fileBackup{
					path:    p,
					existed: false,
					perm:    0o644,
				})
				continue
			}
			return nil, fmt.Errorf("stat %s for backup: %w", p, err)
		}

		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read %s for backup: %w", p, err)
		}
		tx.backups = append(tx.backups, fileBackup{
			path:    p,
			existed: true,
			data:    data,
			perm:    info.Mode().Perm(),
		})
	}

	return tx, nil
}

// WriteAtomic writes content to path using a temporary file in the same directory
// followed by fsync and atomic rename.
func (tx *Transaction) WriteAtomic(path string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()

	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(content); err != nil {
		cleanup()
		return fmt.Errorf("write temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file %s: %w", tmpPath, err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename %s -> %s: %w", tmpPath, path, err)
	}

	return nil
}

// Rollback restores all files tracked by this transaction to their exact pre-run state.
func (tx *Transaction) Rollback() error {
	var errs []error
	for _, b := range tx.backups {
		if !b.existed {
			if err := os.Remove(b.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove %s: %w", b.path, err))
			}
			continue
		}
		if err := tx.WriteAtomic(b.path, b.data, b.perm); err != nil {
			errs = append(errs, fmt.Errorf("restore %s: %w", b.path, err))
		}
	}
	return errors.Join(errs...)
}

// SaveAndVerify writes retention JSON, new apps JSON, and README atomically,
// verifies the written artifacts, and automatically rolls back all files on any error.
func SaveAndVerify(
	retentionPath string,
	newAppsPath string,
	readmePath string,
	result DiffResult,
	readmeContent []byte,
	extraVerify func() error,
) error {
	if result.UpdatedRetention.Total < result.PreviousTotal {
		return fmt.Errorf("safety check failed: retention list shrank from %d to %d", result.PreviousTotal, result.UpdatedRetention.Total)
	}
	if len(readmeContent) == 0 {
		return errors.New("safety check failed: rendered README is empty")
	}

	retentionBytes, err := json.MarshalIndent(result.UpdatedRetention, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal retention list: %w", err)
	}
	retentionBytes = append(retentionBytes, '\n')

	newAppsBytes, err := json.MarshalIndent(result.NewSnapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal new apps snapshot: %w", err)
	}
	newAppsBytes = append(newAppsBytes, '\n')

	tx, err := BeginTransaction(retentionPath, newAppsPath, readmePath)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	rollbackWith := func(cause error) error {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("%w (rollback also failed: %v)", cause, rbErr)
		}
		return fmt.Errorf("%w (rolled back all changes successfully)", cause)
	}

	if err := tx.WriteAtomic(retentionPath, retentionBytes, 0o644); err != nil {
		return rollbackWith(fmt.Errorf("write retention list: %w", err))
	}
	if err := tx.WriteAtomic(newAppsPath, newAppsBytes, 0o644); err != nil {
		return rollbackWith(fmt.Errorf("write new apps snapshot: %w", err))
	}
	if err := tx.WriteAtomic(readmePath, readmeContent, 0o644); err != nil {
		return rollbackWith(fmt.Errorf("write README: %w", err))
	}

	// Post-write verification: re-read and validate written files.
	if err := verifyWrittenFiles(retentionPath, newAppsPath, readmePath, result.PreviousTotal); err != nil {
		return rollbackWith(fmt.Errorf("post-write verification failed: %w", err))
	}
	if extraVerify != nil {
		if err := extraVerify(); err != nil {
			return rollbackWith(fmt.Errorf("verification hook failed: %w", err))
		}
	}

	return nil
}

func verifyWrittenFiles(retentionPath, newAppsPath, readmePath string, minTotal int) error {
	loaded, existed, err := LoadRetentionList(retentionPath)
	if err != nil {
		return fmt.Errorf("reload retention list: %w", err)
	}
	if !existed || len(loaded.Apps) < minTotal {
		return fmt.Errorf("reloaded retention list invalid: existed=%v len=%d min=%d", existed, len(loaded.Apps), minTotal)
	}

	newRaw, err := os.ReadFile(newAppsPath)
	if err != nil {
		return fmt.Errorf("reload new apps snapshot: %w", err)
	}
	var snap NewAppsSnapshot
	if err := json.Unmarshal(newRaw, &snap); err != nil {
		return fmt.Errorf("parse reloaded new apps snapshot: %w", err)
	}

	readmeRaw, err := os.ReadFile(readmePath)
	if err != nil {
		return fmt.Errorf("reload README: %w", err)
	}
	if len(readmeRaw) == 0 {
		return errors.New("reloaded README is empty")
	}

	return nil
}
