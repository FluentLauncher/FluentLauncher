//go:build windows

package fileicon

import (
	"testing"
	"unsafe"
)

func TestDIBSectionSize(t *testing.T) {
	if got := unsafe.Sizeof(dibSection{}); got != 104 {
		t.Fatalf("unexpected DIBSECTION size: got %d, want 104", got)
	}
}

func TestTypeAndFolderIconExtraction(t *testing.T) {
	img, err := TypeIcon(".txt", 32)
	if err != nil {
		t.Fatalf("TypeIcon(.txt) failed: %v", err)
	}
	if img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
		t.Fatalf("empty .txt icon bounds: %v", img.Bounds())
	}

	dirImg, err := FolderIcon(32)
	if err != nil {
		t.Fatalf("FolderIcon failed: %v", err)
	}
	if dirImg.Bounds().Dx() == 0 || dirImg.Bounds().Dy() == 0 {
		t.Fatalf("empty folder icon bounds: %v", dirImg.Bounds())
	}
}
