package m3u8

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Skip is EXT-X-SKIP.
type Skip struct {
	SkippedSegments uint64
	// Empty but not nil means the attribute is present and empty.
	RecentlyRemovedDateRanges []string
}

// PreloadHintType is the TYPE of a PreloadHint.
type PreloadHintType string

// The preload hint types of the spec.
const (
	PreloadHintPart PreloadHintType = "PART"
	PreloadHintMap  PreloadHintType = "MAP"
)

// PreloadHint is EXT-X-PRELOAD-HINT.
type PreloadHint struct {
	Type            PreloadHintType
	URI             string
	ByteRangeStart  uint64
	ByteRangeLength *uint64 // nil: up to the end of the resource
}

// RenditionReport is EXT-X-RENDITION-REPORT. It may leave out any field
// (Section 4.4.5.4).
type RenditionReport struct {
	URI      string
	LastMSN  *uint64
	LastPart *uint64
}

func parseSkip(a *attributeReader) (*Skip, error) {
	a.require("SKIPPED-SEGMENTS")
	s := Skip{SkippedSegments: a.integer("SKIPPED-SEGMENTS")}
	if ids, ok := a.text("RECENTLY-REMOVED-DATERANGES"); ok {
		s.RecentlyRemovedDateRanges = []string{}
		if ids != "" {
			s.RecentlyRemovedDateRanges = strings.Split(ids, "\t")
		}
	}
	// The only tabs that the spec allows are in that list (Section 4.1).
	for _, attr := range a.list {
		if attr.Name != "RECENTLY-REMOVED-DATERANGES" && strings.Contains(attr.Value, "\t") {
			return nil, fmt.Errorf("%s contains a tab", attr.Name)
		}
	}
	if err := a.finish(); err != nil {
		return nil, err
	}
	return &s, s.check()
}

// check applies Section 4.4.5.2.
func (s Skip) check() error {
	for _, id := range s.RecentlyRemovedDateRanges {
		if id == "" || strings.Contains(id, "\t") {
			return fmt.Errorf("invalid date range ID %q in RECENTLY-REMOVED-DATERANGES", id)
		}
	}
	return nil
}

func (w *writer) skip(s *Skip) {
	w.fail(s.check())
	a := w.attributes("EXT-X-SKIP")
	a.requiredInteger("SKIPPED-SEGMENTS", s.SkippedSegments)
	if ids := s.RecentlyRemovedDateRanges; ids != nil {
		a.text("RECENTLY-REMOVED-DATERANGES", strings.Join(ids, "\t"))
	}
	a.finish()
}

func parsePreloadHint(a *attributeReader) (PreloadHint, error) {
	a.require("TYPE", "URI")
	h := PreloadHint{
		Type:            a.enum("TYPE", PreloadHintPart, PreloadHintMap),
		URI:             a.quoted("URI"),
		ByteRangeStart:  a.integer("BYTERANGE-START"),
		ByteRangeLength: a.optionalInteger("BYTERANGE-LENGTH"),
	}
	return h, a.finish()
}

// addPreloadHint ignores all but the first hint of each type (Section 6.3.8).
func (m *MediaPlaylist) addPreloadHint(h PreloadHint) {
	sameType := func(other PreloadHint) bool { return other.Type == h.Type }
	if !slices.ContainsFunc(m.PreloadHints, sameType) {
		m.PreloadHints = append(m.PreloadHints, h)
	}
}

func (w *writer) preloadHint(h *PreloadHint) {
	a := w.attributes("EXT-X-PRELOAD-HINT")
	a.requiredEnum("TYPE", h.Type, PreloadHintPart, PreloadHintMap)
	a.requiredQuoted("URI", h.URI)
	a.integer("BYTERANGE-START", h.ByteRangeStart)
	a.optionalInteger("BYTERANGE-LENGTH", h.ByteRangeLength)
	a.finish()
}

func parseRenditionReport(a *attributeReader) (RenditionReport, error) {
	r := RenditionReport{
		URI:      a.quoted("URI"),
		LastMSN:  a.optionalInteger("LAST-MSN"),
		LastPart: a.optionalInteger("LAST-PART"),
	}
	if err := a.finish(); err != nil {
		return RenditionReport{}, err
	}
	// A report with only unknown attributes has nothing to keep.
	if r == (RenditionReport{}) {
		return r, errIgnoreTag
	}
	return r, r.check()
}

// check applies Section 4.4.5.4, which needs a relative URI.
func (r RenditionReport) check() error {
	if isAbsoluteURI(r.URI) {
		return fmt.Errorf("URI %q is not relative", r.URI)
	}
	return nil
}

func (w *writer) renditionReport(r RenditionReport) {
	if r == (RenditionReport{}) {
		w.fail(errors.New("rendition report is empty"))
	}
	w.fail(r.check())
	a := w.attributes("EXT-X-RENDITION-REPORT")
	a.quoted("URI", r.URI)
	a.optionalInteger("LAST-MSN", r.LastMSN)
	a.optionalInteger("LAST-PART", r.LastPart)
	a.finish()
}
