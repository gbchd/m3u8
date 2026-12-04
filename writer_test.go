package m3u8

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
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

// A date that Parse accepted after a part is written before the parts, where
// Section 4.4.4.9 asks for it.
func TestMarshalDateBeforeParts(t *testing.T) {
	for _, name := range []string{"spec-live-part-before-date", "spec-live-part-before-date-pending"} {
		t.Run(name, func(t *testing.T) {
			_, got := roundTrip(t, readFixture(t, name))
			date := strings.Index(got, "#EXT-X-PROGRAM-DATE-TIME:2026-01-02T03:04:09.678Z")
			part := strings.Index(got, `#EXT-X-PART:URI="s1.0.ts"`)
			if date < 0 || part < 0 || date > part {
				t.Errorf("want the date before the first part of s1, got\n%s", got)
			}
		})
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
		"media-metadata": `#EXTM3U
#EXT-X-VERSION:10
#EXT-X-DEFINE:NAME="v",VALUE="0xAB"
#EXT-X-TARGETDURATION:4
#EXT-X-SKIP:SKIPPED-SEGMENTS=3,RECENTLY-REMOVED-DATERANGES="old-1	{$v}"
#EXT-X-DATERANGE:ID="splice-6FFFFFF0",START-DATE="2014-03-05T11:15:00.000Z",PLANNED-DURATION=59.993,SCTE35-OUT=0xFC002F000000000000FF000014056FFFFFF000E081622DCAFF000052636200000000000A0008029896F50000008700000000
#EXT-X-DATERANGE:ID="splice-6FFFFFF0",DURATION=0,SCTE35-CMD=0XFC,SCTE35-IN={$v}
#EXT-X-DATERANGE:ID="ad-{$v}",CLASS="com.example",START-DATE="2014-03-05T12:00:00.500+01:00",CUE="ONCE,PRE,{$v}",END-DATE="2014-03-05T12:30:00.000Z",X-URI="{$v}/ad,1",X-HEX=0xFF,X-VAR={$v},X-NUMBER=-1.50
#EXT-X-DATERANGE:ID="next",CLASS="c",START-DATE="2014-03-05T13:00:00.000Z",END-ON-NEXT=YES
#EXT-HEADER
#EXT-X-PROGRAM-DATE-TIME:2014-03-05T11:15:00.000Z
#EXT-X-BYTERANGE:10
#EXTINF:4,
a.mp4
#EXT-X-PART:URI="b.mp4",DURATION=2,BYTERANGE="5@0"
#EXT-X-PRELOAD-HINT:TYPE=PART,URI="b.mp4",BYTERANGE-START=5
#EXT-X-PRELOAD-HINT:TYPE=MAP,URI="{$v}",BYTERANGE-LENGTH=0
#EXT-X-RENDITION-REPORT:URI="/1M/LL-HLS.m3u8",LAST-MSN=274,LAST-PART=1
#EXT-X-RENDITION-REPORT:LAST-MSN=0,LAST-PART=0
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

func TestMarshalMultivariant(t *testing.T) {
	want := `#EXTM3U
#EXT-X-VERSION:13
#EXT-X-DEFINE:NAME="v",VALUE="x"
#EXT-HEADER
#EXT-BETWEEN
#EXT-X-CONTENT-STEERING:SERVER-URI="/steering?video={$v}",PATHWAY-ID="CDN-A"
#EXT-X-SESSION-DATA:DATA-ID="com.example.title",VALUE="A title, with comma",LANGUAGE="en"
#EXT-X-SESSION-DATA:DATA-ID="com.example.lyrics",URI="lyrics.json"
#EXT-X-SESSION-DATA:DATA-ID="com.example.raw",URI="raw",FORMAT=RAW
#EXT-X-SESSION-KEY:METHOD=SAMPLE-AES,URI="key",IV=0xAB,KEYFORMAT="identity",KEYFORMATVERSIONS="1"
#EXT-X-MEDIA:TYPE=AUDIO,URI="eng.m3u8",GROUP-ID="A",LANGUAGE="en",ASSOC-LANGUAGE="fr",NAME="English, 5.1",STABLE-RENDITION-ID="Audio-37262+/=._",DEFAULT=YES,AUTOSELECT=YES,INSTREAM-ID="a.1",BIT-DEPTH=24,SAMPLE-RATE=48000,CHARACTERISTICS="public.accessibility.describes-video,public.machine-generated",CHANNELS="6/JOC,3OA/BED-4,DOF-6"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="A",NAME="Default",DEFAULT=YES,CHANNELS="2"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="V",NAME="Main"
#EXT-X-MEDIA:TYPE=SUBTITLES,URI="{$v}/fr.m3u8",GROUP-ID="S",NAME="French",FORCED=YES
#EXT-X-MEDIA:TYPE=CLOSED-CAPTIONS,GROUP-ID="C",NAME="CC",INSTREAM-ID="SERVICE63"
#EXT-X-MEDIA:TYPE=CLOSED-CAPTIONS,GROUP-ID="C",NAME="CC2",INSTREAM-ID="CC{$v}"
#EXT-X-STREAM-INF:BANDWIDTH=1280000,AVERAGE-BANDWIDTH=1000000,SCORE=1.25,CODECS="hvc1.2.4.L153.b0,mp4a.40.2",SUPPLEMENTAL-CODECS="dvh1.08.07/db4h,{$v}",RESOLUTION=1920x1080,HDCP-LEVEL=TYPE-1,ALLOWED-CPC="com.example.drm1:SMART-TV/PC,urn:uuid:1:HW",VIDEO-RANGE=PQ,REQ-VIDEO-LAYOUT="CH-STEREO/PROJ-HEQU,CH-MONO,{$v}",STABLE-VARIANT-ID="Video-128",VIDEO="V",PATHWAY-ID="CDN-A",FRAME-RATE=59.94,AUDIO="A",SUBTITLES="S",CLOSED-CAPTIONS="C"
{$v}/1.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=0,VIDEO-RANGE=NEW,CLOSED-CAPTIONS=NONE
2.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2,CLOSED-CAPTIONS="NONE"
3.m3u8
#EXT-X-I-FRAME-STREAM-INF:BANDWIDTH=86000,HDCP-LEVEL=NONE,VIDEO="V",URI="low/{$v}.m3u8"
`
	if _, got := roundTrip(t, readFixture(t, "multivariant")); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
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
	dateRange := func(d DateRange) Playlist { return &MediaPlaylist{DateRanges: []DateRange{d}} }
	extension := func(x ...Attribute) Playlist { return dateRange(DateRange{ID: "a", Extensions: x}) }
	skip := func(ids ...string) Playlist { return &MediaPlaylist{Skip: &Skip{RecentlyRemovedDateRanges: ids}} }
	hint := func(h PreloadHint) Playlist { return &MediaPlaylist{PreloadHints: []PreloadHint{h}} }
	report := func(r RenditionReport) Playlist { return &MediaPlaylist{RenditionReports: []RenditionReport{r}} }
	rendition := func(r Rendition) Playlist {
		r.GroupID, r.Name = "g", "n"
		return &MultivariantPlaylist{Renditions: []Rendition{r}}
	}
	variant := func(v Variant) Playlist {
		v.URI = "a"
		return &MultivariantPlaylist{Variants: []Variant{v}}
	}
	stream := func(s StreamInfo) Playlist { return variant(Variant{StreamInfo: s}) }
	iframe := func(s StreamInfo) Playlist {
		return &MultivariantPlaylist{IFrameVariants: []IFrameVariant{{s}}}
	}
	sessionData := func(d SessionData) Playlist { return &MultivariantPlaylist{SessionData: []SessionData{d}} }
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	v := []Define{{Name: "v", Value: "x"}}
	sessionKey := func(k Key) Playlist { return &MultivariantPlaylist{SessionKeys: []Key{k}} }
	rangeSegment := func(b *ByteRange) Playlist {
		return &MediaPlaylist{Defines: v, Segments: []Segment{{URI: "a", ByteRange: b}}}
	}
	mapRange := func(b *ByteRange) Playlist {
		return &MediaPlaylist{Defines: v, Segments: []Segment{{URI: "a", Map: &Map{URI: "m", ByteRange: b}}}}
	}
	dateText := func(d DateRange) Playlist { return &MediaPlaylist{Defines: v, DateRanges: []DateRange{d}} }
	tests := map[string]Playlist{
		"rendition type":                rendition(Rendition{}),
		"rendition without group":       &MultivariantPlaylist{Renditions: []Rendition{{Type: MediaTypeAudio, Name: "n"}}},
		"rendition without name":        &MultivariantPlaylist{Renditions: []Rendition{{Type: MediaTypeAudio, GroupID: "g"}}},
		"rendition quote":               rendition(Rendition{Type: MediaTypeAudio, Language: "\""}),
		"rendition newline":             rendition(Rendition{Type: MediaTypeAudio, URI: "\n"}),
		"rendition reference":           rendition(Rendition{Type: MediaTypeAudio, URI: "{$a}"}),
		"rendition stable ID":           rendition(Rendition{Type: MediaTypeAudio, StableRenditionID: " "}),
		"rendition characteristic":      rendition(Rendition{Type: MediaTypeAudio, Characteristics: []string{"a,b"}}),
		"rendition no characteristic":   rendition(Rendition{Type: MediaTypeAudio, Characteristics: []string{""}}),
		"rendition channels":            rendition(Rendition{Type: MediaTypeAudio, Channels: "a"}),
		"forced audio":                  rendition(Rendition{Type: MediaTypeAudio, Forced: true}),
		"video with channels":           rendition(Rendition{Type: MediaTypeVideo, Channels: "2"}),
		"video with bit depth":          rendition(Rendition{Type: MediaTypeVideo, BitDepth: 1}),
		"subtitles with sample rate":    rendition(Rendition{Type: MediaTypeSubtitles, URI: "a", SampleRate: 1}),
		"subtitles without URI":         rendition(Rendition{Type: MediaTypeSubtitles}),
		"captions with URI":             rendition(Rendition{Type: MediaTypeClosedCaptions, InstreamID: "CC1", URI: "a"}),
		"captions without ID":           rendition(Rendition{Type: MediaTypeClosedCaptions}),
		"variant without URI":           &MultivariantPlaylist{Variants: []Variant{{}}},
		"variant URI reference":         &MultivariantPlaylist{Variants: []Variant{{StreamInfo: StreamInfo{URI: "{$a}"}}}},
		"variant both captions":         variant(Variant{ClosedCaptions: "a", NoClosedCaptions: true}),
		"variant frame rate":            variant(Variant{FrameRate: -1}),
		"variant frame rate NaN":        variant(Variant{FrameRate: math.NaN()}),
		"variant score":                 stream(StreamInfo{Score: math.Inf(1)}),
		"variant codec":                 stream(StreamInfo{Codecs: []string{"a,b"}}),
		"variant codec quote":           stream(StreamInfo{Codecs: []string{"\""}}),
		"variant codec reference":       stream(StreamInfo{Codecs: []string{"{$w}"}}),
		"variant supplemental codec":    stream(StreamInfo{SupplementalCodecs: []string{"a"}}),
		"variant HDCP level":            stream(StreamInfo{HDCPLevel: "NEW"}),
		"variant CPC":                   stream(StreamInfo{AllowedCPC: []string{"a"}}),
		"variant video range":           stream(StreamInfo{VideoRange: "A,B=1"}),
		"variant video range quote":     stream(StreamInfo{VideoRange: "A\"B"}),
		"variant layout":                stream(StreamInfo{ReqVideoLayout: []string{"CH-NEW"}}),
		"variant layout twice":          stream(StreamInfo{ReqVideoLayout: []string{"CH-MONO/CH-MONO"}}),
		"variant stable ID":             stream(StreamInfo{StableVariantID: ":"}),
		"variant pathway":               stream(StreamInfo{PathwayID: "\""}),
		"I-frame variant without URI":   iframe(StreamInfo{}),
		"I-frame variant HDCP level":    iframe(StreamInfo{URI: "a", HDCPLevel: "NEW"}),
		"session data without ID":       sessionData(SessionData{Value: "a"}),
		"session data empty":            sessionData(SessionData{DataID: "a"}),
		"session data with both":        sessionData(SessionData{DataID: "a", Value: "a", URI: "a"}),
		"session data format":           sessionData(SessionData{DataID: "a", URI: "a", Format: "XML"}),
		"session data format, no URI":   sessionData(SessionData{DataID: "a", Value: "a", Format: SessionDataRaw}),
		"session key none":              sessionKey(Key{Method: KeyMethodNone}),
		"session key without URI":       sessionKey(Key{Method: KeyMethodAES128}),
		"session key IV":                sessionKey(Key{Method: KeyMethodAES256GCM, URI: "a", IV: "0xA"}),
		"steering without URI":          &MultivariantPlaylist{ContentSteering: &ContentSteering{}},
		"unknown is a multivariant tag": unknown("#EXT-X-MEDIA:TYPE=AUDIO"),

		"date range without ID":            dateRange(DateRange{}),
		"date range quote":                 dateRange(DateRange{ID: "\""}),
		"date range newline":               dateRange(DateRange{ID: "a", Class: "\n"}),
		"date range reference":             dateRange(DateRange{ID: "{$a}"}),
		"date range start":                 dateRange(DateRange{ID: "a", StartDate: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}),
		"date range end":                   dateRange(DateRange{ID: "a", EndDate: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}),
		"date range duration":              dateRange(DateRange{ID: "a", Duration: new(time.Duration(-1))}),
		"date range planned":               dateRange(DateRange{ID: "a", PlannedDuration: new(time.Duration(-1))}),
		"date range cue":                   dateRange(DateRange{ID: "a", Cue: []Cue{"NEW"}}),
		"date range empty cue":             dateRange(DateRange{ID: "a", Cue: []Cue{""}}),
		"date range hex":                   dateRange(DateRange{ID: "a", SCTE35Cmd: "0x1,A=1"}),
		"extension name":                   extension(Attribute{Name: "X-a", Value: "1"}),
		"extension prefix":                 extension(Attribute{Name: "CLASS", Value: "1"}),
		"extension empty":                  extension(Attribute{Name: "X-A", Quoted: true}),
		"extension quote":                  extension(Attribute{Name: "X-A", Value: "\"", Quoted: true}),
		"extension unquoted":               extension(Attribute{Name: "X-A", Value: "1,X-B=1"}),
		"extension twice":                  extension(Attribute{Name: "X-A", Value: "1"}, Attribute{Name: "X-A", Value: "1"}),
		"skip empty ID":                    skip(""),
		"skip ID with a tab":               skip("a\tb"),
		"skip ID with a quote":             skip("\""),
		"hint type":                        hint(PreloadHint{Type: "NEW", URI: "a"}),
		"hint without URI":                 hint(PreloadHint{Type: PreloadHintMap}),
		"report empty":                     report(RenditionReport{}),
		"report quote":                     report(RenditionReport{URI: "\""}),
		"report absolute URI":              report(RenditionReport{URI: "HTTPS://example.com/a"}),
		"title with a tab":                 segment(Segment{URI: "a", Title: "a\tb"}),
		"unknown has a tab":                unknown("#EXT-A:a\tb"),
		"key none with URI":                segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodNone, URI: "k"}}}),
		"channels reference":               &MultivariantPlaylist{Defines: v, Renditions: []Rendition{{Type: MediaTypeAudio, GroupID: "g", Name: "n", Channels: "{$v} !"}}},
		"stable ID reference":              &MultivariantPlaylist{Defines: v, Variants: []Variant{{StreamInfo: StreamInfo{URI: "a", StableVariantID: "{$v} !"}}}},
		"negative version":                 &MediaPlaylist{Version: -1},
		"quote":                            defines(Define{Name: "a", Value: `"`}),
		"newline":                          defines(Define{Name: "a", Value: "\n"}),
		"bad UTF-8":                        defines(Define{Name: "a", Value: "\xff"}),
		"empty define":                     defines(Define{}),
		"two names":                        defines(Define{Name: "a", QueryParam: "b"}),
		"import":                           defines(Define{Import: "a"}),
		"value without name":               defines(Define{QueryParam: "a", Value: "b"}),
		"duplicate name":                   defines(Define{Name: "a"}, Define{QueryParam: "a"}),
		"undeclared in define":             defines(Define{Name: "a", Value: "{$b}"}),
		"undeclared in URI":                segment(Segment{URI: "{$a}"}),
		"empty URI":                        segment(Segment{}),
		"URI like a comment":               segment(Segment{URI: "#a"}),
		"URI with a space":                 segment(Segment{URI: "a b"}),
		"negative duration":                segment(Segment{URI: "a", Duration: -1}),
		"title with a newline":             segment(Segment{URI: "a", Title: "a\nb"}),
		"unknown is known":                 unknown("#EXT-X-DEFINE:NAME=a"),
		"unknown known flag":               unknown("#EXTM3U"),
		"unknown known space":              unknown("#EXT-X-VERSION 3"),
		"unknown has two lines":            unknown("#EXT-A\n#EXT-B"),
		"unknown not a tag":                unknown("# EXT-A"),
		"unknown empty":                    unknown(""),
		"unknown in segment":               segment(Segment{URI: "a", UnknownTags: []string{"b"}}),
		"target fraction":                  &MediaPlaylist{TargetDuration: 1},
		"target negative":                  &MediaPlaylist{TargetDuration: -time.Second},
		"target missing":                   &MediaPlaylist{},
		"playlist type":                    &MediaPlaylist{Type: "LIVE"},
		"part target":                      &MediaPlaylist{PartTarget: new(time.Duration(-1))},
		"hold back":                        &MediaPlaylist{ServerControl: &ServerControl{HoldBack: new(time.Duration(-1))}},
		"skip without boundary":            &MediaPlaylist{ServerControl: &ServerControl{CanSkipDateRanges: true}},
		"range without previous":           segment(Segment{URI: "a", ByteRange: &ByteRange{Length: 1}}),
		"range after zero skipped":         &MediaPlaylist{Skip: &Skip{}, Segments: []Segment{{URI: "a", ByteRange: &ByteRange{Length: 1}}}},
		"key without method":               segment(Segment{URI: "a", Keys: []Key{{}}}),
		"key method":                       segment(Segment{URI: "a", Keys: []Key{{Method: "NEW", URI: "a"}}}),
		"key without URI":                  segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodAES128}}}),
		"key IV":                           segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodAES128, URI: "a", IV: "0x1,A=1"}}}),
		"key format":                       segment(Segment{URI: "a", Keys: []Key{{Method: KeyMethodAES128, URI: "a", KeyFormat: "\""}}}),
		"map without URI":                  segment(Segment{URI: "a", Map: &Map{}}),
		"range with a text":                rangeSegment(&ByteRange{Text: "{$v}", Offset: new(uint64(0))}),
		"map range and text":               mapRange(&ByteRange{Length: 1, Offset: new(uint64(0)), Text: "{$v}"}),
		"map length and text":              mapRange(&ByteRange{Length: 1, Text: "{$v}"}),
		"map offset and text":              mapRange(&ByteRange{Offset: new(uint64(1)), Text: "{$v}"}),
		"map text without variable":        mapRange(&ByteRange{Text: "5@0"}),
		"map text undeclared":              mapRange(&ByteRange{Text: "{$w}"}),
		"map text quote":                   mapRange(&ByteRange{Text: "{$v}\""}),
		"date range date and text":         dateText(DateRange{ID: "a", StartDate: start, StartDateText: "{$v}"}),
		"date range text without variable": dateText(DateRange{ID: "a", EndDateText: "2020-01-01"}),
		"date range text undeclared":       dateText(DateRange{ID: "a", EndDateText: "{$w}"}),
		"date range cue with a space":      dateText(DateRange{ID: "a", Cue: []Cue{"{$v} x"}}),
		"map without offset":               segment(Segment{URI: "a", Map: &Map{URI: "a", ByteRange: &ByteRange{}}}),
		"key before map":                   segment(Segment{URI: "a", KeysBeforeMap: []Key{{}}, Map: &Map{URI: "a"}}),
		"date year":                        segment(Segment{URI: "a", ProgramDateTime: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}),
		"date zone":                        segment(Segment{URI: "a", ProgramDateTime: time.Date(2000, 1, 1, 0, 0, 0, 0, time.FixedZone("", 1))}),
		"part without URI":                 segment(Segment{URI: "a", Parts: []Part{{}}}),
		"part duration":                    segment(Segment{URI: "a", Parts: []Part{{URI: "a", Duration: -1}}}),
		"pending part":                     &MediaPlaylist{Pending: &Segment{Parts: []Part{{}}}},
		"unknown in pending":               &MediaPlaylist{Pending: &Segment{UnknownTags: []string{"b"}}},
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
		`DateRanges[0]: SCTE35-OUT: invalid hexadecimal-sequence "zz"`:                                media(MediaPlaylist{DateRanges: []DateRange{{ID: "a", SCTE35Out: "zz"}}}),
		"DateRanges[0]: X-FOO: value is empty":                                                        media(MediaPlaylist{DateRanges: []DateRange{{ID: "a", Extensions: []Attribute{{"X-FOO", "", true}}}}}),
		`DateRanges[0]: CLASS: variable "q" is not declared before it is used`:                        media(MediaPlaylist{DateRanges: []DateRange{{ID: "a", Class: "{$q}"}}}),
		`Variants[0]: CODECS: variable "q" is not declared before it is used`:                         &MultivariantPlaylist{Variants: []Variant{{StreamInfo: StreamInfo{URI: "a", Codecs: []string{"{$q}"}}}}},
		"Segments[0]: KeysBeforeMap needs Map":                                                        media(MediaPlaylist{Segments: []Segment{{URI: "a", KeysBeforeMap: []Key{{Method: KeyMethodNone}}}}}),
		"Segments[0]: control character U+0009 is not allowed":                                        media(MediaPlaylist{Segments: []Segment{{URI: "a", Title: "\t"}}}),
		"Segments[0]: UnknownTags[1]: control character U+000A is not allowed":                        media(MediaPlaylist{Segments: []Segment{{URI: "a", UnknownTags: newline}}}),
		"pending segment: URI is empty":                                                               media(MediaPlaylist{Pending: &Segment{Parts: []Part{{}}}}),
		"DateRanges[1]: ID is empty":                                                                  media(MediaPlaylist{DateRanges: []DateRange{{ID: "a"}, {}}}),
		"PreloadHints[0]: URI is empty":                                                               media(MediaPlaylist{PreloadHints: []PreloadHint{{Type: PreloadHintMap}}}),
		"RenditionReports[0]: rendition report is empty":                                              media(MediaPlaylist{RenditionReports: []RenditionReport{{}}}),
		"target duration is not a whole number of seconds, 1 or more":                                 &MediaPlaylist{Segments: []Segment{{}}},
		"Defines[1]: variable \"a\" is declared twice":                                                &MultivariantPlaylist{Defines: []Define{{Name: "a"}, {Name: "a"}}},
		"UnknownTags[1]: control character U+000A is not allowed":                                     &MultivariantPlaylist{UnknownTags: newline},
		"SessionData[0]: DATA-ID is empty":                                                            &MultivariantPlaylist{SessionData: []SessionData{{Value: "a"}}},
		"SessionKeys[0]: METHOD of a session key is NONE":                                             &MultivariantPlaylist{SessionKeys: []Key{{Method: KeyMethodNone}}},
		"Renditions[0]: invalid TYPE \"\"":                                                            &MultivariantPlaylist{Renditions: []Rendition{{GroupID: "g", Name: "n"}}},
		"Variants[0]: URI is empty":                                                                   &MultivariantPlaylist{Variants: []Variant{{}}},
		"IFrameVariants[0]: URI is empty":                                                             &MultivariantPlaylist{IFrameVariants: []IFrameVariant{{}}},
		`Variants[0]: REQ-VIDEO-LAYOUT: entry "CH-MONO/CH-STEREO" sets CH twice`:                      &MultivariantPlaylist{Variants: []Variant{{StreamInfo: StreamInfo{URI: "a", ReqVideoLayout: []string{"CH-MONO/CH-STEREO"}}}}},
		`Variants[0]: invalid video layout "CH-NEW"`:                                                  &MultivariantPlaylist{Variants: []Variant{{StreamInfo: StreamInfo{URI: "a", ReqVideoLayout: []string{"CH-NEW"}}}}},
	}
	for want, p := range tests {
		if _, err := p.MarshalText(); err == nil || err.Error() != "m3u8: "+want {
			t.Errorf("got error %v, want m3u8: %s", err, want)
		}
	}
}

