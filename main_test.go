package main

import (
	"os"
	"path/filepath"
	"testing"
)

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
