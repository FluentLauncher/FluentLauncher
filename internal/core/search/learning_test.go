package search

import (
	"fluentlauncher/internal/core/model"
	"strconv"
	"testing"
	"time"
)

func TestSharedLearningCapAndPause(t *testing.T) {
	shared := &Learning{}
	a, b := NewEngineWithLearning(shared), NewEngineWithLearning(shared)
	for i := 0; i <= model.MaxQueryAffinities; i++ {
		now := time.Unix(int64(i), 0)
		a.RecordAffinity(model.QueryAffinity{EntryID: strconv.Itoa(i), Query: "example", LastUsedAt: &now})
	}
	scores := b.queryAffinityScores("example", time.Now())
	if len(scores) != model.MaxQueryAffinities || scores["0"] != 0 {
		t.Fatal(len(scores), scores["0"])
	}
	shared.SetEnabled(false)
	if len(b.queryAffinityScores("example", time.Now())) != 0 {
		t.Fatal("paused learning still used")
	}
	shared.SetEnabled(true)
	a.ClearAffinities()
	if len(b.queryAffinityScores("example", time.Now())) != 0 {
		t.Fatal("reset missed a provider")
	}
}
