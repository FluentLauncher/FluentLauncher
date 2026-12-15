// Package store persists the launcher's settings, personal rules and file
// index. SQLite comes from MyGo's purego plugin, so the app stays cgo-free.
package store

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"fluentlauncher/internal/core/model"
)

// DB owns the launcher database. It is safe for concurrent use; the plugin
// serializes statements on the connection.
type DB struct {
	db   *sqlite.DB
	path string
}

// OpenDB opens (and creates) the database, applies the additive schema and
// keeps one consistent backup of an existing file before writes. If an existing
// database is corrupt and cannot be opened or initialized, it is quarantined
// aside and replaced with a fresh database so the launcher stays usable.
func OpenDB(ctx context.Context, path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	hadExisting := fileNonEmpty(path)
	store, err := openAndInit(ctx, path)
	if err != nil && hadExisting {
		slog.Warn("database open failed, quarantining corrupt database", "path", path, "err", err)
		quarantineCorruptDB(path)
		store, err = openAndInit(ctx, path)
		if err != nil {
			return nil, err
		}
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if hadExisting {
		store.backupOnce(ctx)
	}
	return store, nil
}

func openAndInit(ctx context.Context, path string) (*DB, error) {
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{BusyTimeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	store := &DB{db: db, path: path}
	if err := store.initialize(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func fileNonEmpty(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > 0
}

func quarantineCorruptDB(path string) {
	suffix := ".corrupt-" + time.Now().UTC().Format("20060102-150405")
	for _, ext := range []string{"", "-wal", "-shm"} {
		src := path + ext
		if _, err := os.Stat(src); err == nil {
			_ = os.Rename(src, src+suffix)
		}
	}
}

func (d *DB) backupOnce(ctx context.Context) {
	backup := d.path + ".bak-0.1.0"
	if _, err := os.Stat(backup); err == nil {
		return
	}
	tmp := backup + ".tmp"
	_ = os.Remove(tmp)
	if _, err := d.db.Execute(ctx, `VACUUM INTO ?`, tmp); err == nil {
		if err := replaceFile(tmp, backup); err == nil {
			return
		}
		_ = os.Remove(tmp)
	}
	_ = copyFileStream(d.path, backup)
}

func copyFileStream(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return replaceFile(tmp, dst)
}

func (d *DB) initialize(ctx context.Context) error {
	if _, err := d.db.Query(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		return err
	}
	_, _ = d.db.Execute(ctx, "PRAGMA synchronous = NORMAL")
	_, _ = d.db.Execute(ctx, "PRAGMA temp_store = MEMORY")
	statements := []string{
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS entry_profiles (
			entry_id TEXT PRIMARY KEY,
			alias TEXT NOT NULL DEFAULT '',
			pinned INTEGER NOT NULL DEFAULT 0,
			hidden INTEGER NOT NULL DEFAULT 0,
			use_count INTEGER NOT NULL DEFAULT 0,
			last_used_at TEXT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS file_index (path TEXT PRIMARY KEY, title TEXT NOT NULL, is_directory INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS query_affinities (
			query TEXT NOT NULL,
			entry_id TEXT NOT NULL,
			use_count INTEGER NOT NULL DEFAULT 0,
			last_used_at TEXT NULL,
			PRIMARY KEY (query, entry_id)
		)`,
		`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`,
		`DROP TABLE IF EXISTS query_history`,
	}
	for _, statement := range statements {
		if _, err := d.db.Execute(ctx, statement); err != nil {
			return err
		}
	}
	if _, err := d.db.Execute(ctx, `INSERT INTO schema_version(version)
		SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM schema_version)`); err != nil {
		return err
	}
	return nil
}

func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) LoadProfiles(ctx context.Context) (map[string]model.Profile, error) {
	rows, err := d.db.Query(ctx, `SELECT entry_id, alias, pinned, hidden, use_count, last_used_at FROM entry_profiles`)
	if err != nil {
		return nil, err
	}
	profiles := make(map[string]model.Profile, len(rows.Values))
	for _, row := range rows.Values {
		if len(row) != 6 {
			continue
		}
		profile := model.Profile{
			EntryID:  text(row[0]),
			Alias:    text(row[1]),
			Pinned:   integer(row[2]) != 0,
			Hidden:   integer(row[3]) != 0,
			UseCount: int(integer(row[4])),
		}
		if value := text(row[5]); value != "" {
			if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
				profile.LastUsedAt = &t
			}
		}
		profiles[profile.EntryID] = profile
	}
	return profiles, nil
}

func (d *DB) SaveProfile(ctx context.Context, profile model.Profile) error {
	var used any
	if profile.LastUsedAt != nil {
		used = profile.LastUsedAt.Format(time.RFC3339Nano)
	}
	_, err := d.db.Execute(ctx, `INSERT INTO entry_profiles(entry_id, alias, pinned, hidden, use_count, last_used_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(entry_id) DO UPDATE SET alias=excluded.alias, pinned=excluded.pinned,
			hidden=excluded.hidden, use_count=excluded.use_count, last_used_at=excluded.last_used_at`,
		profile.EntryID, profile.Alias, boolInt(profile.Pinned), boolInt(profile.Hidden), profile.UseCount, used)
	return err
}

func (d *DB) ResetLearning(ctx context.Context) error {
	_, err := d.db.Transaction(ctx, []sqlite.Statement{
		{SQL: `UPDATE entry_profiles SET use_count = 0, last_used_at = NULL`},
		{SQL: `DELETE FROM query_affinities`},
	})
	return err
}

const maxQueryAffinities = 2000

// LoadQueryAffinities returns all persisted (query -> entry) learning rows.
func (d *DB) LoadQueryAffinities(ctx context.Context) ([]model.QueryAffinity, error) {
	rows, err := d.db.Query(ctx, `SELECT query, entry_id, use_count, last_used_at FROM query_affinities`)
	if err != nil {
		return nil, err
	}
	out := make([]model.QueryAffinity, 0, len(rows.Values))
	for _, row := range rows.Values {
		if len(row) != 4 {
			continue
		}
		item := model.QueryAffinity{
			Query:    text(row[0]),
			EntryID:  text(row[1]),
			UseCount: int(integer(row[2])),
		}
		if value := text(row[3]); value != "" {
			if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
				item.LastUsedAt = &t
			}
		}
		if item.Query != "" && item.EntryID != "" && item.UseCount > 0 {
			out = append(out, item)
		}
	}
	return out, nil
}

// RecordQueryAffinity increments the (query -> entry) association and bounds
// total table growth to the most recent maxQueryAffinities pairs.
func (d *DB) RecordQueryAffinity(ctx context.Context, query, entryID string, now time.Time) (model.QueryAffinity, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	entryID = strings.TrimSpace(strings.ToLower(entryID))
	if query == "" || entryID == "" {
		return model.QueryAffinity{}, nil
	}
	stamp := now.Format(time.RFC3339Nano)
	_, err := d.db.Execute(ctx, `INSERT INTO query_affinities(query, entry_id, use_count, last_used_at)
		VALUES(?, ?, 1, ?)
		ON CONFLICT(query, entry_id) DO UPDATE SET
			use_count = query_affinities.use_count + 1,
			last_used_at = excluded.last_used_at`,
		query, entryID, stamp)
	if err != nil {
		return model.QueryAffinity{}, err
	}
	// Prune stale low-priority rows beyond cap without blocking the UI thread.
	_, _ = d.db.Execute(ctx, `DELETE FROM query_affinities WHERE rowid IN (
		SELECT rowid FROM query_affinities
		ORDER BY last_used_at DESC, use_count DESC
		LIMIT -1 OFFSET ?
	)`, maxQueryAffinities)

	rows, err := d.db.Query(ctx, `SELECT use_count FROM query_affinities WHERE query = ? AND entry_id = ?`, query, entryID)
	count := 1
	if err == nil && len(rows.Values) > 0 && len(rows.Values[0]) > 0 {
		count = max(1, int(integer(rows.Values[0][0])))
	}
	ts := now
	return model.QueryAffinity{
		Query:      query,
		EntryID:    entryID,
		UseCount:   count,
		LastUsedAt: &ts,
	}, nil
}

// ImportProfiles replaces the personal rules in one transaction; learning
// data is kept unless includeLearning is set.
func (d *DB) ImportProfiles(ctx context.Context, profiles []model.Profile, includeLearning bool) error {
	statements := make([]sqlite.Statement, 0, len(profiles))
	for _, profile := range profiles {
		var used any
		if includeLearning && profile.LastUsedAt != nil {
			used = profile.LastUsedAt.Format(time.RFC3339Nano)
		}
		count := 0
		if includeLearning {
			count = profile.UseCount
		}
		statements = append(statements, sqlite.Statement{
			SQL: `INSERT INTO entry_profiles(entry_id, alias, pinned, hidden, use_count, last_used_at)
				VALUES(?, ?, ?, ?, ?, ?)
				ON CONFLICT(entry_id) DO UPDATE SET alias=excluded.alias, pinned=excluded.pinned,
					hidden=excluded.hidden,
					use_count=CASE WHEN ? THEN excluded.use_count ELSE entry_profiles.use_count END,
					last_used_at=CASE WHEN ? THEN excluded.last_used_at ELSE entry_profiles.last_used_at END`,
			Args: []any{profile.EntryID, profile.Alias, boolInt(profile.Pinned), boolInt(profile.Hidden),
				count, used, boolInt(includeLearning), boolInt(includeLearning)},
		})
	}
	_, err := d.db.Transaction(ctx, statements)
	return err
}

func (d *DB) LoadFileIndex(ctx context.Context) ([]model.Entry, error) {
	rows, err := d.db.Query(ctx, `SELECT path, title, is_directory FROM file_index`)
	if err != nil {
		return nil, err
	}
	entries := make([]model.Entry, 0, len(rows.Values))
	for _, row := range rows.Values {
		if len(row) != 3 {
			continue
		}
		entries = append(entries, FileEntry(text(row[0]), text(row[1]), integer(row[2]) != 0))
	}
	return entries, nil
}

const fileIndexBatchSize = 250

// SaveFileIndex replaces the whole table in one transaction using batched
// multi-row inserts so 100k rows complete in ~400 statements instead of 100k.
func (d *DB) SaveFileIndex(ctx context.Context, entries []model.Entry) error {
	statements := make([]sqlite.Statement, 0, 1+(len(entries)+fileIndexBatchSize-1)/fileIndexBatchSize)
	statements = append(statements, sqlite.Statement{SQL: `DELETE FROM file_index`})
	statements = appendFileInserts(statements, entries)
	_, err := d.db.Transaction(ctx, statements)
	return err
}

func (d *DB) UpdateFileIndex(ctx context.Context, added []model.Entry, removed []string) error {
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	statements := make([]sqlite.Statement, 0, (len(removed)+fileIndexBatchSize-1)/fileIndexBatchSize+(len(added)+fileIndexBatchSize-1)/fileIndexBatchSize)
	for start := 0; start < len(removed); start += fileIndexBatchSize {
		end := min(start+fileIndexBatchSize, len(removed))
		chunk := removed[start:end]
		args := make([]any, len(chunk))
		var sb strings.Builder
		sb.WriteString(`DELETE FROM file_index WHERE path IN (`)
		for i, path := range chunk {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteByte('?')
			args[i] = path
		}
		sb.WriteByte(')')
		statements = append(statements, sqlite.Statement{SQL: sb.String(), Args: args})
	}
	statements = appendFileInserts(statements, added)
	_, err := d.db.Transaction(ctx, statements)
	return err
}

func appendFileInserts(statements []sqlite.Statement, entries []model.Entry) []sqlite.Statement {
	for start := 0; start < len(entries); start += fileIndexBatchSize {
		end := min(start+fileIndexBatchSize, len(entries))
		chunk := entries[start:end]
		args := make([]any, 0, len(chunk)*3)
		var sb strings.Builder
		sb.WriteString(`INSERT OR REPLACE INTO file_index(path, title, is_directory) VALUES `)
		for i, entry := range chunk {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(`(?,?,?)`)
			args = append(args, entry.LaunchTarget, entry.Title, boolInt(entry.Kind == model.Directory))
		}
		statements = append(statements, sqlite.Statement{SQL: sb.String(), Args: args})
	}
	return statements
}

// FileEntry builds the entry the file index stores.
func FileEntry(path, title string, directory bool) model.Entry {
	kind := model.File
	if directory {
		kind = model.Directory
	}
	return model.Entry{
		ID:           "file:" + upper(path),
		Title:        title,
		Subtitle:     path,
		LaunchTarget: path,
		Kind:         kind,
		SourceID:     "files",
		IconPath:     path,
	}
}

func text(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func integer(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case []byte:
		return 0
	}
	return 0
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func upper(s string) string {
	out := []byte(s)
	for i, b := range out {
		if b >= 'a' && b <= 'z' {
			out[i] = b - 32
		}
	}
	return string(out)
}
