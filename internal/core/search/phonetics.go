package search

import (
	"strings"

	"fluentlauncher/internal/core/phonetic"
	"golang.org/x/text/unicode/norm"
)

// Normalize applies NFKC and lower case, as the C# launcher does.
// Pure ASCII strings skip NFKC and avoid allocating when already lowercase.
func Normalize(text string) string {
	hasUpper := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 0x80 {
			return strings.ToLower(norm.NFKC.String(text))
		}
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		}
	}
	if !hasUpper {
		return text
	}
	buf := make([]byte, len(text))
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return string(buf)
}

// Phonetics keeps the original title searchable alongside its compact readings.
func Phonetics(text string) (title, py, initials, acronym string) {
	title = Normalize(text)
	if !phonetic.HasHan(title) {
		short := phonetic.Acronym(text)
		return title, title, title, short
	}
	keys := phonetic.Read(text)
	return title, keys.Full, keys.Initials, keys.Acronym
}

func isPureASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
