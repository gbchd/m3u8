package m3u8

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// MediaPlaylist lists segments. EXTM3U is always written first.
type MediaPlaylist struct {
	Version               int            // EXT-X-VERSION
	IndependentSegments   bool           // EXT-X-INDEPENDENT-SEGMENTS
	Start                 *Start         // EXT-X-START
	Defines               []Define       // EXT-X-DEFINE
	TargetDuration        time.Duration  // EXT-X-TARGETDURATION, whole seconds, required
	MediaSequence         *uint64        // EXT-X-MEDIA-SEQUENCE; zero is a real value
	DiscontinuitySequence *uint64        // EXT-X-DISCONTINUITY-SEQUENCE; zero is a real value
	EndList               bool           // EXT-X-ENDLIST
	Type                  PlaylistType   // EXT-X-PLAYLIST-TYPE
	IFramesOnly           bool           // EXT-X-I-FRAMES-ONLY
	PartTarget            *time.Duration // EXT-X-PART-INF; zero is a real value
	ServerControl         *ServerControl // EXT-X-SERVER-CONTROL
	Skip                  *Skip          // EXT-X-SKIP
	DateRanges            []DateRange    // EXT-X-DATERANGE
	UnknownTags           []string       // before the first segment tag

	Segments []Segment
	// Pending holds the segment tags and unknown tags after the last URI,
	// such as the parts of a live segment that is not finished yet.
	// Its URI, Duration and Title are not used.
	Pending *Segment

	PreloadHints     []PreloadHint     // EXT-X-PRELOAD-HINT
	RenditionReports []RenditionReport // EXT-X-RENDITION-REPORT
}

// PlaylistType is the value of EXT-X-PLAYLIST-TYPE.
type PlaylistType string

// The playlist types of the spec.
const (
	PlaylistTypeEvent PlaylistType = "EVENT"
	PlaylistTypeVOD   PlaylistType = "VOD"
)

// ServerControl is EXT-X-SERVER-CONTROL.
type ServerControl struct {
	CanSkipUntil      *time.Duration // zero is a real value
	CanSkipDateRanges bool
	HoldBack          *time.Duration // zero is a real value
	PartHoldBack      *time.Duration // zero is a real value
	CanBlockReload    bool
}

func (*MediaPlaylist) isPlaylist() {}

type mediaParser struct {
	playlist   MediaPlaylist
	extInfs    int     // count of EXTINF lines, which is the size of Segments
	segment    Segment // waits for its URI line
	inSegments bool    // after the first segment tag
	infLine    int     // EXTINF that waits for its URI line, or 0
}

// countExtInfs counts the lines that start with #EXTINF:. The first line of a
// playlist is not one. Counting "\n#EXTINF:" is slower, because every line has a \n.
func countExtInfs(data string) int {
	const tag = "#EXTINF:"
	n := 0
	for {
		i := strings.Index(data, tag)
		if i < 0 {
			return n
		}
		if i > 0 && data[i-1] == '\n' {
			n++
		}
		data = data[i+len(tag):]
	}
}

func (p *mediaParser) parseURI(l *line, vars variables) error {
	if err := checkURI(l.uri, vars); err != nil {
		return err
	}
	if p.infLine == 0 {
		return errors.New("segment has no EXTINF") // Section 4.4.4.1
	}
	m := &p.playlist
	p.segment.URI = l.uri
	if m.Segments == nil {
		m.Segments = make([]Segment, 0, p.extInfs)
	}
	m.Segments = append(m.Segments, p.segment)
	p.segment, p.infLine = Segment{}, 0
	return m.checkByteRange(len(m.Segments) - 1)
}

func (p *mediaParser) parseTag(l *line, a *attributeReader) error {
	if !l.segment {
		if err := p.checkPlace(l.name); err != nil {
			return err
		}
		return p.playlist.parseTag(l, a)
	}
	p.inSegments = true
	if l.name == "EXTINF" {
		if p.infLine != 0 {
			return fmt.Errorf("EXTINF on line %d has no URI line", p.infLine)
		}
		p.infLine = l.num
	}
	return p.segment.parseTag(l, a)
}

// checkPlace checks that a sequence tag does not come too late (Sections 4.4.3.2
// and 4.4.3.3). A segment has ended only after its URI line.
func (p *mediaParser) checkPlace(name string) error {
	switch {
	case name != "EXT-X-MEDIA-SEQUENCE" && name != "EXT-X-DISCONTINUITY-SEQUENCE":
		return nil
	case len(p.playlist.Segments) > 0:
		return fmt.Errorf("%s is after a segment", name)
	case name == "EXT-X-DISCONTINUITY-SEQUENCE" && p.segment.Discontinuities > 0:
		return fmt.Errorf("%s is after EXT-X-DISCONTINUITY", name)
	}
	return nil
}

