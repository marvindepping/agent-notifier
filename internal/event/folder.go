package event

import "strings"

// Folder returns the last named element of a path, such as the project folder of a working
// directory. It accepts Unix and Windows paths alike, treating "/" and "\" as separators and
// ignoring trailing ones. It returns "" when the path names no folder: empty input, a root
// made only of separators, or a bare drive such as "C:".
func Folder(path string) string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return ""
	}
	last := parts[len(parts)-1]
	if isDrive(last) {
		return ""
	}
	return last
}

// isDrive reports whether s is a Windows drive designator: one ASCII letter and a colon.
func isDrive(s string) bool {
	if len(s) != 2 || s[1] != ':' {
		return false
	}
	c := s[0] | 0x20 // lower-case an ASCII letter
	return c >= 'a' && c <= 'z'
}
