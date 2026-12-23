package app

import (
	"context"
	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/store"
	"path/filepath"
	"testing"
)

func TestProfileWritesRespectResetImportAndLearningSwitch(t *testing.T) {
	a := newLocalizedApp()
	db, err := store.OpenDB(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.db = db
	a.appEngine = search.NewEngineWithLearning(&a.learning)
	a.fileEngine = search.NewEngineWithLearning(&a.learning)
	a.customEngine = search.NewEngineWithLearning(&a.learning)
	a.workspaceEngine = search.NewEngineWithLearning(&a.learning)
	block := make(chan struct{})
	a.writes.submit("", func() { <-block })
	a.recordUseForQuery("sample", "before reset")
	a.resetLearning()
	for i := range 50 {
		a.changeProfile("sample", func(p model.Profile) model.Profile { p.Pinned = i%2 == 1; return p })
	}
	a.settings.LearnSearchQueries = false
	a.recordUseForQuery("sample", "private")
	close(block)
	a.writes.wait()
	got, err := db.LoadProfiles(context.Background())
	if err != nil || !got["sample"].Pinned || got["sample"].UseCount != 1 {
		t.Fatal(got, err)
	}
	items, err := db.LoadQueryAffinities(context.Background())
	if err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}
