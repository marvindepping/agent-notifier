package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscriptTailSkipsPartialFirstLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.jsonl")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 2<<20)+"\nlast\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var records []string
	TranscriptTail(path, func(line []byte) { records = append(records, string(line)) })
	if len(records) != 1 || records[0] != "last" {
		t.Fatalf("got %d records from tail", len(records))
	}
}
