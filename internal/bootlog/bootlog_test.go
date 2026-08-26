package bootlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartKeepsFiveFiles(t *testing.T) {
	dir := t.TempDir()
	var last *Log
	for i := 0; i < 6; i++ {
		last = Start(dir)
		last.Printf("run %d", i+1)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "boot-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 5 {
		t.Fatalf("files=%d names=%v", len(matches), matches)
	}
	text := last.Text()
	if !strings.Contains(text, "run 6") {
		t.Fatalf("current log=%q", text)
	}
}

func TestTextMemoryWhenDirUnwritable(t *testing.T) {
	parent := t.TempDir()
	blocked := filepath.Join(parent, "notdir")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	l := Start(filepath.Join(blocked, "logs"))
	l.Printf("hello-memory")
	if !strings.Contains(l.Text(), "hello-memory") {
		t.Fatalf("text=%q", l.Text())
	}
}
