// Package phonetic computes compact Chinese and Latin search keys at index time.
package phonetic

import (
	"strings"
	"unicode"
	"unicode/utf8"

	gopinyin "github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
)

var normal = gopinyin.NewArgs()

type Keys struct {
	Full     string
	Initials string // keep Latin runs intact, e.g. QQ浏览器 -> qqllq
	Acronym  string // abbreviate Latin words too, e.g. QQ浏览器 -> qllq
}

func wordStart(prev, r rune) bool {
	return IsHan(prev) || (!unicode.IsLetter(prev) && !unicode.IsDigit(prev)) || (unicode.IsUpper(r) && unicode.IsLower(prev))
}

func Acronym(text string) string {
	var b strings.Builder
	var prev rune
	for _, r := range text {
		if (unicode.IsLetter(r) || unicode.IsDigit(r)) && wordStart(prev, r) {
			b.WriteRune(unicode.ToLower(r))
		}
		prev = r
	}
	return norm.NFKC.String(b.String())
}

func Read(text string) Keys {
	var full, initials, short strings.Builder
	runes := []rune(norm.NFKC.String(text))
	var prev rune
	for i, r := range runes {
		switch {
		case IsHan(r):
			syllable := reading(runes, i)
			if syllable != "" {
				full.WriteString(syllable)
				initials.WriteByte(syllable[0])
				short.WriteByte(syllable[0])
			}
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			lower := unicode.ToLower(r)
			full.WriteRune(lower)
			initials.WriteRune(lower)
			if wordStart(prev, r) {
				short.WriteRune(lower)
			}
		}
		prev = r
	}
	return Keys{Full: full.String(), Initials: initials.String(), Acronym: short.String()}
}

// Resolve common ambiguous readings by phrase, never by expanding all combinations.
func reading(text []rune, i int) string {
	if i > 0 {
		switch text[i] {
		case '乐', '樂':
			if text[i-1] == '音' {
				return "yue"
			}
		case '行':
			switch text[i-1] {
			case '银', '銀':
				return "hang"
			case '执', '執', '运', '運':
				return "xing"
			}
		}
	}
	if i+1 < len(text) {
		switch text[i] {
		case '重':
			if strings.ContainsRune("启啟新庆慶复複置试試", text[i+1]) {
				return "chong"
			}
		case '长', '長':
			if strings.ContainsRune("截图度时時", text[i+1]) {
				return "chang"
			}
		}
	}
	values := gopinyin.SinglePinyin(text[i], normal)
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

// Query converts mixed terms once before scanning the index. Pure Chinese
// terms match literally; punctuation in a Latin spelling is optional.
func Query(token string) (full, initials string) {
	var latin, han, separator bool
	for _, r := range token {
		switch {
		case IsHan(r):
			han = true
		case r >= 'a' && r <= 'z':
			latin = true
		case !unicode.IsDigit(r):
			separator = true
		}
	}
	if !han && !separator {
		return token, token
	}
	if !latin {
		return "", ""
	}
	keys := Read(token)
	return keys.Full, keys.Initials
}

// MatchesHan keeps the characters already committed by the IME literal.
// Check only phonetic hits, in the same field that provided the reading.
func MatchesHan(token, field string) bool {
	for _, r := range token {
		if !IsHan(r) {
			continue
		}
		i := strings.IndexRune(field, r)
		if i < 0 {
			return false
		}
		field = field[i+utf8.RuneLen(r):]
	}
	return true
}

// HasHan reports whether text contains a Han character.
func HasHan(text string) bool {
	for _, r := range text {
		if IsHan(r) {
			return true
		}
	}
	return false
}

// IsHan reports whether r is a Chinese ideograph.
func IsHan(r rune) bool {
	return r >= 0x3400 && r <= 0x4DBF || r >= 0x4E00 && r <= 0x9FFF
}