func (p *mediaParser) parseUnknownTag(l *line) {
	list := &p.playlist.UnknownTags
	if p.inSegments {
		list = &p.segment.UnknownTags
	}
	*list = append(*list, l.raw)
}

func (p *mediaParser) finish(h header) (Playlist, error) {
	m, pending := &p.playlist, &p.segment
	if p.infLine != 0 {
		return nil, &ParseError{p.infLine, errors.New("EXTINF has no URI line")}
	}
	if m.TargetDuration == 0 {
		return nil, &ParseError{1, errors.New("EXT-X-TARGETDURATION is missing")} // Section 4.4.3.1
	}
	// If nothing but unknown tags is left and there are no segments, no
	// segment tag would be written before them.
	if len(m.Segments) == 0 && pending.hasNoTags() {
		m.UnknownTags = append(m.UnknownTags, pending.UnknownTags...)
		pending.UnknownTags = nil
	}
	if !pending.hasNoTags() || pending.UnknownTags != nil {
		m.Pending = pending
	}
	m.Version, m.IndependentSegments, m.Start, m.Defines = h.version, h.independentSegments, h.start, h.defines
	return m, nil
}

// parseTag reads a media tag that does not belong to a segment.
func (m *MediaPlaylist) parseTag(l *line, a *attributeReader) error {
	var err error
	switch l.name {
	case "EXT-X-TARGETDURATION":
		m.TargetDuration, err = parseTargetDuration(l.value)
	case "EXT-X-MEDIA-SEQUENCE":
		m.MediaSequence, err = parseSequence(l.value)
	case "EXT-X-DISCONTINUITY-SEQUENCE":
		m.DiscontinuitySequence, err = parseSequence(l.value)
	case "EXT-X-ENDLIST":
		m.EndList = true
	case "EXT-X-PLAYLIST-TYPE":
		m.Type = PlaylistType(l.value)
		err = m.Type.check()
	case "EXT-X-I-FRAMES-ONLY":
		m.IFramesOnly = true
	case "EXT-X-PART-INF":
		m.PartTarget, err = parsePartInf(a.read(l.value))
	case "EXT-X-SERVER-CONTROL":
		m.ServerControl, err = parseServerControl(a.read(l.value))
	case "EXT-X-SKIP":
		m.Skip, err = parseSkip(a.read(l.value))
		// The skipped segments are the oldest ones (Section 6.2.5.1).
		if err == nil && m.Skip.SkippedSegments > 0 && len(m.Segments) > 0 {
			err = errors.New("EXT-X-SKIP is after a segment")
		}
	case "EXT-X-DATERANGE":
		err = appendTag(&m.DateRanges, l, a, parseDateRange)
	case "EXT-X-PRELOAD-HINT":
		var h PreloadHint
		if h, err = parsePreloadHint(a.read(l.value)); err == nil {
			m.addPreloadHint(h)
		}
	case "EXT-X-RENDITION-REPORT":
		err = appendTag(&m.RenditionReports, l, a, parseRenditionReport)
	}
	return err
}

func parseSequence(value string) (*uint64, error) {
	n, err := parseInteger(value)
	return &n, err
}

func parseTargetDuration(value string) (time.Duration, error) {
	n, err := parseInteger(value)
	if err != nil {
		return 0, err
	}
	if n == 0 || n > uint64(math.MaxInt64/time.Second) {
		return 0, fmt.Errorf("target duration %q is out of range", value)
	}
	return time.Duration(n) * time.Second, nil
}

func (t PlaylistType) check() error {
	if t != PlaylistTypeEvent && t != PlaylistTypeVOD {
		return fmt.Errorf("playlist type %q is not EVENT or VOD", string(t))
	}
	return nil
}

func parsePartInf(a *attributeReader) (*time.Duration, error) {
	a.require("PART-TARGET")
	d := a.optionalDuration("PART-TARGET")
	if err := a.finish(); err != nil {
		return nil, err
	}
	return d, nil
}

// parseServerControl returns nil if the tag says nothing beyond the defaults.
func parseServerControl(a *attributeReader) (*ServerControl, error) {
	s := ServerControl{
		CanSkipUntil:      a.optionalDuration("CAN-SKIP-UNTIL"),
		CanSkipDateRanges: a.yes("CAN-SKIP-DATERANGES"),
		HoldBack:          a.optionalDuration("HOLD-BACK"),
		PartHoldBack:      a.optionalDuration("PART-HOLD-BACK"),
		CanBlockReload:    a.yes("CAN-BLOCK-RELOAD"),
	}
	if err := a.finish(); err != nil {
		return nil, err
	}
	if s == (ServerControl{}) {
		return nil, nil
	}
	return &s, s.check()
}

