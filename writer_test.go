package m3u8

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMarshalOrder(t *testing.T) {
	_, got := roundTrip(t, readFixture(t, "shared-media-crlf"))
	want := strings.Join([]string{
		"#EXTM3U",
		"#EXT-X-VERSION:8",
		`#EXT-X-DEFINE:IMPORT="host"`,
		"#EXT-X-START:TIME-OFFSET=0",
		"#EXT-X-TARGETDURATION:4",
		"#EXT-X-MEDIA-SEQUENCE:18446744073709551615",
		"#EXT-HEADER",
		"#EXTINF:9,A title, with comma",
		"#EXT-FIRST:1",
		"#EXT-FIRST:2",
		"{$host}/1.ts",
		"#EXTINF:4,",
		"#EXT-SECOND",
		"2.ts",
		"#EXT-PENDING",
		"",
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestMarshalMedia(t *testing.T) {
	tests := map[string]string{
		"media-vod": `#EXTM3U
#EXT-X-VERSION:8
#EXT-X-DEFINE:NAME="k",VALUE="0xAB"
#EXT-X-TARGETDURATION:10
#EXT-X-DISCONTINUITY-SEQUENCE:4
#EXT-X-PLAYLIST-TYPE:VOD
#EXT-X-I-FRAMES-ONLY
#EXT-HEADER
#EXT-X-KEY:METHOD=AES-128,URI="key?{$k}",IV={$k}
#EXT-X-MAP:URI="init.mp4",BYTERANGE="720@0"
#EXT-X-KEY:METHOD=SAMPLE-AES,URI="key2",IV=0X000102030405060708090A0B0C0D0E0F,KEYFORMAT="com.example",KEYFORMATVERSIONS="1/2"
#EXT-X-PROGRAM-DATE-TIME:2010-02-19T14:54:23.031+08:00
#EXT-X-BITRATE:1200
#EXT-X-BYTERANGE:1000@720
#EXTINF:9.009,Title
#EXT-FIRST
main.mp4
#EXT-X-BYTERANGE:500
#EXTINF:3.003,
main.mp4
#EXT-X-DISCONTINUITY
#EXT-X-DISCONTINUITY
#EXT-X-KEY:METHOD=NONE
#EXT-X-PROGRAM-DATE-TIME:2010-02-19T14:54:35.1234567Z
#EXT-X-GAP
#EXTINF:4,
#EXT-THIRD
gap.mp4
#EXT-X-ENDLIST
`,
		"media-low-latency": `#EXTM3U
#EXT-X-TARGETDURATION:4
#EXT-X-MEDIA-SEQUENCE:266
#EXT-X-PART-INF:PART-TARGET=0.33334
#EXT-X-SERVER-CONTROL:CAN-SKIP-UNTIL=24,CAN-SKIP-DATERANGES=YES,HOLD-BACK=12,PART-HOLD-BACK=1,CAN-BLOCK-RELOAD=YES
#EXT-X-KEY:METHOD=AES-256-GCM,URI="a"
#EXT-X-MAP:URI="init.mp4"
#EXT-X-PART:URI="266.0.mp4",DURATION=0.33334,INDEPENDENT=YES
#EXT-X-PART:URI="266.mp4",DURATION=0.33334,BYTERANGE="20000@0"
#EXT-X-PART:URI="266.mp4",DURATION=0.33334,BYTERANGE="20001",GAP=YES
#EXTINF:4.00008,
266.mp4
#EXT-X-DISCONTINUITY
#EXT-X-KEY:METHOD=SAMPLE-AES-CTR,URI="b"
#EXT-X-MAP:URI="init2.mp4"
#EXT-X-PROGRAM-DATE-TIME:2019-02-14T02:13:36.106Z
#EXT-X-BITRATE:9
#EXT-X-PART:URI="267.0.mp4",DURATION=0.5
#EXT-PENDING
`,
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			if _, got := roundTrip(t, readFixture(t, name)); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// TestMarshalEmptyServerControl checks that no tag with an empty list is written.
func TestMarshalEmptyServerControl(t *testing.T) {
	got := string(marshal(t, &MediaPlaylist{TargetDuration: time.Second, ServerControl: &ServerControl{}}))
	if want := "#EXTM3U\n#EXT-X-TARGETDURATION:1\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestMarshalErrors(t *testing.T) {
	segment := func(s Segment) Playlist { return &MediaPlaylist{Segments: []Segment{s}} }
	defines := func(d ...Define) Playlist { return &MultivariantPlaylist{Defines: d} }
	unknown := func(s string) Playlist { return &MultivariantPlaylist{UnknownTags: []string{s}} }
	v := []Define{{Name: "v", Value: "x"}}
	rangeSegment := func(b *ByteRange) Playlist {
		return &MediaPlaylist{Defines: v, Segments: []Segment{{URI: "a", ByteRange: b}}}
	}
	mapRange := func(b *ByteRange) Playlist {
		return &MediaPlaylist{Defines: v, Segments: []Segment{{URI: "a", Map: &Map{URI: "m", ByteRange: b}}}}
	}
	tests := map[string]Playlist{
		"title with a tab":          segment(Segment{URI: "a", Title: "a\tb"}),
		"unknown has a tab":         unknown("#EXT-A:a\tb"),
		"key none with URI":         segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodNone, URI: "k"}}}),
		"negative version":          &MediaPlaylist{Version: -1},
		"quote":                     defines(Define{Name: "a", Value: `"`}),
		"newline":                   defines(Define{Name: "a", Value: "\n"}),
		"bad UTF-8":                 defines(Define{Name: "a", Value: "\xff"}),
		"empty define":              defines(Define{}),
		"two names":                 defines(Define{Name: "a", QueryParam: "b"}),
		"import":                    defines(Define{Import: "a"}),
		"value without name":        defines(Define{QueryParam: "a", Value: "b"}),
		"duplicate name":            defines(Define{Name: "a"}, Define{QueryParam: "a"}),
		"undeclared in define":      defines(Define{Name: "a", Value: "{$b}"}),
		"undeclared in URI":         segment(Segment{URI: "{$a}"}),
		"empty URI":                 segment(Segment{}),
		"URI like a comment":        segment(Segment{URI: "#a"}),
		"URI with a space":          segment(Segment{URI: "a b"}),
		"negative duration":         segment(Segment{URI: "a", Duration: -1}),
		"title with a newline":      segment(Segment{URI: "a", Title: "a\nb"}),
		"unknown is known":          unknown("#EXT-X-DEFINE:NAME=a"),
		"unknown known flag":        unknown("#EXTM3U"),
		"unknown known space":       unknown("#EXT-X-VERSION 3"),
		"unknown has two lines":     unknown("#EXT-A\n#EXT-B"),
		"unknown not a tag":         unknown("# EXT-A"),
		"unknown empty":             unknown(""),
		"unknown in segment":        segment(Segment{URI: "a", UnknownTags: []string{"b"}}),
		"target fraction":           &MediaPlaylist{TargetDuration: 1},
		"target negative":           &MediaPlaylist{TargetDuration: -time.Second},
		"target missing":            &MediaPlaylist{},
		"playlist type":             &MediaPlaylist{Type: "LIVE"},
		"part target":               &MediaPlaylist{PartTarget: new(time.Duration(-1))},
		"hold back":                 &MediaPlaylist{ServerControl: &ServerControl{HoldBack: new(time.Duration(-1))}},
		"skip without boundary":     &MediaPlaylist{ServerControl: &ServerControl{CanSkipDateRanges: true}},
		"range without previous":    segment(Segment{URI: "a", ByteRange: &ByteRange{Length: 1}}),
		"key without method":        segment(Segment{URI: "a", Keys: []Key{{}}}),
		"key method":                segment(Segment{URI: "a", Keys: []Key{{Method: "NEW", URI: "a"}}}),
		"key without URI":           segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodAES128}}}),
		"key IV":                    segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodAES128, URI: "a", IV: "0x1,A=1"}}}),
		"key format":                segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodAES128, URI: "a", KeyFormat: "\""}}}),
		"map without URI":           segment(Segment{URI: "a", Map: &Map{}}),
		"range with a text":         rangeSegment(&ByteRange{Text: "{$v}", Offset: new(uint64(0))}),
		"map range and text":        mapRange(&ByteRange{Length: 1, Offset: new(uint64(0)), Text: "{$v}"}),
		"map length and text":       mapRange(&ByteRange{Length: 1, Text: "{$v}"}),
		"map offset and text":       mapRange(&ByteRange{Offset: new(uint64(1)), Text: "{$v}"}),
		"map text without variable": mapRange(&ByteRange{Text: "5@0"}),
		"map text undeclared":       mapRange(&ByteRange{Text: "{$w}"}),
		"map text quote":            mapRange(&ByteRange{Text: "{$v}\""}),
		"map without offset":        segment(Segment{URI: "a", Map: &Map{URI: "a", ByteRange: &ByteRange{}}}),
		"key before map":            segment(Segment{URI: "a", KeysBeforeMap: []Key{{}}, Map: &Map{URI: "a"}}),
		"date year":                 segment(Segment{URI: "a", ProgramDateTime: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}),
		"date zone":                 segment(Segment{URI: "a", ProgramDateTime: time.Date(2000, 1, 1, 0, 0, 0, 0, time.FixedZone("", 1))}),
		"part without URI":          segment(Segment{URI: "a", Parts: []Part{{}}}),
		"part duration":             segment(Segment{URI: "a", Parts: []Part{{URI: "a", Duration: -1}}}),
		"pending part":              &MediaPlaylist{Pending: &Segment{Parts: []Part{{}}}},
		"unknown in pending":        &MediaPlaylist{Pending: &Segment{UnknownTags: []string{"b"}}},
	}
	for name, p := range tests {
		t.Run(name, func(t *testing.T) {
			if m, ok := p.(*MediaPlaylist); ok && m.TargetDuration == 0 && name != "target missing" {
				m.TargetDuration = time.Second
			}
			if text, err := p.MarshalText(); err == nil || text != nil {
				t.Errorf("got (%q, %v), want an error", text, err)
			}
		})
	}
}

