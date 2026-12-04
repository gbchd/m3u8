package m3u8

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// MediaType is the TYPE of a Rendition.
type MediaType string

// The media types of the spec.
const (
	MediaTypeAudio          MediaType = "AUDIO"
	MediaTypeVideo          MediaType = "VIDEO"
	MediaTypeSubtitles      MediaType = "SUBTITLES"
	MediaTypeClosedCaptions MediaType = "CLOSED-CAPTIONS"
)

var mediaTypes = []MediaType{MediaTypeAudio, MediaTypeVideo, MediaTypeSubtitles, MediaTypeClosedCaptions}

// Rendition is EXT-X-MEDIA.
type Rendition struct {
	Type              MediaType
	URI               string
	GroupID           string
	Language          string
	AssocLanguage     string
	Name              string
	StableRenditionID string
	Default           bool
	AutoSelect        bool
	Forced            bool
	InstreamID        string
	BitDepth          uint64
	SampleRate        uint64
	Characteristics   []string
	Channels          string
}

// isCaptionID allows CC1 to CC4 and SERVICE1 to SERVICE63 (Section 4.4.6.1). It is
// used with matches, so \x00 stands for a variable.
//
// ponytail: with a variable, isCaptionID and isChannels check little more than
// the characters around it. Resolve variables first to check the rest.
func isCaptionID(s string) bool {
	if n, ok := strings.CutPrefix(s, "CC"); ok && len(n) == 1 && '1' <= n[0] && n[0] <= '4' {
		return true
	}
	n, ok := strings.CutPrefix(s, "SERVICE")
	switch {
	case ok && len(n) == 1 && '1' <= n[0] && n[0] <= '9':
		return true
	case ok && len(n) == 2 && isDigit(n[0]) && isDigit(n[1]) && "10" <= n && n <= "63":
		return true
	}
	return strings.IndexByte(s, 0) >= 0
}

// isStableID allows a variable anywhere, as matches writes it.
func isStableID(s string) bool {
	return allBytes(s, func(c byte) bool {
		return isLetter(c) || isDigit(c) || strings.IndexByte("+/=._-\x00", c) >= 0
	})
}

// isInstreamID allows a variable anywhere, as matches writes it.
func isInstreamID(s string) bool {
	return allBytes(s, func(c byte) bool { return isLetter(c) || isDigit(c) || c == '.' || c == '\x00' })
}

// isChannels applies Section 4.4.6.1. The list after the count can be empty only
// if it is the last one. Later lists can be empty. With a variable, only the
// characters are checked.
func isChannels(s string) bool {
	if strings.IndexByte(s, 0) >= 0 {
		return allBytes(s, func(c byte) bool { return isLabelByte(c) || c == ',' || c == '/' || c == 0 })
	}
	count, rest, _ := strings.Cut(s, "/")
	if count == "" || !allBytes(count, isDigit) {
		return false
	}
	if rest == "" {
		return true
	}
	first := true
	for list := range strings.SplitSeq(rest, "/") {
		if list != "" || first {
			for entry := range strings.SplitSeq(list, ",") {
				if entry == "" || !allBytes(entry, isLabelByte) {
					return false
				}
			}
		}
		first = false
	}
	return true
}

// forbidden lists the attributes that a rendition of type t must not have
// (Section 4.4.6.1).
func (t MediaType) forbidden() []string {
	switch t {
	case MediaTypeAudio:
		return []string{"FORCED"}
	case MediaTypeSubtitles:
		return []string{"BIT-DEPTH", "SAMPLE-RATE", "CHANNELS"}
	case MediaTypeClosedCaptions:
		return []string{"URI", "FORCED", "BIT-DEPTH", "SAMPLE-RATE", "CHANNELS"}
	default:
		return []string{"FORCED", "BIT-DEPTH", "SAMPLE-RATE", "CHANNELS"}
	}
}

