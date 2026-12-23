// Package store persists the launcher's settings, personal rules and file
// index. SQLite comes from MyGo's purego plugin, so the app stays cgo-free.
package store

import (
	"context"
	"errors"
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

// OpenDB only quarantines confirmed SQLITE_CORRUPT or SQLITE_NOTADB errors.
// Busy locks, incompatible schemas and I/O errors must leave the database in place.
func OpenDB(ctx context.Context, path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	info, statErr := os.Stat(path)
	existed := statErr == nil && info.Size() > 0
	db, err := openAndInit(ctx, path, existed)
	var sqliteErr *sqlite.Error
	if !existed || !errors.As(err, &sqliteErr) || (sqliteErr.Code != 11 && sqliteErr.Code != 26) {
		return db, err
	}
	if moveErr := quarantineCorruptDB(path); moveErr != nil {
		return nil, errors.Join(err, moveErr)
	}
	slog.Warn("quarantined corrupt database", "path", path, "err", err)
	return openAndInit(ctx, path, false)
}

func openAndInit(ctx context.Context, path string, existing bool) (*DB, error) {
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{BusyTimeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	store := &DB{db: db, path: path}
	if existing {
		if err := store.refreshBackup(ctx); err != nil {
			slog.Warn("database snapshot failed", "err", err)
		}
	}
	if err := store.initialize(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func quarantineCorruptDB(path string) error {
	suffix := ".corrupt-" + time.Now().UTC().Format("20060102-150405.000000000")
	var moved []string
	for _, ext := range []string{"-wal", "-shm", ""} {
		src := path + ext
		err := os.Rename(src, src+suffix)
		if ext != "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			for _, file := range moved {
				err = errors.Join(err, os.Rename(file+suffix, file))
			}
			return err
		}
		moved = append(moved, src)
	}
	return nil
}

// The single-instance launcher has not published this connection yet. MyGo
// disallows VACUUM INTO, so require a complete checkpoint before copying.
// Never replace the last snapshot with a partial or damaged copy.
func (d *DB) refreshBackup(ctx context.Context) error {
	backup := d.path + ".bak"
	if info, err := os.Stat(backup); err == nil && info.Size() > 0 && time.Since(info.ModTime()) < 24*time.Hour {
		return nil
	}
	dir, err := os.MkdirTemp(filepath.Dir(d.path), ".snapshot-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "snapshot.db")
	rows, err := d.db.Query(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err != nil {
		return err
	}
	if len(rows.Values) != 1 || len(rows.Values[0]) != 3 || integer(rows.Values[0][0]) != 0 || integer(rows.Values[0][1]) != integer(rows.Values[0][2]) {
		return errors.New("incomplete SQLite checkpoint")
	}
	src, err := os.Open(d.path)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if err = errors.Join(err, dst.Close()); err != nil {
		return err
	}
	check, err := sqlite.Open(ctx, tmp, sqlite.OpenOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	result, err := check.Query(ctx, "PRAGMA quick_check(1)")
	if err = errors.Join(err, check.Close()); err != nil {
		return err
	}
	if len(result.Values) != 1 || len(result.Values[0]) != 1 || text(result.Values[0][0]) != "ok" {
		return errors.New("snapshot failed SQLite quick_check")
	}
	return replaceFile(tmp, backup)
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
	return d.SaveUsage(ctx, profile, "")
}

// SaveUsage commits the profile and its optional learned association together.
func (d *DB) SaveUsage(ctx context.Context, profile model.Profile, query string) error {
	var used any
	if profile.LastUsedAt != nil {
		used = profile.LastUsedAt.Format(time.RFC3339Nano)
	}
	stmt := sqlite.Statement{SQL: `INSERT INTO entry_profiles(entry_id, alias, pinned, hidden, use_count, last_used_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(entry_id) DO UPDATE SET alias=excluded.alias, pinned=excluded.pinned,
			hidden=excluded.hidden, use_count=excluded.use_count, last_used_at=excluded.last_used_at`,
		Args: []any{profile.EntryID, profile.Alias, boolInt(profile.Pinned), boolInt(profile.Hidden), profile.UseCount, used}}
	if query == "" || profile.LastUsedAt == nil {
		_, err := d.db.Execute(ctx, stmt.SQL, stmt.Args...)
		return err
	}
	statements := append([]sqlite.Statement{stmt}, affinityStatements(query, strings.ToLower(profile.EntryID), *profile.LastUsedAt)...)
	_, err := d.db.Transaction(ctx, statements)
	return err
}

func (d *DB) ResetLearning(ctx context.Context) error {
	_, err := d.db.Transaction(ctx, []sqlite.Statement{
		{SQL: `UPDATE entry_profiles SET use_count = 0, last_used_at = NULL`},
		{SQL: `DELETE FROM query_affinities`},
	})
	return err
}

// LoadQueryAffinities returns all persisted (query -> entry) learning rows.
func (d *DB) LoadQueryAffinities(ctx context.Context) ([]model.QueryAffinity, error) {
	rows, err := d.db.Query(ctx, `SELECT query, entry_id, use_count, last_used_at FROM query_affinities ORDER BY last_used_at DESC,use_count DESC,query,entry_id LIMIT ?`, model.MaxQueryAffinities)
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

func affinityStatements(query, entryID string, now time.Time) []sqlite.Statement {
	return []sqlite.Statement{
		{SQL: "INSERT INTO query_affinities(query,entry_id,use_count,last_used_at) VALUES(?,?,1,?) " +
			"ON CONFLICT(query,entry_id) DO UPDATE SET use_count=query_affinities.use_count+1,last_used_at=excluded.last_used_at", Args: []any{query, entryID, now.Format(time.RFC3339Nano)}},
		{SQL: "DELETE FROM query_affinities WHERE rowid IN (SELECT rowid FROM query_affinities " +
			"ORDER BY last_used_at DESC,use_count DESC,query,entry_id LIMIT -1 OFFSET ?)", Args: []any{model.MaxQueryAffinities}},
	}
}

// RecordQueryAffinity increments the (query -> entry) association and bounds
// total table growth to the most recent maxQueryAffinities pairs.
func (d *DB) RecordQueryAffinity(ctx context.Context, query, entryID string, now time.Time) (model.QueryAffinity, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	entryID = strings.TrimSpace(strings.ToLower(entryID))
	if query == "" || entryID == "" {
		return model.QueryAffinity{}, nil
	}
	if _, err := d.db.Transaction(ctx, affinityStatements(query, entryID, now)); err != nil {
		return model.QueryAffinity{}, err
	}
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
