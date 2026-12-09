package agents

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
)

// TranscriptTail visits complete JSONL records in the last MiB of a local transcript.
// A large tool result can fill the whole window. In that case callers use the event's
// fallback text. Only regular files are opened, so a pipe cannot hold the worker.
func TranscriptTail(path string, visit func([]byte)) {
	if !filepath.IsAbs(path) {
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	const limit = 1 << 20
	start := max(info.Size()-limit, 0)
	data, err := io.ReadAll(io.NewSectionReader(f, start, info.Size()-start))
	if err != nil {
		return
	}
	if start > 0 {
		_, data, _ = bytes.Cut(data, []byte{'\n'})
	}
	for line := range bytes.SplitSeq(data, []byte{'\n'}) {
		if len(line) > 0 {
			visit(line)
		}
	}
}
