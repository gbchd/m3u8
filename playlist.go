package m3u8

import (
	"encoding"
	"errors"
	"fmt"
	"strings"
)

// Playlist is a *MediaPlaylist or a *MultivariantPlaylist.
// MarshalText writes it as playlist text.
type Playlist interface {
	encoding.TextMarshaler
	// Validate lists the rules of the spec that the playlist breaks and that
	// Parse does not check. Each error is a *RuleError.
	//
	// An empty list does not prove that the playlist is valid. Validate leaves
	// out the rules about media files, other playlists and earlier versions of
	// this one. It does not check that text is NFC (Section 4.1), or that
	// CODECS is present when a variant names a group (Section 4.4.6.1.1).
	//
	// Validate checks the struct, so a tag or list entry that Parse ignored
	// (Section 6.3.1) counts as absent.
	Validate() []error
	isPlaylist()
}

// ParseError says which line is malformed. Line starts at 1.
type ParseError struct {
	Line int
	Err  error
}

func (e *ParseError) Error() string { return fmt.Sprintf("m3u8: line %d: %v", e.Line, e.Err) }
func (e *ParseError) Unwrap() error { return e.Err }

// Parse reads a playlist. The result is a *MediaPlaylist or a
// *MultivariantPlaylist. Malformed text returns a *ParseError.
//
// Strings in the result share the memory of the whole playlist text. Use
// strings.Clone to keep one of them for longer.
func Parse(data []byte) (Playlist, error) {
	rest := string(data)
	if strings.HasPrefix(rest, "\ufeff") {
		return nil, &ParseError{1, errors.New("byte order mark is not allowed")}
	}
	if text, _ := cutLine(rest); text != "#EXTM3U" {
		return nil, &ParseError{1, errors.New("first line is not #EXTM3U")}
	}
	kind, first := findKind(rest)
	var a attributeReader
	h := headerParser{media: kind == kindMedia}
	var b bodyParser
	if kind == kindMedia {
		b = &mediaParser{extInfs: countExtInfs(rest)}
	} else {
		// A playlist without tags of either kind is an empty multivariant
		// playlist (Section 4.1).
		b = &multivariantParser{empty: kind == kindAny}
	}
	// If there are several errors, the first one from checkText or line.read is returned. If
	// there is none, it is a tag of the wrong kind, and then one from parseLine.
	var kindErr, lineErr error
	var l line // holds each line in turn, so nothing may keep a pointer to it
	for num := 1; rest != ""; num++ {
		var text string
		text, rest = cutLine(rest)
		if text == "" {
			continue
		}
		if err := checkText(text); err != nil {
			if err = checkText(withoutBlankTitle(text)); err != nil {
				return nil, &ParseError{num, err}
			}
		}
		if text[0] == '#' && !strings.HasPrefix(text, "#EXT") {
			continue // a comment
		}
		if err := l.read(num, text); err != nil {
			return nil, &ParseError{num, err}
		}
		if kindErr != nil {
			continue
		}
		// A playlist must not have tags of both kinds (Section 4.4.6).
		if l.kind != kindAny && l.kind != kind {
			kindErr = &ParseError{num, fmt.Errorf("%s and %s cannot be in the same playlist", first, l.name)}
			continue
		}
		if lineErr != nil {
			continue
		}
		if err := parseLine(&l, &a, &h, b); err != nil && !errors.Is(err, errIgnoreTag) {
			lineErr = &ParseError{num, err}
		}
	}
	if kindErr != nil {
		return nil, kindErr
	}
	if lineErr != nil {
		return nil, lineErr
	}
	return b.finish(h.header)
}

// bodyParser reads the lines that mean something in only one kind of playlist.
type bodyParser interface {
	parseURI(*line, variables) error
	parseTag(*line, *attributeReader) error // a known tag that is not a shared one
	parseUnknownTag(*line)
	finish(header) (Playlist, error)
}

func parseLine(l *line, a *attributeReader, h *headerParser, b bodyParser) error {
	if l.uri != "" {
		return b.parseURI(l, a.vars)
	}
	if err := h.checkOnce(l); err != nil {
		return err
	}
	switch {
	case !l.known:
		b.parseUnknownTag(l)
		return nil
	case l.kind == kindAny:
		return h.parseTag(l, a)
	default:
		return b.parseTag(l, a)
	}
}

// appendTag parses the value of a tag and appends the result to list.
func appendTag[T any](list *[]T, l *line, a *attributeReader, parse func(*attributeReader) (T, error)) error {
	v, err := parse(a.read(l.value))
	if err == nil {
		*list = append(*list, v)
	}
	return err
}
