//go:build windows

package selection

import (
	"context"
	"sync/atomic"
	"testing"
)

type memClipboard struct {
	text string
	seq  atomic.Uint32
}

func (m *memClipboard) ReadText() string { return m.text }
func (m *memClipboard) WriteText(s string) {
	m.text = s
	m.seq.Add(1)
}

func TestCaptureSelectionRestoresClipboard(t *testing.T) {
	clip := &memClipboard{text: "original-clipboard"}
	clip.seq.Store(10)

	got, err := captureWith(
		context.Background(),
		clip,
		func(context.Context) {},
		func() uint32 { return clip.seq.Load() },
		func() error {
			clip.WriteText("selected-english-word")
			return nil
		},
	)
	if err != nil {
		t.Fatalf("captureWith failed: %v", err)
	}
	if got != "selected-english-word" {
		t.Fatalf("expected selected text, got %q", got)
	}
	if clip.ReadText() != "original-clipboard" {
		t.Fatalf("expected original clipboard restored, got %q", clip.ReadText())
	}
}

func TestCaptureSelectionNoChangeReturnsEmpty(t *testing.T) {
	clip := &memClipboard{text: "untouched"}
	clip.seq.Store(5)

	got, err := captureWith(
		context.Background(),
		clip,
		func(context.Context) {},
		func() uint32 { return clip.seq.Load() },
		func() error { return nil },
	)
	if err != nil {
		t.Fatalf("captureWith failed: %v", err)
	}
	if got != "" {
		t.Fatalf("expected empty when clipboard sequence did not change, got %q", got)
	}
	if clip.ReadText() != "untouched" {
		t.Fatalf("clipboard should remain untouched, got %q", clip.ReadText())
	}
}
