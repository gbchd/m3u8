package m3u8

import (
	"errors"
	"fmt"
)

// MultivariantPlaylist lists the versions of a presentation.
type MultivariantPlaylist struct {
	Version             int              // EXT-X-VERSION
	IndependentSegments bool             // EXT-X-INDEPENDENT-SEGMENTS
	Start               *Start           // EXT-X-START
	Defines             []Define         // EXT-X-DEFINE
	Renditions          []Rendition      // EXT-X-MEDIA
	Variants            []Variant        // EXT-X-STREAM-INF
	IFrameVariants      []IFrameVariant  // EXT-X-I-FRAME-STREAM-INF
	SessionData         []SessionData    // EXT-X-SESSION-DATA
	SessionKeys         []Key            // EXT-X-SESSION-KEY
	ContentSteering     *ContentSteering // EXT-X-CONTENT-STEERING
	UnknownTags         []string
}

// SessionData is EXT-X-SESSION-DATA. It sets exactly one of Value and URI.
type SessionData struct {
	DataID   string
	Value    string
	URI      string
	Format   SessionDataFormat
	Language string
}

// SessionDataFormat is the FORMAT of a SessionData.
type SessionDataFormat string

// The session data formats of the spec.
const (
	SessionDataJSON SessionDataFormat = "JSON"
	SessionDataRaw  SessionDataFormat = "RAW"
)

// ContentSteering is EXT-X-CONTENT-STEERING.
type ContentSteering struct {
	ServerURI string
	PathwayID string
}

func (*MultivariantPlaylist) isPlaylist() {}

type multivariantParser struct {
	empty       bool // no tag belongs to only this kind of playlist
	playlist    MultivariantPlaylist
	variantLine int  // EXT-X-STREAM-INF that waits for its URI line, or 0
	ignoreURI   bool // the EXT-X-STREAM-INF before the URI line was ignored
}

func (p *multivariantParser) parseURI(l *line, vars variables) error {
	if p.ignoreURI {
		// Not even checked (Section 6.3.1).
		p.ignoreURI = false
		return nil
	}
	if err := checkURI(l.uri, vars); err != nil {
		return err
	}
	switch {
	case p.variantLine != 0:
		list := p.playlist.Variants
		list[len(list)-1].URI = l.uri
		p.variantLine = 0
	case !p.empty:
		return errors.New("URI line has no EXT-X-STREAM-INF before it")
	}
	return nil
}

func (p *multivariantParser) parseTag(l *line, a *attributeReader) error {
	if l.name != "EXT-X-STREAM-INF" {
		return p.playlist.parseTag(l, a)
	}
	if p.variantLine != 0 {
		return fmt.Errorf("EXT-X-STREAM-INF on line %d has no URI line", p.variantLine)
	}
	v, err := parseVariant(a.read(l.value))
	p.ignoreURI = errors.Is(err, errIgnoreTag)
	if err != nil {
		return err
	}
	p.playlist.Variants = append(p.playlist.Variants, v)
	p.variantLine = l.num
	return nil
}

func (p *multivariantParser) parseUnknownTag(l *line) {
	p.playlist.UnknownTags = append(p.playlist.UnknownTags, l.raw)
}

func (p *multivariantParser) finish(h header) (Playlist, error) {
	if p.variantLine != 0 {
		return nil, &ParseError{p.variantLine, errors.New("EXT-X-STREAM-INF has no URI line")}
	}
	m := &p.playlist
	m.Version, m.IndependentSegments, m.Start, m.Defines = h.version, h.independentSegments, h.start, h.defines
	return m, nil
}

// parseTag reads a multivariant tag that stands alone.
func (m *MultivariantPlaylist) parseTag(l *line, a *attributeReader) error {
	var err error
	switch l.name {
	case "EXT-X-MEDIA":
		err = appendTag(&m.Renditions, l, a, parseRendition)
	case "EXT-X-I-FRAME-STREAM-INF":
		err = appendTag(&m.IFrameVariants, l, a, parseIFrameVariant)
	case "EXT-X-SESSION-DATA":
		err = appendTag(&m.SessionData, l, a, parseSessionData)
	case "EXT-X-SESSION-KEY":
		err = appendTag(&m.SessionKeys, l, a, parseSessionKey)
	case "EXT-X-CONTENT-STEERING":
		m.ContentSteering, err = parseContentSteering(a.read(l.value))
	}
	return err
}