// TestMarshalManyExtensions has more names than nameSet compares one by one.
func TestMarshalManyExtensions(t *testing.T) {
	list := make([]Attribute, 0, 30_000)
	for i := range 30_000 {
		list = append(list, Attribute{Name: "X-" + strconv.Itoa(i), Value: "1"})
	}
	marshal := func(extra ...Attribute) error {
		d := DateRange{ID: "a", Extensions: append(slices.Clip(list), extra...)}
		_, err := (&MediaPlaylist{TargetDuration: time.Second, DateRanges: []DateRange{d, d}}).MarshalText()
		return err
	}
	start := time.Now()
	if err := marshal(); err != nil {
		t.Error(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
	for name, want := range map[string]string{
		"X-0":     "m3u8: DateRanges[0]: X-0 appears twice",
		"X-29999": "m3u8: DateRanges[0]: X-29999 appears twice",
		"ID":      "m3u8: DateRanges[0]: ID appears twice",
		"CLASS":   `m3u8: DateRanges[0]: CLASS: invalid extension attribute name "CLASS"`,
	} {
		if err := marshal(Attribute{Name: name, Value: "1"}); err == nil || err.Error() != want {
			t.Errorf("%s: got error %v, want %s", name, err, want)
		}
	}
}

// TestMinSize checks that minSize is never above the length of the text, and that
// little of the buffer is left over.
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