// check applies Section 4.4.3.8.
func (s ServerControl) check() error {
	if s.CanSkipDateRanges && (s.CanSkipUntil == nil || *s.CanSkipUntil == 0) {
		return errors.New("CAN-SKIP-DATERANGES needs CAN-SKIP-UNTIL")
	}
	return nil
}

// checkByteRange checks that a range without an offset continues a range of
// the same resource (Section 4.4.4.2). In a delta update, the segment before
// the first one can be skipped, so it cannot be checked (Section 6.2.5.1).
func (m *MediaPlaylist) checkByteRange(i int) error {
	s := &m.Segments[i]
	skipped := i == 0 && m.Skip != nil && m.Skip.SkippedSegments > 0
	if s.ByteRange == nil || s.ByteRange.Offset != nil || skipped {
		return nil
	}
	if i == 0 || m.Segments[i-1].ByteRange == nil || !sameResource(m.Segments[i-1].URI, s.URI) {
		return errors.New("byte range has no offset and does not follow a byte range of the same resource")
	}
	return nil
}

// MarshalText writes the playlist. It returns an error if a value cannot be
// written as valid playlist text.
func (m *MediaPlaylist) MarshalText() ([]byte, error) {
	w := writer{buf: newBuffer(m.minSize())}
	w.header(header{m.Version, m.IndependentSegments, m.Start, m.Defines}, true)
	w.mediaTags(m)
	if m.Skip != nil {
		w.skip(m.Skip)
	}
	w.items("DateRanges", len(m.DateRanges), func(i int) { w.dateRange(&m.DateRanges[i]) })
	w.unknownTags(m.UnknownTags)
	w.items("Segments", len(m.Segments), func(i int) {
		w.fail(m.checkByteRange(i))
		w.segment(&m.Segments[i])
	})
	if m.Pending != nil && w.err == nil {
		w.segmentTags(m.Pending)
		w.unknownTags(m.Pending.UnknownTags)
		if w.err != nil {
			w.err = fmt.Errorf("pending segment: %w", w.err)
		}
	}
	w.items("PreloadHints", len(m.PreloadHints), func(i int) { w.preloadHint(&m.PreloadHints[i]) })
	w.items("RenditionReports", len(m.RenditionReports), func(i int) { w.renditionReport(m.RenditionReports[i]) })
	if m.EndList {
		w.flag("EXT-X-ENDLIST")
	}
	return w.bytes()
}

// minSize returns a length that the text is never below.
func (m *MediaPlaylist) minSize() int {
	n := len("#EXTM3U\n#EXT-X-TARGETDURATION:1\n") + linesSize(m.UnknownTags)
	for i := range m.DateRanges {
		n += m.DateRanges[i].minSize()
	}
	for i := range m.Segments {
		s := &m.Segments[i]
		n += len("#EXTINF:1,\n\n") + len(s.URI) + len(s.Title) + s.minTagsSize()
	}
	if m.Pending != nil {
		n += m.Pending.minTagsSize()
	}
	return n
}

// mediaTags writes the tags of Section 4.4.3 except EXT-X-ENDLIST.
func (w *writer) mediaTags(m *MediaPlaylist) {
	if m.TargetDuration < time.Second || m.TargetDuration%time.Second != 0 {
		w.fail(errors.New("target duration is not a whole number of seconds, 1 or more"))
	}
	w.startTag("EXT-X-TARGETDURATION")
	w.buf = appendDuration(w.buf, m.TargetDuration)
	w.endLine()
	if m.MediaSequence != nil {
		w.integerTag("EXT-X-MEDIA-SEQUENCE", *m.MediaSequence)
	}
	if m.DiscontinuitySequence != nil {
		w.integerTag("EXT-X-DISCONTINUITY-SEQUENCE", *m.DiscontinuitySequence)
	}
	if m.Type != "" {
		w.fail(m.Type.check())
		w.startTag("EXT-X-PLAYLIST-TYPE")
		w.line(string(m.Type))
	}
	if m.IFramesOnly {
		w.flag("EXT-X-I-FRAMES-ONLY")
	}
	if m.PartTarget != nil {
		a := w.attributes("EXT-X-PART-INF")
		a.requiredDuration("PART-TARGET", *m.PartTarget)
		a.finish()
	}
	if m.ServerControl != nil && *m.ServerControl != (ServerControl{}) {
		w.serverControl(m.ServerControl)
	}
}

func (w *writer) serverControl(s *ServerControl) {
	w.fail(s.check())
	a := w.attributes("EXT-X-SERVER-CONTROL")
	a.optionalDuration("CAN-SKIP-UNTIL", s.CanSkipUntil)
	a.yes("CAN-SKIP-DATERANGES", s.CanSkipDateRanges)
	a.optionalDuration("HOLD-BACK", s.HoldBack)
	a.optionalDuration("PART-HOLD-BACK", s.PartHoldBack)
	a.yes("CAN-BLOCK-RELOAD", s.CanBlockReload)
	a.finish()
}