var sessionDataFormats = []SessionDataFormat{SessionDataJSON, SessionDataRaw}

func parseSessionData(a *attributeReader) (SessionData, error) {
	a.require("DATA-ID")
	d := SessionData{
		DataID:   a.quoted("DATA-ID"),
		Value:    a.quoted("VALUE"),
		URI:      a.quoted("URI"),
		Language: a.quoted("LANGUAGE"),
	}
	// FORMAT is ignored without a URI.
	if a.has("URI") {
		d.Format = a.enum("FORMAT", sessionDataFormats...)
	}
	if err := a.finish(); err != nil {
		return SessionData{}, err
	}
	return d, d.check()
}

// check applies Section 4.4.6.4.
func (d *SessionData) check() error {
	if (d.Value == "") == (d.URI == "") {
		return errors.New("EXT-X-SESSION-DATA needs exactly one of VALUE and URI")
	}
	return nil
}

func parseContentSteering(a *attributeReader) (*ContentSteering, error) {
	a.require("SERVER-URI")
	c := ContentSteering{ServerURI: a.quoted("SERVER-URI"), PathwayID: a.quoted("PATHWAY-ID")}
	if err := a.finish(); err != nil {
		return nil, err
	}
	return &c, nil
}

// MarshalText writes the playlist. It returns an error if a value cannot be
// written as valid playlist text.
func (m *MultivariantPlaylist) MarshalText() ([]byte, error) {
	w := writer{buf: newBuffer(m.minSize())}
	w.header(header{m.Version, m.IndependentSegments, m.Start, m.Defines}, false)
	w.unknownTags(m.UnknownTags)
	if m.ContentSteering != nil {
		w.contentSteering(m.ContentSteering)
	}
	w.items("SessionData", len(m.SessionData), func(i int) { w.sessionData(&m.SessionData[i]) })
	w.items("SessionKeys", len(m.SessionKeys), func(i int) {
		w.fail(m.SessionKeys[i].checkSession())
		w.key("EXT-X-SESSION-KEY", m.SessionKeys[i])
	})
	w.items("Renditions", len(m.Renditions), func(i int) { w.rendition(&m.Renditions[i]) })
	w.items("Variants", len(m.Variants), func(i int) { w.variant(&m.Variants[i]) })
	w.items("IFrameVariants", len(m.IFrameVariants), func(i int) { w.iFrameVariant(&m.IFrameVariants[i]) })
	return w.bytes()
}

// minSize returns a length that the text is never below.
func (m *MultivariantPlaylist) minSize() int {
	n := len("#EXTM3U\n") + linesSize(m.UnknownTags)
	for i := range m.SessionData {
		d := &m.SessionData[i]
		n += len("#EXT-X-SESSION-DATA:DATA-ID=\"\"\n") + len(d.DataID) + attributeSize("VALUE", d.Value) +
			attributeSize("URI", d.URI) + attributeSize("LANGUAGE", d.Language)
	}
	for i := range m.SessionKeys {
		n += m.SessionKeys[i].minSize()
	}
	for i := range m.Renditions {
		n += m.Renditions[i].minSize()
	}
	for i := range m.Variants {
		n += m.Variants[i].minSize()
	}
	for i := range m.IFrameVariants {
		n += m.IFrameVariants[i].minSize()
	}
	return n
}

func (w *writer) contentSteering(c *ContentSteering) {
	a := w.attributes("EXT-X-CONTENT-STEERING")
	a.requiredQuoted("SERVER-URI", c.ServerURI)
	a.quoted("PATHWAY-ID", c.PathwayID)
	a.finish()
}

func (w *writer) sessionData(d *SessionData) {
	w.fail(d.check())
	if d.Format != "" && d.URI == "" {
		w.fail(errors.New("FORMAT needs URI"))
	}
	a := w.attributes("EXT-X-SESSION-DATA")
	a.requiredQuoted("DATA-ID", d.DataID)
	a.quoted("VALUE", d.Value)
	a.quoted("URI", d.URI)
	a.enum("FORMAT", d.Format, sessionDataFormats...)
	a.quoted("LANGUAGE", d.Language)
	a.finish()
}
