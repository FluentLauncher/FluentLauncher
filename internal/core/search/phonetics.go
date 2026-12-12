package search

import (
	"strings"
	"unicode"

	gopinyin "github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
)

var normalPinyinArgs = gopinyin.NewArgs()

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

// Phonetics returns the normalized title, full pinyin, initials and acronym.
func Phonetics(text string) (title, py, initials, acronym string) {
	title = Normalize(text)
	if !HasHan(text) {
		// Most file names are Han-free: skip the per-rune pinyin pass and
		// its two slice allocations entirely.
		short := Normalize(buildAcronymASCIIOrRunes(text, nil, nil, false))
		if short != "" && short != title {
			acronym = short
		} else {
			acronym = title
		}
		return title, title, title, acronym
	}
	runes := []rune(text)
	initialPerRune := make([]byte, len(runes))
	var fullBuf, initBuf strings.Builder
	fullBuf.Grow(len(text) * 2)
	initBuf.Grow(len(runes))
	hasHan := false
	for i, r := range runes {
		if !IsHan(r) {
			fullBuf.WriteRune(r)
			initBuf.WriteRune(r)
			continue
		}
		hasHan = true
		pys := gopinyin.SinglePinyin(r, normalPinyinArgs)
		if len(pys) > 0 && len(pys[0]) > 0 {
			p := pys[0]
			fullBuf.WriteString(p)
			initBuf.WriteByte(p[0])
			initialPerRune[i] = p[0]
		}
	}
	if hasHan {
		py = Normalize(fullBuf.String())
		initials = Normalize(initBuf.String())
		acronym = buildAcronymASCIIOrRunes(text, runes, initialPerRune, true)
	} else {
		py = title
		initials = title
		acronym = buildAcronymASCIIOrRunes(text, runes, nil, false)
	}
	short := Normalize(acronym)
	switch short {
	case "", title:
		acronym = title
	case initials:
		acronym = initials
	default:
		acronym = short
	}
	return title, py, initials, acronym
}

func buildAcronymASCIIOrRunes(text string, runes []rune, initials []byte, hasHan bool) string {
	if !hasHan && isPureASCII(text) {
		var b strings.Builder
		for i := 0; i < len(text); i++ {
			c := text[i]
			if !isASCIIAlnum(c) {
				continue
			}
			prev := byte(' ')
			if i > 0 {
				prev = text[i-1]
			}
			if !isASCIIAlnum(prev) || (c >= 'A' && c <= 'Z' && prev >= 'a' && prev <= 'z') {
				b.WriteByte(c)
			}
		}
		return b.String()
	}
	if runes == nil {
		runes = []rune(text)
	}
	var b strings.Builder
	for i, r := range runes {
		if IsHan(r) {
			if hasHan && i < len(initials) && initials[i] != 0 {
				b.WriteByte(initials[i])
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			continue
		}
		prev := rune(' ')
		if i > 0 {
			prev = runes[i-1]
		}
		if !unicode.IsLetter(prev) && !unicode.IsDigit(prev) || IsHan(prev) ||
			(unicode.IsUpper(r) && unicode.IsLower(prev)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isPureASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func isASCIIAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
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

// IsHan matches the ranges the C# implementation uses.
func IsHan(r rune) bool {
	return r >= 0x3400 && r <= 0x4DBF || r >= 0x4E00 && r <= 0x9FFF
}
