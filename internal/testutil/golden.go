// Package testutil provides golden-file helpers shared by package tests.
package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// Read returns the contents of a text file relative to the repo root,
// which is two levels up from any internal/<pkg> test directory.
func Read(t *testing.T, rel string) string {
	t.Helper()
	path := filepath.Join("..", "..", rel)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// List returns files matching a glob relative to the repo root.
func List(t *testing.T, pattern string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join("..", "..", pattern))
	if err != nil {
		t.Fatalf("glob %s: %v", pattern, err)
	}
	return matches
}

// GoldenFile reads a self-contained golden file (format:
// "<source>\n---\n<expected output>") at an absolute path and compares
// the output of produce(source) against the expected section.
// Set UPDATE_GOLDEN=1 to regenerate golden files.
func GoldenFile(t *testing.T, absPath string, produce func(src string) string) {
	t.Helper()
	raw, err := os.ReadFile(absPath)
	if err != nil {
		t.Fatalf("read golden %s: %v", absPath, err)
	}
	var in, want string
	if i := indexOf(raw, []byte("\n---\n")); i >= 0 {
		in, want = string(raw[:i]), string(raw[i+len("\n---\n"):])
	} else {
		in, want = string(raw), ""
	}
	got := produce(in)
	if got != want {
		if os.Getenv("UPDATE_GOLDEN") == "1" {
			if err := os.WriteFile(absPath, []byte(in+"\n---\n"+got), 0o644); err != nil {
				t.Fatalf("update golden: %v", err)
			}
			t.Logf("updated golden %s", absPath)
			return
		}
		t.Errorf("golden mismatch for %s\n--- input ---\n%s\n--- want ---\n%s\n--- got ---\n%s",
			absPath, in, want, got)
	}
}

// Golden compares the output of produce(src) against the golden file.
// The golden file format is "<source>\n---\n<expected output>".
// Set UPDATE_GOLDEN=1 to regenerate golden files.
func Golden(t *testing.T, goldenPath string, src string, produce func(src string) string) {
	t.Helper()
	path := filepath.Join("..", "..", goldenPath)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", goldenPath, err)
	}
	var in, want string
	if i := indexOf(raw, []byte("\n---\n")); i >= 0 {
		in, want = string(raw[:i]), string(raw[i+len("\n---\n"):])
	} else {
		in, want = string(raw), ""
	}
	got := produce(in)
	if got != want {
		if os.Getenv("UPDATE_GOLDEN") == "1" {
			if err := os.WriteFile(path, []byte(in+"\n---\n"+got), 0o644); err != nil {
				t.Fatalf("update golden: %v", err)
			}
			t.Logf("updated golden %s", goldenPath)
			return
		}
		t.Errorf("golden mismatch for %s\n--- input ---\n%s\n--- want ---\n%s\n--- got ---\n%s",
			goldenPath, in, want, got)
	}
}

func indexOf(b, sub []byte) int {
	for i := 0; i+len(sub) <= len(b); i++ {
		match := true
		for j := range sub {
			if b[i+j] != sub[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
