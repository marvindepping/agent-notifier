package event

import (
	"regexp"
	"strconv"
	"strings"
)

// BodyMax caps the banner text. Notification centers show about four lines and cut the rest;
// the cap only keeps the payload small.
const BodyMax = 400

var (
	codeFence  = regexp.MustCompile("```[^\n]*")
	escaped    = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!<>~|$])")
	refLinkDef = regexp.MustCompile(`(?m)^\s*\[[^\]]+\]:\s*\S+.*$`)
	mdLink     = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	refLink    = regexp.MustCompile(`\[([^\]]+)\]\[[^\]]*\]`)
	autoLink   = regexp.MustCompile(`<((?:https?|mailto):[^>\s]+)>`)
	// Only real HTML elements, in lower case: "Result<Config>", "Option<Span>" or
	// "git checkout <branch>" are text. Block elements become a space, inline ones vanish.
	htmlAttrs   = `(?:\s+(?:[a-z][a-z0-9-]*\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'<>]+)|open|hidden))*\s*/?>`
	blockTag    = regexp.MustCompile(`</?(?:article|blockquote|br|caption|center|dd|details|div|dl|dt|figcaption|figure|footer|h[1-6]|header|hr|li|nav|ol|p|pre|section|summary|table|tbody|td|tfoot|th|thead|tr|ul)` + htmlAttrs)
	inlineTag   = regexp.MustCompile(`</?(?:a|abbr|b|code|del|em|font|i|img|ins|kbd|mark|s|small|span|strong|sub|sup|u)` + htmlAttrs)
	htmlComment = regexp.MustCompile(`<!--[\s\S]*?-->`)
	codeSpan    = regexp.MustCompile("`[^`\n]+`")
	spanMark    = regexp.MustCompile(spanOpen + `(\d+)` + spanClose)
	listMarker  = regexp.MustCompile(`^\s*(?:[-*+•]|\d+[.)])\s+`)
	checkbox    = regexp.MustCompile(`^\[[ xX]\]\s+`)
	headOrQuote = regexp.MustCompile(`^\s*(?:#+|(?:>\s*)+)\s*`)
	underline   = regexp.MustCompile(`^\s*=+\s*$`)
	tableRule   = regexp.MustCompile(`^\s*\|?(?:\s*:?-{3,}:?\s*\|?)+\s*$`)
	tablePipe   = regexp.MustCompile(`\s*\|\s*`)
	emphasis    = regexp.MustCompile("\\*\\*|__|~~|[*`]")
	spaces      = regexp.MustCompile(`\s+`)
	closingMark = regexp.MustCompile(`[.!?:;,…]$`)
)

// Inline code spans are parked between these private-use markers while tags are removed.
const (
	spanOpen  = "\uE100"
	spanClose = "\uE101"
)

// Backslash-escaped characters are parked in the private-use area while markup is removed,
// so "\\*" stays a literal asterisk.
const parked = 0xE000

// Prose turns an agent's markdown message into one line of plain text: no list markers,
// checkboxes, headings, quotes, table rules, emphasis, code marks, HTML tags or link targets.
func Prose(markdown string) string {
	text := escaped.ReplaceAllStringFunc(markdown, func(m string) string { return string(rune(parked) + rune(m[1])) })
	text = codeFence.ReplaceAllString(text, "")
	text = refLinkDef.ReplaceAllString(text, "")
	text = mdLink.ReplaceAllString(text, "$1")
	text = refLink.ReplaceAllString(text, "$1")
	text = autoLink.ReplaceAllString(text, "$1")
	// Inline code is shown as written, so tags are only removed outside it.
	var spans []string
	text = codeSpan.ReplaceAllStringFunc(text, func(m string) string {
		spans = append(spans, m)
		return spanOpen + strconv.Itoa(len(spans)-1) + spanClose
	})
	text = htmlComment.ReplaceAllString(text, " ")
	text = blockTag.ReplaceAllString(text, " ")
	text = inlineTag.ReplaceAllString(text, "")
	text = spanMark.ReplaceAllStringFunc(text, func(m string) string {
		i, err := strconv.Atoi(spanMark.FindStringSubmatch(m)[1])
		if err != nil || i >= len(spans) {
			return ""
		}
		return spans[i]
	})
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = listMarker.ReplaceAllString(line, "")
		line = checkbox.ReplaceAllString(line, "")
		line = headOrQuote.ReplaceAllString(line, "")
		line = tableRule.ReplaceAllString(line, "")
		line = underline.ReplaceAllString(line, "")
		line = tablePipe.ReplaceAllString(line, " ")
		line = emphasis.ReplaceAllString(line, "")
		line = strings.TrimSpace(spaces.ReplaceAllString(line, " "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	// A former list item or heading has no closing mark; a full stop keeps the items apart.
	for i := 0; i < len(lines)-1; i++ {
		if !closingMark.MatchString(lines[i]) {
			lines[i] += "."
		}
	}
	joined := strings.Map(func(r rune) rune {
		if r > parked && r < parked+128 {
			return r - parked
		}
		return r
	}, strings.Join(lines, " "))
	return Truncate(joined, BodyMax)
}
