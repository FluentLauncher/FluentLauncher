package search

import (
	"context"
	"fmt"
	"testing"

	"fluentlauncher/internal/core/model"
)

func installedApp(id, title string) model.Entry {
	return model.Entry{ID: id, Title: title, Kind: model.Application, SourceID: "applications"}
}

func TestApplicationTypoFallback(t *testing.T) {
	e := NewEngine()
	chrome := installedApp("chrome", "Google Chrome")
	chrome.Aliases = []string{"chrome"}
	e.ReplaceEntries([]model.Entry{
		chrome,
		installedApp("code", "Visual Studio Code"),
		installedApp("chat", "微信"),
		installedApp("firefox", "Firefox"),
		installedApp("qq", "QQ"),
		installedApp("mail", "Mail"),
	}, nil)
	for q, want := range map[string]string{
		"chorme": "chrome", "CHROEM": "chrome", "vscdoe": "code", "weixni": "chat",
		"firefx": "firefox", "firefoxx": "firefox", "firwfox": "firefox",
	} {
		got := e.Search(context.Background(), q, 10)
		if len(got) != 1 || got[0].Entry.ID != want {
			t.Errorf("%s: expected only %s, got %v", q, want, got)
		}
	}
	for _, q := range []string{"chmroe", "ch0rme", "qz", "mial", "app/chorme", "chorm e", "wei新"} {
		if got := e.Search(context.Background(), q, 10); len(got) > 0 {
			t.Errorf("%s: unexpected correction %v", q, got)
		}
	}
}

func TestApplicationTypoScopesAndPriority(t *testing.T) {
	e := NewEngine()
	items := []model.Entry{installedApp("chrome", "Chrome"), installedApp("literal", "Chorme"),
		{ID: "file", Title: "Firefox", Kind: model.File, SourceID: "files"},
		{ID: "custom", Title: "Firefox", Kind: model.Application, SourceID: "custom"},
		{ID: "power:shutdown", Title: "Shutdown", Kind: model.Command, SourceID: "power"}}
	e.ReplaceEntries(items, nil)
	if hits := e.Search(context.Background(), "chorme", 10); len(hits) != 1 || hits[0].Entry.ID != "literal" {
		t.Fatal(hits)
	}
	for _, text := range []string{"firefoxx", "shutdwon"} {
		if hits := e.Search(context.Background(), text, 10); len(hits) > 0 {
			t.Fatal(hits)
		}
	}
	e.ReplaceEntries(items[:1], nil)
	e.UpdateProfile(model.Profile{EntryID: "chrome", Hidden: true})
	if hits := e.Search(context.Background(), "chorme", 10); len(hits) > 0 {
		t.Fatal(hits)
	}
	e.ReplaceEntries([]model.Entry{installedApp("chrome", "Browser")}, nil)
	e.UpdateProfile(model.Profile{EntryID: "chrome"})
	if hits := e.Search(context.Background(), "chorme", 10); len(hits) > 0 {
		t.Fatal("old title recalled", hits)
	}
}

func TestApplicationTypoLimit(t *testing.T) {
	e := NewEngine()
	e.ReplaceEntries([]model.Entry{
		installedApp("c", "Chrome"), installedApp("b", "Chrome"),
		installedApp("a", "Chrome"), installedApp("d", "Chrome"),
	}, nil)
	for _, limit := range []int{0, 1, 10} {
		hits := e.Search(context.Background(), "chorme", limit)
		if len(hits) != min(3, limit) || len(hits) > 0 && hits[0].Entry.ID != "a" {
			t.Fatal(limit, hits)
		}
	}
}

func BenchmarkApplicationTypoFallback(b *testing.B) {
	var apps []model.Entry
	for i := range 1000 {
		apps = append(apps, installedApp(fmt.Sprint(i), "Desktop Application"))
	}
	apps = append(apps, installedApp("browser", "Google Chrome"))
	e := NewEngine()
	e.ReplaceEntries(apps, nil)
	b.ReportAllocs()
	for b.Loop() {
		if hits := e.Search(context.Background(), "chorme", 20); len(hits) != 1 {
			b.Fatal(hits)
		}
	}
}