func TestMarshalErrorText(t *testing.T) {
	media := func(m MediaPlaylist) Playlist {
		m.TargetDuration = time.Second
		return &m
	}
	newline := []string{"#EXT-A", "#EXT-A\n"}
	tests := map[string]Playlist{
		"Segments[2]: control character U+000A is not allowed":                                        media(MediaPlaylist{Segments: []Segment{{URI: "a"}, {URI: "a"}, {URI: "a", Title: "x\ny"}, {}}}),
		"Segments[1]: byte range has no offset and does not follow a byte range of the same resource": media(MediaPlaylist{Segments: []Segment{{URI: "a"}, {URI: "a", ByteRange: &ByteRange{}}}}),
		"Segments[0]: KeysBeforeMap needs Map":                                                        media(MediaPlaylist{Segments: []Segment{{URI: "a", KeysBeforeMap: []Key{{Method: KeyMethodNone}}}}}),
		"Segments[0]: UnknownTags[1]: control character U+000A is not allowed":                        media(MediaPlaylist{Segments: []Segment{{URI: "a", UnknownTags: newline}}}),
		"pending segment: URI is empty":                                                               media(MediaPlaylist{Pending: &Segment{Parts: []Part{{}}}}),
		"target duration is not a whole number of seconds, 1 or more":                                 &MediaPlaylist{Segments: []Segment{{}}},
		"Defines[1]: variable \"a\" is declared twice":                                                &MultivariantPlaylist{Defines: []Define{{Name: "a"}, {Name: "a"}}},
		"UnknownTags[1]: control character U+000A is not allowed":                                     &MultivariantPlaylist{UnknownTags: newline},
	}
	for want, p := range tests {
		if _, err := p.MarshalText(); err == nil || err.Error() != "m3u8: "+want {
			t.Errorf("got error %v, want m3u8: %s", err, want)
		}
	}
}

func TestMinSize(t *testing.T) {
	files, err := filepath.Glob("testdata/*.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".m3u8")
		p, err := Parse(readFixture(t, name))
		if err != nil {
			continue
		}
		size := 0
		switch m := p.(type) {
		case *MediaPlaylist:
			size = m.minSize()
		case *MultivariantPlaylist:
			size = m.minSize()
		}
		text := marshal(t, p)
		if size > len(text) || cap(text) > 2*len(text)+256 {
			t.Errorf("%s: got minSize %d and cap %d for %d bytes", name, size, cap(text), len(text))
		}
	}
}
