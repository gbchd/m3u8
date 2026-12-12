package m3u8

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// line is a URI line or a tag.
type line struct {
	num   int
	raw   string
	uri   string // empty for a tag
	name  string // tag name, without the #
	value string // after the colon
	known bool   // findTag knows the name
	tagInfo
}

// cutLine cuts the first line off data, without its line break.
func cutLine(data string) (text, rest string) {
	if data != "" && data[0] == '\n' {
		return "", data[1:] // faster for blank lines
	}
	i := strings.IndexByte(data, '\n')
	if i < 0 {
		return data, ""
	}
	return strings.TrimSuffix(data[:i], "\r"), data[i+1:]
}

// read replaces l with a line that is not blank and not a comment.
func (l *line) read(num int, text string) error {
	*l = line{num: num, raw: text}
	if text[0] == '#' {
		return l.readTag()
	}
	l.uri = text
	return nil
}

// readTag reads a line starting with #EXT.
func (l *line) readTag() error {
	name, rest := splitTag(l.raw)
	info, known := findTag(name)
	if known && info.bare && rest != "" {
		return fmt.Errorf("unexpected %q after %s", rest, name)
	}
	if known && !info.bare && !strings.HasPrefix(rest, ":") && (!info.mayBeBare || rest != "") {
		return fmt.Errorf("%s has no value", name)
	}
	l.name, l.value, l.known, l.tagInfo = name, strings.TrimPrefix(rest, ":"), known, info
	return nil
}

// splitTag splits a line starting with #EXT at the end of the tag name. The
// rest is empty, or starts with the colon or with whitespace.
func splitTag(text string) (name, rest string) {
	text = text[1:]
	i := 0
	for i < len(text) && text[i] != ':' && text[i] != ' ' && text[i] != '\t' {
		i++
	}
	return text[:i], text[i:]
}

// checkText checks that s can be one line of a playlist (Section 4.1). Tabs
// are allowed only in EXT-X-SKIP, which separates IDs with them
// (Section 4.4.5.2).
func checkText[T string | []byte](s T) error {
	if isPrintableASCII(s) {
		return nil // most lines
	}
	return checkRunes(string(s))
}

// withoutBlankTitle returns an EXTINF line without its title if the title is only
// spaces and tabs, and the line otherwise. Parse accepts such a title, tabs included,
// although Section 4.1 allows no tab: Section 4.4.4.1 counts it as missing, and
// Apple's mediafilesegmenter ends every EXTINF with a tab. MarshalText still refuses
// a tab.
func withoutBlankTitle(s string) string {
	if !strings.HasPrefix(s, "#EXTINF:") {
		return s
	}
	i := strings.IndexByte(s, ',')
	if i < 0 || strings.Trim(s[i+1:], " \t") != "" {
		return s
	}
	return s[:i+1]
}

func checkRunes(s string) error {
	skip := strings.HasPrefix(s, "#EXT-X-SKIP:")
	control := rune(-1)
	for i, r := range s {
		if r == utf8.RuneError {
			// A bad byte is 1 long, and U+FFFD itself is 3 long.
			if _, size := utf8.DecodeRuneInString(s[i:]); size == 1 {
				return errors.New("text is not valid UTF-8") // even after a control character
			}
		}
		if control < 0 && unicode.IsControl(r) && (r != '\t' || !skip) {
			control = r
		}
	}
	if control >= 0 {
		return fmt.Errorf("control character %U is not allowed", control)
	}
	return nil
}

// isPrintableASCII reports whether every byte is from space to tilde. It checks 8
// bytes at a time. A bad byte sets the top bit of a byte in x (not ASCII), in x-low
// (below space) or in x+one (above tilde).
func isPrintableASCII[T string | []byte](s T) bool {
	const high, low, one = 0x8080808080808080, 0x2020202020202020, 0x0101010101010101
	for len(s) >= 8 {
		x := uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
			uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
		if (x|(x-low)|(x+one))&high != 0 {
			return false
		}
		s = s[8:]
	}
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}
