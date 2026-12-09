package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/event"
)

const (
	// titleMax caps the chat title in the banner title, in runes.
	titleMax = 80
	// lineMax is the longest transcript line SessionTitle looks at. Title records take a few
	// hundred bytes; longer lines are messages and tool output and are passed over unread.
	lineMax = 256 << 10
)

var (
	customTitleMark = []byte(`"custom-title"`)
	aiTitleMark     = []byte(`"ai-title"`)
)

// titleRecord holds the fields SessionTitle needs from a transcript line.
type titleRecord struct {
	Type        string `json:"type"`
	AITitle     string `json:"aiTitle"`
	CustomTitle string `json:"customTitle"`
}

// SessionTitle returns the chat's name from a Claude Code transcript (JSON Lines), streamed
// from start to end. A name the user gave wins over the one Claude Code generated, wherever
// either appears; within each kind the newest record counts. The name comes back on one line,
// capped at titleMax runes. It returns "" when the transcript is missing or holds no title.
func SessionTitle(transcriptPath string) string {
	if transcriptPath == "" {
		return ""
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	var custom, ai string
	r := bufio.NewReaderSize(f, lineMax)
	for {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			if skipRestOfLine(r) != nil {
				break
			}
			continue
		}
		if bytes.Contains(line, customTitleMark) || bytes.Contains(line, aiTitleMark) {
			var rec titleRecord
			if json.Unmarshal(line, &rec) == nil {
				switch {
				case rec.Type == "custom-title" && strings.TrimSpace(rec.CustomTitle) != "":
					custom = rec.CustomTitle
				case rec.Type == "ai-title" && strings.TrimSpace(rec.AITitle) != "":
					ai = rec.AITitle
				}
			}
		}
		if err != nil { // io.EOF, or a read error: keep what was found so far
			break
		}
	}

	title := custom
	if title == "" {
		title = ai
	}
	return event.Truncate(strings.Join(strings.Fields(title), " "), titleMax)
}

// skipRestOfLine reads past the end of a line that did not fit the reader's buffer. It
// returns nil when the next line starts, or the error that ended the file.
func skipRestOfLine(r *bufio.Reader) error {
	for {
		_, err := r.ReadSlice('\n')
		if !errors.Is(err, bufio.ErrBufferFull) {
			return err
		}
	}
}
