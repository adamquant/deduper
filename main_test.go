package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormatSize(t *testing.T) {
	cases := []struct {
		bytes    int64
		expected string
	}{
		{0, "0 B"},
		{1, "1.0 B"},
		{1023, "1023.0 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1024 * 1024, "1.0 MB"},
		{1024 * 1024 * 1024, "1.0 GB"},
	}
	for _, c := range cases {
		got := formatSize(c.bytes)
		if got != c.expected {
			t.Errorf("formatSize(%d) = %q, want %q", c.bytes, got, c.expected)
		}
	}
}

func TestGetFileHash(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0644); err != nil {
		t.Fatal(err)
	}

	hash := getFileHash(path)
	if hash == "" {
		t.Fatal("expected non-empty hash")
	}

	if hash != getFileHash(path) {
		t.Error("same file should produce same hash")
	}

	path2 := filepath.Join(dir, "other.txt")
	if err := os.WriteFile(path2, []byte("different content"), 0644); err != nil {
		t.Fatal(err)
	}
	if hash == getFileHash(path2) {
		t.Error("different content should produce different hash")
	}
}

func TestGetFileHashMissing(t *testing.T) {
	if got := getFileHash("/nonexistent/path/file.txt"); got != "" {
		t.Errorf("expected empty hash for missing file, got %q", got)
	}
}

func TestFindDuplicatesStandard(t *testing.T) {
	dir := t.TempDir()

	content := []byte("duplicate content")
	path1 := filepath.Join(dir, "file1.txt")
	path2 := filepath.Join(dir, "file2.txt")

	if err := os.WriteFile(path1, content, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path2, content, 0644); err != nil {
		t.Fatal(err)
	}

	hash := getFileHash(path1)
	finder := &DuplicateFinder{
		config: Config{Dir1: dir, Dir2: dir, Mode: "standard"},
		fileMap: map[string][]FileInfo{
			hash: {
				{Path: path1, Size: int64(len(content)), Hash: hash},
				{Path: path2, Size: int64(len(content)), Hash: hash},
			},
		},
	}

	dupes := finder.findDuplicates()
	if len(dupes) != 1 {
		t.Fatalf("expected 1 duplicate group, got %d", len(dupes))
	}
	if len(dupes[0]) != 2 {
		t.Errorf("expected 2 files in group, got %d", len(dupes[0]))
	}
}

func TestFindDuplicatesCrossOnly(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	content := []byte("shared content")
	path1 := filepath.Join(dir1, "file.txt")
	path2 := filepath.Join(dir2, "file.txt")

	if err := os.WriteFile(path1, content, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path2, content, 0644); err != nil {
		t.Fatal(err)
	}

	hash := getFileHash(path1)
	finder := &DuplicateFinder{
		config: Config{Dir1: dir1, Dir2: dir2, Mode: "cross-only"},
		fileMap: map[string][]FileInfo{
			hash: {
				{Path: path1, Size: int64(len(content)), Hash: hash},
				{Path: path2, Size: int64(len(content)), Hash: hash},
			},
		},
	}

	dupes := finder.findDuplicates()
	if len(dupes) != 1 {
		t.Errorf("expected 1 duplicate group, got %d", len(dupes))
	}
}

func TestFindDuplicatesCrossOnlyNoCross(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	content := []byte("only in dir1")
	path1 := filepath.Join(dir1, "file1.txt")
	path2 := filepath.Join(dir1, "file2.txt")

	if err := os.WriteFile(path1, content, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path2, content, 0644); err != nil {
		t.Fatal(err)
	}

	hash := getFileHash(path1)
	finder := &DuplicateFinder{
		config: Config{Dir1: dir1, Dir2: dir2, Mode: "cross-only"},
		fileMap: map[string][]FileInfo{
			hash: {
				{Path: path1, Size: int64(len(content)), Hash: hash},
				{Path: path2, Size: int64(len(content)), Hash: hash},
			},
		},
	}

	dupes := finder.findDuplicates()
	if len(dupes) != 0 {
		t.Errorf("expected 0 cross-directory groups, got %d", len(dupes))
	}
}

func TestFindDuplicatesNone(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "unique.txt")
	if err := os.WriteFile(path, []byte("unique"), 0644); err != nil {
		t.Fatal(err)
	}

	hash := getFileHash(path)
	finder := &DuplicateFinder{
		config:  Config{Dir1: dir, Dir2: dir, Mode: "standard"},
		fileMap: map[string][]FileInfo{hash: {{Path: path, Size: 6, Hash: hash}}},
	}

	dupes := finder.findDuplicates()
	if len(dupes) != 0 {
		t.Errorf("expected 0 duplicate groups, got %d", len(dupes))
	}
}
