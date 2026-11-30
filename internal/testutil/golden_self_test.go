package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoldenFileAndGolden(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "g.txt")
	if err := os.WriteFile(abs, []byte("1 + 1\n---\n2"), 0o644); err != nil {
		t.Fatal(err)
	}
	GoldenFile(t, abs, func(src string) string {
		if src != "1 + 1" {
			t.Errorf("input: %q", src)
		}
		return "2"
	})
	t.Setenv("UPDATE_GOLDEN", "1")
	GoldenFile(t, abs, func(src string) string { return "updated" })
	t.Setenv("UPDATE_GOLDEN", "")
	b, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "1 + 1\n---\nupdated" {
		t.Errorf("updated file: %q", string(b))
	}
}
