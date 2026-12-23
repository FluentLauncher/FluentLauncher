package search

import (
	"context"
	"slices"
	"time"

	"fluentlauncher/internal/core/model"
)

// ResultsEqual compares two result slices without reflect.DeepEqual overhead.
func ResultsEqual(a, b []model.Result) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Score != b[i].Score {
			return false
		}
		if !EntriesEqual(a[i].Entry, b[i].Entry) {
			return false
		}
	}
	return true
}

// EntriesEqual includes execution parameters, even when the visible row is unchanged.
func EntriesEqual(a, b model.Entry) bool {
	return a.ID == b.ID && a.Title == b.Title && a.Subtitle == b.Subtitle &&
		a.LaunchTarget == b.LaunchTarget && a.Kind == b.Kind && a.SourceID == b.SourceID &&
		a.AppID == b.AppID && a.Arguments == b.Arguments && a.WorkingDir == b.WorkingDir && a.RunElevated == b.RunElevated &&
		a.IconPath == b.IconPath && a.CopyText == b.CopyText && a.PreviewText == b.PreviewText &&
		a.PluginID == b.PluginID && a.PluginResult == b.PluginResult &&
		slices.Equal(a.Actions, b.Actions) && slices.Equal(a.Aliases, b.Aliases)
}

type Update struct {
	Results []model.Result
	Batches []Batch
}

// Collect publishes the first results immediately, then coalesces provider
// completions over interval. All merging stays on the caller's worker. Empty
// completions that change neither results nor errors do not rebuild the UI.
// An initial empty update after one interval clears the previous query's rows
// even when external providers are still pending.
func Collect(ctx context.Context, input <-chan Batch, limit int, interval time.Duration, publish func(Update)) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	tick := timer.C
	var batches []Batch
	var previous []model.Result
	var previousErrors []string
	sent, dirty := false, false
	emit := func(allowEmpty bool) {
		if !dirty && sent {
			return
		}
		matches := Merge(batches, limit)
		if !sent && !allowEmpty && len(matches) == 0 {
			return
		}
		var errors []string
		for _, batch := range batches {
			if batch.Error != "" {
				errors = append(errors, batch.SourceID+": "+batch.Error)
			}
		}
		dirty = false
		if sent && ResultsEqual(previous, matches) && slices.Equal(previousErrors, errors) {
			return
		}
		if ctx.Err() != nil {
			return
		}
		publish(Update{matches, append([]Batch(nil), batches...)})
		previous, previousErrors, sent = matches, errors, true
	}
	for {
		select {
		case <-ctx.Done():
			return
		case batch, ok := <-input:
			if !ok {
				emit(true)
				return
			}
			batches = append(batches, batch)
			dirty = true
			if !sent {
				emit(false)
			}
			if sent && tick == nil {
				timer.Reset(interval)
				tick = timer.C
			}
		case <-tick:
			tick = nil
			emit(true)
		}
	}
}
