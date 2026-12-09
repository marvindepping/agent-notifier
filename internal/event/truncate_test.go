package event

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncate(t *testing.T) {
	cases := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"fits", "short", 10, "short"},
		{"exactly max", "abcde", 5, "abcde"},
		{"runes not bytes", "äöüäöü", 6, "äöüäöü"},
		{"cut at last space in last quarter", "The quick brown fox jumps", 22, "The quick brown fox…"},
		{"cut already at word boundary", "The quick brown fox jumps", 20, "The quick brown fox…"},
		{"word boundary before tab", "abcd efghij\tkl", 12, "abcd efghij…"},
		{"no space in last quarter", "abcdefghij klmnop", 10, "abcdefghi…"},
		{"space only before last quarter", "ab cdefghijklmnop", 10, "ab cdefgh…"},
		{"trailing comma removed", "one two, three four", 10, "one two…"},
		{"trailing separators removed", "key: - value goes here", 8, "key…"},
		{"trailing semicolon removed", "abcdefgh; ijk", 10, "abcdefgh…"},
		{"multibyte cut", "äöüäöüäöü", 5, "äöüä…"},
		{"max two", "abc", 2, "a…"},
		{"max one", "äbc", 1, "ä"},
		{"max one fits", "ä", 1, "ä"},
		{"max zero", "abc", 0, ""},
		{"max negative", "abc", -3, ""},
	}
	for _, c := range cases {
		if got := Truncate(c.in, c.max); got != c.want {
			t.Errorf("%s: Truncate(%q, %d) = %q, want %q", c.name, c.in, c.max, got, c.want)
		}
	}
}

func TestTruncateBounds(t *testing.T) {
	texts := []string{
		strings.Repeat("Größe äöü, ", 40),
		strings.Repeat("x", 300),
		strings.Repeat("日本語 ", 50),
		"a - b ; c : d , e",
	}
	for _, text := range texts {
		for max := 0; max <= 60; max++ {
			got := Truncate(text, max)
			if n := utf8.RuneCountInString(got); n > max {
				t.Fatalf("Truncate(%q, %d) has %d runes", text, max, n)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("Truncate(%q, %d) = %q is not valid UTF-8", text, max, got)
			}
			if max >= 2 && utf8.RuneCountInString(text) > max && !strings.HasSuffix(got, "…") {
				t.Fatalf("Truncate(%q, %d) = %q lacks the ellipsis", text, max, got)
			}
		}
	}
}

func TestTruncateInvalidUTF8(t *testing.T) {
	for _, max := range []int{1, 3, 50} {
		if got := Truncate("ab\xffcd\xfe", max); !utf8.ValidString(got) {
			t.Errorf("Truncate(invalid, %d) = %q is not valid UTF-8", max, got)
		}
	}
}
