package m3u8

// MultivariantPlaylist lists the versions of a presentation.
type MultivariantPlaylist struct {
	Version             int      // EXT-X-VERSION
	IndependentSegments bool     // EXT-X-INDEPENDENT-SEGMENTS
	Start               *Start   // EXT-X-START
	Defines             []Define // EXT-X-DEFINE
	UnknownTags         []string
}

func (*MultivariantPlaylist) isPlaylist() {}

type multivariantParser struct {
	playlist MultivariantPlaylist
}

func (p *multivariantParser) parseURI(l *line, vars variables) error { return checkURI(l.uri, vars) }

func (p *multivariantParser) parseTag(*line, *attributeReader) error { return nil }

func (p *multivariantParser) parseUnknownTag(l *line) {
	p.playlist.UnknownTags = append(p.playlist.UnknownTags, l.raw)
}

func (p *multivariantParser) finish(h header) (Playlist, error) {
	m := &p.playlist
	m.Version, m.IndependentSegments, m.Start, m.Defines = h.version, h.independentSegments, h.start, h.defines
	return m, nil
}

// MarshalText writes the playlist. It returns an error if a value cannot be
// written as valid playlist text.
func (m *MultivariantPlaylist) MarshalText() ([]byte, error) {
	w := writer{buf: newBuffer(m.minSize())}
	w.header(header{m.Version, m.IndependentSegments, m.Start, m.Defines}, false)
	w.unknownTags(m.UnknownTags)
	return w.bytes()
}

// minSize returns a length that the text is never below.
func (m *MultivariantPlaylist) minSize() int {
	return len("#EXTM3U\n") + linesSize(m.UnknownTags)
}
