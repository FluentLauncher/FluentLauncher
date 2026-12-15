package store

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
)

func Scan(ctx context.Context, options settings.FileIndexOptions) []model.Entry {
	entries, _ := scanPaths(ctx, options, coalesceDirectories(options.Directories), false)
	return entryValues(entries)
}

func scanPaths(ctx context.Context, options settings.FileIndexOptions, roots []string, includeRoots bool) (map[string]model.Entry, error) {
	entries := make(map[string]model.Entry)
	visited := map[string]bool{}
	excludedNorm := normalizeRoots(options.ExcludedDirectories)
	var pending []string
	add := func(path, title string, directory bool) {
		entries[strings.ToLower(path)] = FileEntry(path, title, directory)
	}
	if includeRoots {
		topRoots := coalesceDirectories(options.Directories)
		pending = make([]string, 0, len(roots))
		for _, path := range roots {
			if !safeSubtree(options.Directories, path) || insideNormalizedAny(excludedNorm, path) {
				continue
			}
			pending = append(pending, path)
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				slog.Warn("file scan skipped root", "path", path, "err", err)
				continue
			}
			if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				continue
			}
			if info.IsDir() && !options.IncludeDirectories {
				continue
			}
			topRoot := false
			for _, root := range topRoots {
				if strings.EqualFold(root, path) {
					topRoot = true
					break
				}
			}
			if !topRoot {
				add(path, filepath.Base(path), info.IsDir())
			}
		}
	} else {
		pending = append([]string(nil), roots...)
	}
	for len(pending) > 0 && len(entries) < options.MaxEntries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		directory := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		key := strings.ToLower(directory)
		if visited[key] || withinNormalizedRoots(excludedNorm, key) {
			continue
		}
		visited[key] = true
		info, err := os.Lstat(directory)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			slog.Warn("file scan skipped directory stat", "path", directory, "err", err)
			continue
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			continue
		}
		items, err := os.ReadDir(directory)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			slog.Warn("file scan skipped directory read", "path", directory, "err", err)
			continue
		}
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if len(entries) >= options.MaxEntries {
				break
			}
			name := item.Name()
			full := filepath.Join(directory, name)
			if len(excludedNorm) > 0 && insideNormalizedAny(excludedNorm, full) {
				continue
			}
			mode := item.Type()
			if mode&(os.ModeSymlink|os.ModeIrregular) != 0 {
				continue
			}
			if item.IsDir() {
				pending = append(pending, full)
				if options.IncludeDirectories {
					add(full, name, true)
				}
			} else {
				add(full, name, false)
			}
		}
	}
	return entries, ctx.Err()
}

func normalizeRoots(roots []string) []string {
	if len(roots) == 0 {
		return nil
	}
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if root == "" {
			continue
		}
		if clean := strings.ToLower(filepath.Clean(root)); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

func insideNormalizedAny(normRoots []string, path string) bool {
	if len(normRoots) == 0 || path == "" {
		return false
	}
	return withinNormalizedRoots(normRoots, strings.ToLower(filepath.Clean(path)))
}

func withinNormalizedRoots(normRoots []string, key string) bool {
	for _, root := range normRoots {
		if strings.HasPrefix(key, root) && (len(key) == len(root) || root[len(root)-1] == byte(filepath.Separator) || key[len(root)] == byte(filepath.Separator)) {
			return true
		}
	}
	return false
}

// A hinted directory may have become a junction. Check ancestors before
// opening it so a partial scan cannot follow it outside configured roots.
func safeSubtree(roots []string, path string) bool {
	for _, root := range roots {
		root = filepath.Clean(root)
		if !insideAny([]string{root}, path) {
			continue
		}
		for current := path; ; current = filepath.Dir(current) {
			info, err := os.Lstat(current)
			if err == nil && info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				return false
			}
			if strings.EqualFold(current, root) {
				return true
			}
			if filepath.Dir(current) == current {
				return false
			}
		}
	}
	return false
}

func coalesceDirectories(paths []string) []string {
	ordered := make([]string, 0, len(paths))
	for _, path := range paths {
		if abs, err := filepath.Abs(path); err == nil && path != "" {
			ordered = append(ordered, abs)
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) < len(ordered[j]) })
	var out []string
	for _, path := range ordered {
		if !insideAny(out, path) {
			out = append(out, path)
		}
	}
	return out
}

func insideAny(roots []string, path string) bool {
	if path == "" {
		return false
	}
	return withinRoots(roots, strings.ToLower(filepath.Clean(path)))
}

func withinRoots(roots []string, key string) bool {
	for _, root := range roots {
		if root == "" {
			continue
		}
		root = strings.ToLower(filepath.Clean(root))
		if root != "" && strings.HasPrefix(key, root) && (len(key) == len(root) || root[len(root)-1] == byte(filepath.Separator) || key[len(root)] == byte(filepath.Separator)) {
			return true
		}
	}
	return false
}

func indexChanges(previous, current map[string]model.Entry, scopes []string) ([]model.Entry, []string) {
	var added []model.Entry
	var removed []string
	var normScopes []string
	if scopes != nil {
		normScopes = normalizeRoots(scopes)
	}
	for key, old := range previous {
		if scopes != nil && !withinNormalizedRoots(normScopes, key) {
			continue
		}
		if entry, ok := current[key]; !ok || entry.Title != old.Title || entry.Kind != old.Kind {
			removed = append(removed, old.LaunchTarget)
		}
	}
	for key, entry := range current {
		if old, ok := previous[key]; !ok || old.Title != entry.Title || old.Kind != entry.Kind {
			added = append(added, entry)
		}
	}
	return added, removed
}

func entryValues(entries map[string]model.Entry) []model.Entry {
	out := make([]model.Entry, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry)
	}
	return out
}
