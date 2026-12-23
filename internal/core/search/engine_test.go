package search

import (
	"context"
	"testing"
	"time"

	"fluentlauncher/internal/core/model"
)

func TestEngineMatchesBands(t *testing.T) {
	e := NewEngine()
	e.ReplaceEntries([]model.Entry{
		{ID: "vsc", Title: "Visual Studio Code", Subtitle: "Editor"},
		{ID: "wechat", Title: "微信", Subtitle: "聊天"},
		{ID: "qq", Title: "QQ浏览器", Subtitle: "浏览器"},
		{ID: "hidden", Title: "Hidden App", Subtitle: ""},
	}, map[string]model.Profile{
		"hidden": {EntryID: "hidden", Hidden: true},
	})

	tests := []struct {
		query string
		want  string
	}{
		{"vsc", "vsc"},
		{"visual", "vsc"},
		{"studio code", "vsc"},
		{"wx", "wechat"},
		{"qllq", "qq"},
		{"Visual Studio Code", "vsc"},
	}
	for _, tt := range tests {
		got := e.Search(context.Background(), tt.query, 10)
		if len(got) == 0 || got[0].Entry.ID != tt.want {
			t.Errorf("Search(%q) = %+v, want first %q", tt.query, got, tt.want)
		}
	}
	for _, result := range e.Search(context.Background(), "", 10) {
		if result.Entry.ID == "hidden" {
			t.Fatal("hidden entry returned")
		}
	}
}

func TestProfileAliasAndPinned(t *testing.T) {
	e := NewEngine()
	e.ReplaceEntries([]model.Entry{
		{ID: "vsc", Title: "Visual Studio Code"},
		{ID: "other", Title: "Other"},
	}, map[string]model.Profile{
		"vsc": {EntryID: "vsc", Alias: "编辑器;ide", Pinned: true},
	})
	got := e.Search(context.Background(), "编辑器", 10)
	if len(got) == 0 || got[0].Entry.ID != "vsc" {
		t.Fatalf("alias search = %+v", got)
	}
	e.UpdateProfile(model.Profile{EntryID: "vsc", Alias: "code", Pinned: false})
	if got := e.Search(context.Background(), "编辑器", 10); len(got) != 0 {
		t.Fatalf("old alias still matches: %+v", got)
	}
	if got := e.Search(context.Background(), "code", 10); len(got) == 0 || got[0].Entry.ID != "vsc" {
		t.Fatalf("new alias search = %+v", got)
	}
}

func TestPersonalBonus(t *testing.T) {
	now := time.Now()
	recent := model.Profile{UseCount: 1, LastUsedAt: &now}
	if PersonalBonus(recent, now) < 400 {
		t.Fatal("recent use not boosted")
	}
	old := now.Add(-40 * 24 * time.Hour)
	if PersonalBonus(model.Profile{UseCount: 1, LastUsedAt: &old}, now) > 10 {
		t.Fatal("old use still boosted")
	}
}

func TestProfileCaseInsensitiveFileIDs(t *testing.T) {
	e := NewEngine()
	fileID := "file:C:\\USERS\\ALICE\\REPORT.PDF"
	e.ReplaceEntries([]model.Entry{
		{ID: fileID, Title: "report.pdf", Kind: model.File},
		{ID: "file:C:\\USERS\\ALICE\\HIDDEN.TXT", Title: "hidden.txt", Kind: model.File},
	}, map[string]model.Profile{
		fileID:                              {EntryID: fileID, Alias: "周报", Pinned: true, UseCount: 5},
		"file:C:\\USERS\\ALICE\\HIDDEN.TXT": {EntryID: "file:C:\\USERS\\ALICE\\HIDDEN.TXT", Hidden: true},
	})
	if got := e.Search(context.Background(), "周报", 10); len(got) == 0 || got[0].Entry.ID != fileID {
		t.Fatalf("alias search for uppercase file ID failed: %+v", got)
	}
	for _, r := range e.Search(context.Background(), "hidden", 10) {
		if r.Entry.ID == "file:C:\\USERS\\ALICE\\HIDDEN.TXT" {
			t.Fatal("hidden uppercase file ID was returned")
		}
	}
	// UpdateProfiles must also match uppercase profile keys.
	e.UpdateProfiles(map[string]model.Profile{
		fileID: {EntryID: fileID, Alias: "月报", Pinned: true},
	})
	if got := e.Search(context.Background(), "月报", 10); len(got) == 0 || got[0].Entry.ID != fileID {
		t.Fatalf("UpdateProfiles did not apply uppercase file ID profile: %+v", got)
	}
}

func TestLauncherCommandsSingleLetterDoesNotDominate(t *testing.T) {
	lc := LauncherCommands{}
	if got, _ := lc.Search(context.Background(), Query{Text: "s", Scope: ScopeAll}, 10); len(got) != 0 {
		t.Fatalf("single ASCII letter 's' should not match settings: %+v", got)
	}
	prefix, _ := lc.Search(context.Background(), Query{Text: "se", Scope: ScopeAll}, 10)
	exact, _ := lc.Search(context.Background(), Query{Text: "settings", Scope: ScopeAll}, 10)
	zh, _ := lc.Search(context.Background(), Query{Text: "设", Scope: ScopeAll}, 10)
	if len(prefix) != 1 || len(exact) != 1 || len(zh) != 1 {
		t.Fatalf("unexpected matches: prefix=%+v exact=%+v zh=%+v", prefix, exact, zh)
	}
	if prefix[0].Score >= exact[0].Score {
		t.Fatalf("prefix score %d should be lower than exact score %d", prefix[0].Score, exact[0].Score)
	}
}

func TestChineseReadingsAndMixedInput(t *testing.T) {
	engine := NewEngine()
	engine.ReplaceEntries([]model.Entry{
		{ID: "wechat", Title: "微信"},
		{ID: "music", Title: "网易云音乐"},
		{ID: "bank", Title: "招商银行"},
		{ID: "browser", Title: "QQ 浏览器"},
		{ID: "editor", Title: "Visual Studio Code", Aliases: []string{"代码编辑器"}},
	}, map[string]model.Profile{"editor": {EntryID: "editor", Alias: "工作项目"}})
	for query, want := range map[string]string{
		"wei信": "wechat", "微xin": "wechat", "w信": "wechat", "微信": "wechat", "ＷＸ": "wechat", "weixin": "wechat",
		"wangyiyunyinyue": "music", "wyyyy": "music", "zsyh": "bank", "qqllq": "browser", "qllq": "browser", "qqliulanqi": "browser",
		"daimabianjiqi": "editor", "dmbjq": "editor", "gzxm": "editor", "gongzuoxiangmu": "editor",
	} {
		results := engine.Search(context.Background(), query, 5)
		if len(results) == 0 || results[0].Entry.ID != want {
			t.Errorf("%s: want %s, got %+v", query, want, results)
		}
	}
}

func TestMixedQueryKeepsTypedCharacters(t *testing.T) {
	engine := NewEngine()
	engine.ReplaceEntries([]model.Entry{
		{ID: "chat", Title: "微信"},
		{ID: "news", Title: "微新"},
		{ID: "alias", Title: "Chat", Aliases: []string{"微心"}},
	}, map[string]model.Profile{"alias": {EntryID: "alias", Alias: "微芯"}})
	for q, want := range map[string]string{"wei信": "chat", "w新": "news", "wei心": "alias", "w芯": "alias"} {
		results := engine.Search(context.Background(), q, 10)
		if len(results) != 1 || results[0].Entry.ID != want {
			t.Errorf("%q: want only %s, got %v", q, want, results)
		}
	}
}
