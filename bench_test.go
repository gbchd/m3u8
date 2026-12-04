package m3u8

import (
	"fmt"
	"testing"
	"time"
)

// parseFixture parses a fixture of one playlist kind.
func parseFixture[P Playlist](tb testing.TB, name string) P {
	tb.Helper()
	p, err := Parse(readFixture(tb, name))
	if err != nil {
		tb.Fatal(err)
	}
	return p.(P)
}

func marshal(tb testing.TB, p Playlist) []byte {
	tb.Helper()
	text, err := p.MarshalText()
	if err != nil {
		tb.Fatal(err)
	}
	return text
}

// longVOD repeats every segment of media-vod, with all of its tags.
func longVOD(tb testing.TB) []byte {
	m := parseFixture[*MediaPlaylist](tb, "media-vod")
	segments := m.Segments
	m.Segments = nil
	for i := range 1500 {
		for _, s := range segments {
			s.URI = fmt.Sprintf("%d/%s", i, s.URI)
			if !s.ProgramDateTime.IsZero() {
				s.ProgramDateTime = s.ProgramDateTime.Add(time.Duration(i) * time.Minute)
			}
			m.Segments = append(m.Segments, s)
		}
	}
	return marshal(tb, m)
}

// plainVOD has only EXTINF and a URI line in each segment, as most VOD
// playlists do.
func plainVOD(tb testing.TB) []byte {
	m := parseFixture[*MediaPlaylist](tb, "media-vod")
	s := m.Segments[0]
	m.Segments = nil
	for i := range 5000 {
		m.Segments = append(m.Segments, Segment{URI: fmt.Sprintf("%d/%s", i, s.URI), Duration: s.Duration})
	}
	return marshal(tb, m)
}

// lowLatency is a live playlist with parts, dates, keys and date ranges.
func lowLatency(tb testing.TB) []byte {
	m := parseFixture[*MediaPlaylist](tb, "media-low-latency")
	metadata := parseFixture[*MediaPlaylist](tb, "media-metadata")
	m.Defines, m.PreloadHints, m.RenditionReports = metadata.Defines, metadata.PreloadHints, metadata.RenditionReports
	s := m.Segments[0]
	m.Segments = nil
	for i := range 100 {
		next := s
		next.URI = fmt.Sprintf("%d/%s", i, s.URI)
		next.ProgramDateTime = m.Pending.ProgramDateTime.Add(time.Duration(i) * s.Duration)
		next.Parts = nil
		for _, p := range s.Parts {
			p.URI = fmt.Sprintf("%d/%s", i, p.URI)
			next.Parts = append(next.Parts, p)
		}
		m.Segments = append(m.Segments, next)
	}
	for i := range 25 {
		for _, d := range metadata.DateRanges {
			d.ID = fmt.Sprintf("%s-%d", d.ID, i)
			m.DateRanges = append(m.DateRanges, d)
		}
	}
	return marshal(tb, m)
}

// bigMultivariant has many variants and renditions.
func bigMultivariant(tb testing.TB) []byte {
	m := parseFixture[*MultivariantPlaylist](tb, "multivariant")
	renditions, variants, iFrames := m.Renditions, m.Variants, m.IFrameVariants
	m.Renditions, m.Variants, m.IFrameVariants = nil, nil, nil
	for i := range 50 {
		for _, r := range renditions {
			r.GroupID = fmt.Sprintf("%s-%d", r.GroupID, i)
			m.Renditions = append(m.Renditions, r)
		}
		for _, v := range variants {
			v.URI = fmt.Sprintf("%d/%s", i, v.URI)
			v.Bandwidth += uint64(i)
			if v.Audio != "" {
				v.Audio = fmt.Sprintf("%s-%d", v.Audio, i)
			}
			m.Variants = append(m.Variants, v)
		}
		for _, v := range iFrames {
			v.URI = fmt.Sprintf("%d/%s", i, v.URI)
			v.Bandwidth += uint64(i)
			m.IFrameVariants = append(m.IFrameVariants, v)
		}
	}
	return marshal(tb, m)
}

type benchPlaylist struct {
	name string
	text []byte
}

func benchPlaylists(tb testing.TB) []benchPlaylist {
	small := []string{"media-vod", "media-low-latency", "media-metadata", "multivariant", "dates", "plain-m3u"}
	list := make([]benchPlaylist, 0, 4+len(small))
	list = append(list,
		benchPlaylist{"long-vod", longVOD(tb)},
		benchPlaylist{"plain-vod", plainVOD(tb)},
		benchPlaylist{"low-latency", lowLatency(tb)},
		benchPlaylist{"big-multivariant", bigMultivariant(tb)},
	)
	for _, name := range small {
		list = append(list, benchPlaylist{"small/" + name, readFixture(tb, name)})
	}
	return list
}

func BenchmarkParse(b *testing.B) {
	for _, p := range benchPlaylists(b) {
		b.Run(p.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(p.text)))
			for b.Loop() {
				if _, err := Parse(p.text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMarshalText(b *testing.B) {
	for _, p := range benchPlaylists(b) {
		b.Run(p.name, func(b *testing.B) {
			playlist, err := Parse(p.text)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(marshal(b, playlist))))
			for b.Loop() {
				if _, err := playlist.MarshalText(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkValidate(b *testing.B) {
	for _, p := range benchPlaylists(b) {
		b.Run(p.name, func(b *testing.B) {
			playlist, err := Parse(p.text)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(p.text)))
			for b.Loop() {
				playlist.Validate()
			}
		})
	}
}
