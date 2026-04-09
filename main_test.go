package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeTestPNG(t *testing.T, path string) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png failed: %v", err)
	}
	defer f.Close()

	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png failed: %v", err)
	}
}

func TestDeleteNonJPGImages(t *testing.T) {
	tmp := t.TempDir()
	nested := filepath.Join(tmp, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	keep := filepath.Join(tmp, "keep.jpg")
	if err := os.WriteFile(keep, []byte("jpg"), 0o644); err != nil {
		t.Fatalf("write jpg failed: %v", err)
	}

	paths := []string{
		filepath.Join(tmp, "a.png"),
		filepath.Join(nested, "b.gif"),
		filepath.Join(nested, "c.webp"),
	}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("img"), 0o644); err != nil {
			t.Fatalf("write %s failed: %v", p, err)
		}
	}

	deleted, failed, err := deleteNonJPGImages(tmp, func(string) {})
	if err != nil {
		t.Fatalf("deleteNonJPGImages failed: %v", err)
	}
	if failed != 0 {
		t.Fatalf("unexpected failures: %d", failed)
	}
	if deleted != len(paths) {
		t.Fatalf("unexpected deleted count: got %d want %d", deleted, len(paths))
	}

	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed, err=%v", p, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("expected jpg to remain: %v", err)
	}
}

func TestConvertAllKeepsOriginalWhenDeleteDisabled(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "sample.png")
	writeTestPNG(t, src)

	stats, err := convertAll(tmp, false, func(string) {}, func(int, int) {})
	if err != nil {
		t.Fatalf("convertAll failed: %v", err)
	}
	if stats.Total != 1 || stats.Success != 1 || stats.Deleted != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if _, err := os.Stat(src); err != nil {
		t.Fatalf("expected original png to remain: %v", err)
	}
	dst := filepath.Join(tmp, "sample.jpg")
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("expected converted jpg to exist: %v", err)
	}
}

func TestConvertAllDeletesOriginalWhenDeleteEnabled(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "sample.png")
	writeTestPNG(t, src)

	stats, err := convertAll(tmp, true, func(string) {}, func(int, int) {})
	if err != nil {
		t.Fatalf("convertAll failed: %v", err)
	}
	if stats.Total != 1 || stats.Success != 1 || stats.Deleted != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("expected original png to be deleted, err=%v", err)
	}
	dst := filepath.Join(tmp, "sample.jpg")
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("expected converted jpg to exist: %v", err)
	}
}

func TestWindowStateRoundTripSelectedDir(t *testing.T) {
	tmp := t.TempDir()
	selectedDir := filepath.Join(tmp, "input")
	if err := os.MkdirAll(selectedDir, 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	state := windowState{
		X:           12,
		Y:           34,
		Width:       800,
		Height:      600,
		HasPosition: true,
		SelectedDir: selectedDir,
	}

	path := windowStatePathIn(tmp)
	saveWindowStateToPath(path, state)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read state file failed: %v", err)
	}

	loaded := decodeWindowState(data, nil)
	if loaded.SelectedDir != selectedDir {
		t.Fatalf("unexpected selected dir: got %q want %q", loaded.SelectedDir, selectedDir)
	}
	if loaded.Width != state.Width || loaded.Height != state.Height {
		t.Fatalf("unexpected size: got %dx%d want %dx%d", loaded.Width, loaded.Height, state.Width, state.Height)
	}
}
