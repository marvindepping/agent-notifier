package event

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Truncate shortens text to at most max runes. Text that fits is returned as is. Longer text
// keeps its first max-1 runes, steps back to a space near the end unless the cut already
// falls between words, drops dangling separators and ends with "…". Below two runes there is no room for
// the ellipsis, so the text is simply cut. The result is always valid UTF-8.
func Truncate(text string, max int) string {
	if max <= 0 {
		return ""
	}
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "�")
	}
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	if max < 2 {
		return string(runes[:max])
	}
	head := runes[:max-1]
	// A space right after the head means its last word is already whole. Otherwise only a
	// space in the last quarter counts; an earlier one would throw away too much.
	for i := len(head) - 1; !unicode.IsSpace(runes[max-1]) && i >= len(head)-len(head)/4; i-- {
		if unicode.IsSpace(head[i]) {
			head = head[:i]
			break
		}
	}
	kept := strings.TrimRightFunc(string(head), func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",;:-", r)
	})
	return kept + "…"
}
