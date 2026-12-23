package search

import (
	"context"
	"testing"
	"time"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
)

func TestPowerCommandsProviderSearchAndToggle(t *testing.T) {
	cfg := settings.Default()
	p := PowerCommandsProvider{Settings: func() settings.LauncherSettings { return cfg }}

	cases := []struct {
		query  string
		wantID string
	}{
		{"lock", PowerLockID},
		{"锁屏", PowerLockID},
		{"sp", PowerLockID},
		{"sleep", PowerSleepID},
		{"休眠", PowerHibernateID},
		{"restart", PowerRestartID},
		{"关机", PowerShutdownID},
		{"zx", PowerSignOutID},
		{"息屏", PowerScreenOffID},
		{"清空回收站", SysEmptyRecycleBinID},
		{"mute", SysToggleMuteID},
		{"深色模式", SysToggleThemeID},
		{"flushdns", SysFlushDNSID},
		{"sx dnshc", SysFlushDNSID},
		{"qiehuanxitongjingyin", SysToggleMuteID},
		{"qhxtjy", SysToggleMuteID},
		{"chongqi电脑", PowerRestartID},
	}
	for _, tc := range cases {
		res, err := p.Search(context.Background(), ParseQuery(tc.query), 10)
		if err != nil {
			t.Fatalf("Search(%q) err: %v", tc.query, err)
		}
		if len(res) == 0 || res[0].Entry.ID != tc.wantID {
			t.Fatalf("Search(%q) = %+v, want top %s", tc.query, res, tc.wantID)
		}
	}

	if !IsDangerousSystemCommand(PowerShutdownID) || !IsDangerousSystemCommand(PowerRestartID) ||
		!IsDangerousSystemCommand(PowerSignOutID) || !IsDangerousSystemCommand(SysEmptyRecycleBinID) {
		t.Fatal("expected destructive commands marked dangerous")
	}
	if IsDangerousSystemCommand(PowerLockID) || IsDangerousSystemCommand(SysToggleMuteID) {
		t.Fatal("lock and mute should not require dangerous confirmation")
	}

	// Disabling EnableSystemCommands hides all power/quick commands.
	cfg.EnableSystemCommands = false
	res, err := p.Search(context.Background(), ParseQuery("shutdown"), 10)
	if err != nil || len(res) != 0 {
		t.Fatalf("expected no results when disabled, got %+v err=%v", res, err)
	}
}

func TestEngineQueryAffinityBoostPrefixAndClear(t *testing.T) {
	ctx := context.Background()
	eng := NewEngine()
	eng.ReplaceEntries([]model.Entry{
		{ID: "app:vstudio", Title: "Visual Studio", Kind: model.Application},
		{ID: "app:vscode", Title: "Visual Studio Code", Kind: model.Application},
		{ID: "app:hidden", Title: "Visual Hidden", Kind: model.Application},
	}, map[string]model.Profile{
		"app:hidden": {EntryID: "app:hidden", Hidden: true},
	})

	// Before affinity learning, "visual" ranks shorter/alphabetical "Visual Studio" first.
	before := eng.Search(ctx, "visual", 10)
	if len(before) != 2 || before[0].Entry.ID != "app:vstudio" {
		t.Fatalf("expected Visual Studio first before learning, got %+v", before)
	}

	// Learn that query "visual" -> "app:vscode".
	now := time.Now()
	eng.RecordAffinity(model.QueryAffinity{Query: "app visual", EntryID: "app:vscode", UseCount: 3, LastUsedAt: &now})
	eng.RecordAffinity(model.QueryAffinity{Query: "visual", EntryID: "app:hidden", UseCount: 10, LastUsedAt: &now})

	after := eng.Search(ctx, "visual", 10)
	if len(after) != 2 || after[0].Entry.ID != "app:vscode" {
		t.Fatalf("expected Visual Studio Code promoted to #1 and hidden excluded, got %+v", after)
	}

	// Prefix query "vis" also inherits a gentler boost from learned "visual".
	prefix := eng.Search(ctx, "vis", 10)
	if len(prefix) != 2 || prefix[0].Entry.ID != "app:vscode" {
		t.Fatalf("expected prefix query 'vis' to promote Visual Studio Code, got %+v", prefix)
	}

	// Clearing affinities restores default lexical order.
	eng.ClearAffinities()
	reset := eng.Search(ctx, "visual", 10)
	if len(reset) != 2 || reset[0].Entry.ID != "app:vstudio" {
		t.Fatalf("expected default order after ClearAffinities, got %+v", reset)
	}
}

func TestMixedPowerCommandsRespectLiteralCharacters(t *testing.T) {
	for _, q := range []string{"guan鸡", "chong汽", "g!j", "g/j"} {
		hits, err := (PowerCommandsProvider{}).Search(context.Background(), ParseQuery(q), 10)
		if err != nil || len(hits) != 0 {
			t.Errorf("%q returned %v, %v", q, hits, err)
		}
	}
}
