package m3u8

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Segment is a URI line and the tags written between it and the previous URI.
type Segment struct {
	URI      string
	Duration time.Duration // EXTINF
	Title    string        // EXTINF

	Discontinuities uint64     // EXT-X-DISCONTINUITY; each one counts (Section 6.2.1)
	ProgramDateTime time.Time  // EXT-X-PROGRAM-DATE-TIME
	Gap             bool       // EXT-X-GAP
	ByteRange       *ByteRange // EXT-X-BYTERANGE

	// These stay in force for later segments, but are stored only where
	// they are written. A key covers a map only if it comes before that map
	// (Section 4.4.4.4), so the order is kept.
	KeysBeforeMap []Key   // EXT-X-KEY; needs Map
	Map           *Map    // EXT-X-MAP
	Keys          []Key   // EXT-X-KEY
	Bitrate       *uint64 // EXT-X-BITRATE, kilobits per second; zero is a real value

	Parts []Part // EXT-X-PART

	// Ad break tags outside rfc8216bis (see cue.go).
	CueIn       *CueIn       // EXT-X-CUE-IN
	CueOut      *CueOut      // EXT-X-CUE-OUT
	CueOutCont  *CueOutCont  // EXT-X-CUE-OUT-CONT
	OATCLS      *OATCLS      // EXT-OATCLS-SCTE35
	SCTE35      []SCTE35     // EXT-X-SCTE35 (Adobe), in order
	SplicePoint *SplicePoint // EXT-X-SPLICEPOINT-SCTE35

	UnknownTags []string
}

// Map is EXT-X-MAP.
type Map struct {
	URI       string
	ByteRange *ByteRange // Offset or Text is required here
}

// Part is EXT-X-PART.
type Part struct {
	URI         string
	Duration    time.Duration
	Independent bool
	ByteRange   *ByteRange
	Gap         bool
}

// beforeParts lists the tags that also apply to the first part of a segment, so
// they must come before it (Section 4.4.4.9). EXT-X-PROGRAM-DATE-TIME must too,
// but it is accepted after a part: it dates the segment, whose start is the start
// of its first part, wherever it is written. MarshalText writes it before the
// parts. The tags here would change how the earlier parts are read.
var beforeParts = []string{"EXT-X-DISCONTINUITY", "EXT-X-KEY", "EXT-X-MAP"}

func (s *Segment) parseTag(l *line, a *attributeReader) error {
	var err error
	switch l.name {
	case "EXTINF":
		s.Duration, s.Title, err = parseExtInf(l.value)
	case "EXT-X-BYTERANGE":
		if s.ByteRange != nil {
			return errors.New("segment has two EXT-X-BYTERANGE tags")
		}
		s.ByteRange, err = parseByteRange(l.value)
	case "EXT-X-DISCONTINUITY":
		s.Discontinuities++
	case "EXT-X-KEY":
		err = appendTag(&s.Keys, l, a, parseSegmentKey)
	case "EXT-X-MAP":
		var m *Map
		if m, err = parseMap(a.read(l.value)); err == nil {
			s.setMap(m)
		}
	case "EXT-X-PROGRAM-DATE-TIME":
		if !s.ProgramDateTime.IsZero() {
			return errors.New("segment has two EXT-X-PROGRAM-DATE-TIME tags")
		}
		s.ProgramDateTime, err = parseDate(l.value)
	case "EXT-X-GAP":
		s.Gap = true
	case "EXT-X-BITRATE":
		var n uint64
		if n, err = parseInteger(l.value); err == nil {
			s.Bitrate = &n
		}
	case "EXT-X-PART":
		err = appendTag(&s.Parts, l, a, parsePart)
	case "EXT-X-CUE-IN", "EXT-X-CUE-OUT", "EXT-X-CUE-OUT-CONT", "EXT-OATCLS-SCTE35", "EXT-X-SCTE35", "EXT-X-SPLICEPOINT-SCTE35":
		err = s.parseCueTag(l)
	}
	if err == nil && len(s.Parts) > 0 && slices.Contains(beforeParts, l.name) {
		return fmt.Errorf("%s is after a part of the same segment", l.name)
	}
	return err
}

// hasNoTags reports whether nothing but UnknownTags is set. It must check every
// other field, so add new ones here.
func (s *Segment) hasNoTags() bool {
	return s.URI == "" && s.Duration == 0 && s.Title == "" && s.Discontinuities == 0 &&
		s.ProgramDateTime.IsZero() && !s.Gap && s.ByteRange == nil && s.KeysBeforeMap == nil && s.Map == nil &&
		s.Keys == nil && s.Bitrate == nil && s.Parts == nil && s.CueIn == nil && s.CueOut == nil &&
		s.CueOutCont == nil && s.OATCLS == nil && s.SCTE35 == nil && s.SplicePoint == nil
}

// setMap replaces an earlier map of the segment, because that one applies to no
// segment (Section 4.4.4.5).
func (s *Segment) setMap(m *Map) {
	s.Map = m
	s.KeysBeforeMap = append(s.KeysBeforeMap, s.Keys...)
	s.Keys = nil
}