func parseRendition(a *attributeReader) (Rendition, error) {
	a.require("TYPE", "GROUP-ID", "NAME")
	r := Rendition{
		Type:              a.enum("TYPE", mediaTypes...),
		URI:               a.quoted("URI"),
		GroupID:           a.quoted("GROUP-ID"),
		Language:          a.quoted("LANGUAGE"),
		AssocLanguage:     a.quoted("ASSOC-LANGUAGE"),
		Name:              a.quoted("NAME"),
		StableRenditionID: a.quoted("STABLE-RENDITION-ID"),
		Default:           a.yes("DEFAULT"),
		AutoSelect:        a.yes("AUTOSELECT"),
		Forced:            a.yes("FORCED"),
		InstreamID:        a.quoted("INSTREAM-ID"),
		BitDepth:          a.integer("BIT-DEPTH"),
		SampleRate:        a.integer("SAMPLE-RATE"),
		Characteristics:   a.entries("CHARACTERISTICS"),
		Channels:          a.quoted("CHANNELS"),
	}
	forbidden := r.Type.forbidden()
	if !r.Forced {
		// Section 4.4.6.1 allows FORCED only for subtitles, but NO means the same
		// as leaving it out. It is not written.
		forbidden = slices.DeleteFunc(forbidden, func(name string) bool { return name == "FORCED" })
	}
	a.forbid(forbidden...)
	if r.Default && !r.AutoSelect && a.has("AUTOSELECT") {
		// AUTOSELECT may be missing, but not NO.
		a.fail("AUTOSELECT", errors.New("must be YES when DEFAULT is YES"))
	}
	if err := a.finish(); err != nil {
		return Rendition{}, err
	}
	return r, r.check()
}

// check applies Sections 4.4.6.1 and 4.4.6.2.1.
func (r *Rendition) check() error {
	if r.Type == MediaTypeSubtitles && r.URI == "" {
		return errors.New("subtitles have no URI")
	}
	if r.Type == MediaTypeClosedCaptions && !matches(isCaptionID, r.InstreamID) {
		return fmt.Errorf("invalid INSTREAM-ID %q for closed captions", r.InstreamID)
	}
	// The count of channels is a decimal-integer.
	count, _, _ := strings.Cut(r.Channels, "/")
	if count != "" && !hasVariable(count) {
		if _, err := parseInteger(count); err != nil {
			return fmt.Errorf("CHANNELS: %w", err)
		}
	}
	if err := checkPattern("STABLE-RENDITION-ID", isStableID, r.StableRenditionID); err != nil {
		return err
	}
	if err := checkPattern("INSTREAM-ID", isInstreamID, r.InstreamID); err != nil {
		return err
	}
	return checkPattern("CHANNELS", isChannels, r.Channels)
}

// has reports whether r has an attribute that forbidden can list.
func (r *Rendition) has(name string) bool {
	switch name {
	case "URI":
		return r.URI != ""
	case "FORCED":
		return r.Forced
	case "BIT-DEPTH":
		return r.BitDepth != 0
	case "SAMPLE-RATE":
		return r.SampleRate != 0
	default:
		return r.Channels != ""
	}
}

func (r *Rendition) minSize() int {
	n := len("#EXT-X-MEDIA:TYPE=,GROUP-ID=\"\",NAME=\"\"\n") + len(r.Type) + len(r.GroupID) + len(r.Name) +
		attributeSize("URI", r.URI) + attributeSize("LANGUAGE", r.Language) + attributeSize("ASSOC-LANGUAGE", r.AssocLanguage) +
		attributeSize("STABLE-RENDITION-ID", r.StableRenditionID) + attributeSize("INSTREAM-ID", r.InstreamID) +
		entriesSize("CHARACTERISTICS", r.Characteristics) + attributeSize("CHANNELS", r.Channels)
	if r.Default {
		n += len(",DEFAULT=YES")
	}
	if r.AutoSelect {
		n += len(",AUTOSELECT=YES")
	}
	return n
}

func (w *writer) rendition(r *Rendition) {
	w.fail(r.check())
	a := w.attributes("EXT-X-MEDIA")
	a.requiredEnum("TYPE", r.Type, mediaTypes...)
	a.quoted("URI", r.URI)
	a.requiredQuoted("GROUP-ID", r.GroupID)
	a.quoted("LANGUAGE", r.Language)
	a.quoted("ASSOC-LANGUAGE", r.AssocLanguage)
	a.requiredQuoted("NAME", r.Name)
	a.quoted("STABLE-RENDITION-ID", r.StableRenditionID)
	a.yes("DEFAULT", r.Default)
	a.yes("AUTOSELECT", r.AutoSelect)
	a.yes("FORCED", r.Forced)
	a.quoted("INSTREAM-ID", r.InstreamID)
	a.integer("BIT-DEPTH", r.BitDepth)
	a.integer("SAMPLE-RATE", r.SampleRate)
	a.entries("CHARACTERISTICS", r.Characteristics)
	a.quoted("CHANNELS", r.Channels)
	for _, name := range r.Type.forbidden() {
		if r.has(name) {
			w.fail(fmt.Errorf("%s is not allowed for type %s", name, r.Type))
		}
	}
	a.finish()
}
