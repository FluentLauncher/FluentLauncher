package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
)

func TestProfilesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	db, err := OpenDB(context.Background(), filepath.Join(dir, "data", "launcher.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Truncate(time.Millisecond)
	profile := modelProfile("vsc", "编辑器", true, false, 3, &now)
	if err := db.SaveProfile(context.Background(), profile); err != nil {
		t.Fatal(err)
	}
	profiles, err := db.LoadProfiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got, ok := profiles["vsc"]
	if !ok || got.Alias != "编辑器" || !got.Pinned || got.UseCount != 3 || got.LastUsedAt == nil {
		t.Fatalf("profile = %+v", got)
	}
	if err := db.ResetLearning(context.Background()); err != nil {
		t.Fatal(err)
	}
	profiles, _ = db.LoadProfiles(context.Background())
	if profiles["vsc"].UseCount != 0 || profiles["vsc"].LastUsedAt != nil {
		t.Fatalf("learning not reset: %+v", profiles["vsc"])
	}
}

func TestFileIndexRoundTrip(t *testing.T) {
	dir := t.TempDir()
	db, err := OpenDB(context.Background(), filepath.Join(dir, "data", "launcher.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	entries := []model.Entry{
		FileEntry(`C:\Temp\a.txt`, "a.txt", false),
		FileEntry(`C:\Temp\folder`, "folder", true),
	}
	if err := db.SaveFileIndex(context.Background(), entries); err != nil {
		t.Fatal(err)
	}
	loaded, err := db.LoadFileIndex(context.Background())
	if err != nil || len(loaded) != 2 {
		t.Fatalf("loaded %+v, %v", loaded, err)
	}
	if err := db.UpdateFileIndex(context.Background(), []model.Entry{FileEntry(`C:\Temp\b.txt`, "b.txt", false)}, []string{`C:\Temp\a.txt`}); err != nil {
		t.Fatal(err)
	}
	loaded, _ = db.LoadFileIndex(context.Background())
	if len(loaded) != 2 {
		t.Fatalf("after update %+v", loaded)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)
	value := settings.Default()
	value.Width = 820
	value.Theme.Mode = settings.ThemeDark
	if err := store.Save(value); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Width != 820 || loaded.Theme.Mode != settings.ThemeDark {
		t.Fatalf("loaded %+v", loaded)
	}
	pkg := ConfigurationPackage{Settings: loaded, Profiles: []model.Profile{{EntryID: "x", Alias: "y"}}}
	path := filepath.Join(dir, "export.json")
	if err := store.Export(path, pkg); err != nil {
		t.Fatal(err)
	}
	imported, err := store.Import(path)
	if err != nil || imported.Profiles[0].Alias != "y" {
		t.Fatalf("imported %+v, %v", imported, err)
	}
}

func TestScanSkipsExcluded(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "keep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "skip"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skip", "b.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	options := settings.DefaultFileIndexOptions()
	options.Directories = []string{root}
	options.ExcludedDirectories = []string{filepath.Join(root, "skip")}
	entries := Scan(context.Background(), options)
	for _, entry := range entries {
		if filepath.Base(entry.LaunchTarget) == "b.txt" {
			t.Fatal("excluded file was scanned")
		}
	}
	if len(entries) < 2 {
		t.Fatalf("entries = %+v", entries)
	}
}

func modelProfile(id, alias string, pinned, hidden bool, count int, used *time.Time) model.Profile {
	return model.Profile{EntryID: id, Alias: alias, Pinned: pinned, Hidden: hidden, UseCount: count, LastUsedAt: used}
}

func TestQueryAffinitiesPersistenceAndResetLearning(t *testing.T) {
	ctx := context.Background()
	db, err := OpenDB(ctx, filepath.Join(t.TempDir(), "launcher.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now().UTC().Truncate(time.Millisecond)
	first, err := db.RecordQueryAffinity(ctx, "vs", "app:vscode", now)
	if err != nil || first.UseCount != 1 {
		t.Fatalf("first RecordQueryAffinity: %+v err=%v", first, err)
	}
	second, err := db.RecordQueryAffinity(ctx, "VS", "app:vscode", now.Add(time.Minute))
	if err != nil || second.UseCount != 2 {
		t.Fatalf("second RecordQueryAffinity: %+v err=%v", second, err)
	}
	loaded, err := db.LoadQueryAffinities(ctx)
	if err != nil || len(loaded) != 1 || loaded[0].Query != "vs" || loaded[0].EntryID != "app:vscode" || loaded[0].UseCount != 2 {
		t.Fatalf("unexpected loaded affinities: %+v err=%v", loaded, err)
	}

	if err := db.ResetLearning(ctx); err != nil {
		t.Fatalf("ResetLearning: %v", err)
	}
	afterReset, err := db.LoadQueryAffinities(ctx)
	if err != nil || len(afterReset) != 0 {
		t.Fatalf("expected empty affinities after ResetLearning, got %+v err=%v", afterReset, err)
	}
}

func TestOpenIncompatibleSchemaKeepsExistingDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "launcher.db")
	db, err := OpenDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.db.Execute(ctx, "ALTER TABLE schema_version RENAME COLUMN version TO previous_version"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if reopened, err := OpenDB(ctx, path); err == nil {
		reopened.Close()
		t.Fatal("incompatible schema silently replaced")
	}
	if moved, _ := filepath.Glob(path + ".corrupt-*"); len(moved) > 0 {
		t.Fatal(moved)
	}
	if info, err := os.Stat(path + ".bak"); err != nil || info.Size() == 0 {
		t.Fatal("missing consistent snapshot", err)
	}
}

func TestImportRestoresConfigOnProfileError(t *testing.T) {
	dir := t.TempDir()
	c := NewConfigStore(dir)
	old := settings.Default()
	if err := c.Save(old); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(c.path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(context.Background(), filepath.Join(dir, "launcher.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.db.Execute(context.Background(), "DROP TABLE entry_profiles"); err != nil {
		t.Fatal(err)
	}
	next := old
	next.HideOnStartup = !old.HideOnStartup
	pkg := ConfigurationPackage{Settings: next, Profiles: []model.Profile{{EntryID: "sample"}}}
	if err := c.ImportSettings(db, pkg); err == nil {
		t.Fatal("failed database write reported as success")
	}
	after, err := os.ReadFile(c.path)
	if err != nil || string(after) != string(before) {
		t.Fatal("configuration not restored", err)
	}
}