func parseExtInf(value string) (time.Duration, string, error) {
	seconds, title, found := strings.Cut(value, ",")
	if !found {
		return 0, "", errors.New("EXTINF has no comma after the duration")
	}
	// A title made only of whitespace counts as missing (Section 4.4.4.1).
	if strings.TrimSpace(title) == "" {
		title = ""
	}
	d, err := parseDuration(seconds)
	return d, title, err
}

func parseMap(a *attributeReader) (*Map, error) {
	a.require("URI")
	m := Map{URI: a.quoted("URI"), ByteRange: a.byteRange("BYTERANGE")}
	if err := a.finish(); err != nil {
		return nil, err
	}
	return &m, m.check()
}

// check applies Section 4.4.4.5.
func (m Map) check() error {
	if m.ByteRange != nil && m.ByteRange.Offset == nil && m.ByteRange.Text == "" {
		return errors.New("byte range of a map has no offset")
	}
	return nil
}

func parsePart(a *attributeReader) (Part, error) {
	a.require("URI", "DURATION")
	p := Part{
		URI:         a.quoted("URI"),
		Duration:    a.duration("DURATION"),
		Independent: a.yes("INDEPENDENT"),
		ByteRange:   a.byteRange("BYTERANGE"),
		Gap:         a.yes("GAP"),
	}
	return p, a.finish()
}

func (w *writer) segment(s *Segment) {
	w.segmentTags(s)
	if s.Duration < 0 {
		w.fail(errors.New("EXTINF duration is negative"))
	}
	w.startTag("EXTINF")
	w.buf = appendDuration(w.buf, s.Duration)
	w.buf = append(w.buf, ',')
	w.line(s.Title)
	w.unknownTags(s.UnknownTags)
	w.uri(s.URI)
}

// segmentTags writes the segment tags other than EXTINF. The tags that also
// apply to the first part come before the parts (Section 4.4.4.9). The ad break
// tags outside the spec come last.
func (w *writer) segmentTags(s *Segment) {
	for range s.Discontinuities {
		w.flag("EXT-X-DISCONTINUITY")
	}
	if s.Map != nil {
		for _, k := range s.KeysBeforeMap {
			w.key("EXT-X-KEY", k)
		}
		w.initMap(s.Map)
	} else if len(s.KeysBeforeMap) > 0 {
		w.fail(errors.New("KeysBeforeMap needs Map"))
	}
	for _, k := range s.Keys {
		w.key("EXT-X-KEY", k)
	}
	if !s.ProgramDateTime.IsZero() {
		w.startTag("EXT-X-PROGRAM-DATE-TIME")
		w.date(s.ProgramDateTime)
		w.endLine()
	}
	if s.Bitrate != nil {
		w.integerTag("EXT-X-BITRATE", *s.Bitrate)
	}
	for i := range s.Parts {
		w.part(&s.Parts[i])
	}
	if s.Gap {
		w.flag("EXT-X-GAP")
	}
	if s.ByteRange != nil {
		// Only quoted-strings can use variables (Section 4.3).
		if s.ByteRange.Text != "" {
			w.fail(errors.New("EXT-X-BYTERANGE cannot use a variable"))
		}
		w.startTag("EXT-X-BYTERANGE")
		w.buf = appendByteRange(w.buf, s.ByteRange)
		w.endLine()
	}
	w.cueTags(s)
}

// minTagsSize returns a length that the text of the tags other than EXTINF is
// never below.
func (s *Segment) minTagsSize() int {
	n := linesSize(s.UnknownTags)
	if s.Discontinuities != 0 {
		n += len("#EXT-X-DISCONTINUITY\n")
	}
	if s.Map != nil {
		for i := range s.KeysBeforeMap {
			n += s.KeysBeforeMap[i].minSize()
		}
		n += len("#EXT-X-MAP:URI=\"\"\n") + len(s.Map.URI)
	}
	for i := range s.Keys {
		n += s.Keys[i].minSize()
	}
	if !s.ProgramDateTime.IsZero() {
		n += len("#EXT-X-PROGRAM-DATE-TIME:2000-01-01T00:00:00.000Z\n")
	}
	if s.Bitrate != nil {
		n += len("#EXT-X-BITRATE:1\n")
	}
	for i := range s.Parts {
		p := &s.Parts[i]
		n += len("#EXT-X-PART:URI=\"\",DURATION=1\n") + len(p.URI)
		if p.Duration%time.Second != 0 {
			n += len(".1")
		}
		if p.Independent {
			n += len(",INDEPENDENT=YES")
		}
		if p.ByteRange != nil {
			n += max(len(`,BYTERANGE="1"`), len(p.ByteRange.Text))
		}
	}
	if s.ByteRange != nil {
		n += len("#EXT-X-BYTERANGE:1\n")
	}
	return n + s.cueTagsSize()
}

func (w *writer) initMap(m *Map) {
	w.fail(m.check())
	a := w.attributes("EXT-X-MAP")
	a.requiredQuoted("URI", m.URI)
	a.byteRange("BYTERANGE", m.ByteRange)
	a.finish()
}

func (w *writer) part(p *Part) {
	a := w.attributes("EXT-X-PART")
	a.requiredQuoted("URI", p.URI)
	a.requiredDuration("DURATION", p.Duration)
	a.yes("INDEPENDENT", p.Independent)
	a.byteRange("BYTERANGE", p.ByteRange)
	a.yes("GAP", p.Gap)
	a.finish()
}
