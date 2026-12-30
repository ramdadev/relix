package chatwoot

import (
	"regexp"
	"strings"
)

var (
	escaped    = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!~>|])")
	hidden     = regexp.MustCompile(`[\x{E000}-\x{E07F}]`)
	boldItalic = regexp.MustCompile(`\*\*\*(\S|\S.*?\S)\*\*\*`)
	bold       = regexp.MustCompile(`\*\*(\S|\S.*?\S)\*\*`)
	italic     = regexp.MustCompile(`\*(\S|\S[^*\n]*?\S)\*`)
	strike     = regexp.MustCompile(`~~(\S|\S.*?\S)~~`)
	link       = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^\s)]+)\)`)
	waBold     = regexp.MustCompile(`(^|[\s(_~])\*([^\s*]|[^\s*][^*\n]*[^\s*])\*`)
	waStrike   = regexp.MustCompile(`(^|[\s(_*])~([^\s~]|[^\s~][^~\n]*[^\s~])~`)
	autolink   = regexp.MustCompile(`<(https?://[^\s>]+)>`)
)

// ToWhatsApp turns the Markdown of an agent into WhatsApp's own marks.
func ToWhatsApp(text string) string {
	// Escaped characters move out of the way and come back at the end.
	text = escaped.ReplaceAllStringFunc(text, func(s string) string { return string(rune(0xE000) + rune(s[1])) })
	text = boldItalic.ReplaceAllString(text, "\x01_${1}_\x01")
	text = bold.ReplaceAllString(text, "\x01$1\x01")
	text = italic.ReplaceAllString(text, "_${1}_")
	text = strike.ReplaceAllString(text, "~$1~")
	text = link.ReplaceAllStringFunc(text, func(s string) string {
		parts := link.FindStringSubmatch(s)
		if parts[1] == parts[2] {
			return parts[2]
		}
		return parts[1] + ": " + parts[2]
	})
	text = autolink.ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "\x01", "*")
	return hidden.ReplaceAllStringFunc(text, func(s string) string { return string([]rune(s)[0] - 0xE000) })
}

// FromWhatsApp turns WhatsApp's marks into the Markdown that Chatwoot shows. Italics are the same.
func FromWhatsApp(text string) string {
	return waStrike.ReplaceAllString(waBold.ReplaceAllString(text, "$1**$2**"), "$1~~$2~~")
}
