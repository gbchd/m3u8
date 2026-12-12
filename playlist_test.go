package m3u8

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".m3u8"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// roundTrip parses data, writes it and parses the text again. It compares the
// two after clearing the lines of the cues, which the writer moves, and returns
// the first with those lines cleared.
func roundTrip(t testing.TB, data []byte) (Playlist, string) {
	t.Helper()
	first, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	text, err := first.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText: %v", err)
	}
	second, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse of written text: %v\n%s", err, text)
	}
	clearCueLines(first)
	clearCueLines(second)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("round trip changed the playlist\nfirst:  %+v\nsecond: %+v\ntext:\n%s", first, second, text)
	}
	return first, string(text)
}

func TestParseRoundTrip(t *testing.T) {
	date := time.Date(2010, 2, 19, 14, 54, 0, 0, time.UTC)
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := map[string]Playlist{
		"shared-multivariant": &MultivariantPlaylist{
			Version:             11,
			IndependentSegments: true,
			Start:               &Start{TimeOffset: -12500000002, Precise: true},
			Defines: []Define{
				{Name: "host", Value: "https://example.com"},
				{Name: "empty"},
				{Name: "nested", Value: "{$host}/a"},
				{QueryParam: "token"},
			},
			UnknownTags: []string{`#EXT-X-EXAMPLE:A="undeclared {$name}", spaces`, "#EXT-FLAG"},
		},
		"shared-media-crlf": &MediaPlaylist{
			Version:        8,
			Start:          &Start{},
			Defines:        []Define{{Import: "host"}},
			TargetDuration: 4 * time.Second,
			MediaSequence:  new(uint64(math.MaxUint64)),
			UnknownTags:    []string{"#EXT-HEADER"},
			Segments: []Segment{
				{URI: "{$host}/1.ts", Duration: 9 * time.Second, Title: "A title, with comma", UnknownTags: []string{"#EXT-FIRST:1", "#EXT-FIRST:2"}},
				{URI: "2.ts", Duration: 4 * time.Second, UnknownTags: []string{"#EXT-SECOND"}},
			},
			Pending: &Segment{UnknownTags: []string{"#EXT-PENDING"}},
		},
		"ignored-tags": &MultivariantPlaylist{},
		"empty":        &MultivariantPlaylist{},
		"plain-m3u":    &MultivariantPlaylist{},
		"ignored-key":  &MediaPlaylist{TargetDuration: 4 * time.Second, UnknownTags: []string{"#EXT-FOO"}},
		"sequence-zero": &MediaPlaylist{
			TargetDuration:        4 * time.Second,
			MediaSequence:         new(uint64(0)),
			DiscontinuitySequence: new(uint64(0)),
			Skip:                  &Skip{},
			Segments:              []Segment{{URI: "a"}},
			Pending:               &Segment{Parts: []Part{{URI: "p", Duration: time.Second}}},
		},
		"sequence-before-uri": &MediaPlaylist{
			TargetDuration:        4 * time.Second,
			MediaSequence:         new(uint64(5)),
			DiscontinuitySequence: new(uint64(6)),
			Segments:              []Segment{{URI: "a", Duration: 4 * time.Second}},
		},
		// Only EXT-X-DISCONTINUITY-SEQUENCE must come before EXT-X-DISCONTINUITY.
		"sequence-after-discontinuity": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			MediaSequence:  new(uint64(1)),
			Segments:       []Segment{{URI: "a", Duration: 4 * time.Second, Discontinuities: 1}},
		},
		"low-latency-zero": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			PartTarget:     new(time.Duration(0)),
			ServerControl: &ServerControl{
				CanSkipUntil: new(time.Duration(0)), HoldBack: new(time.Duration(0)), PartHoldBack: new(time.Duration(0)),
			},
		},
		"key-iv-lowercase": &MediaPlaylist{
			Defines:        []Define{{Name: "ab", Value: "ef"}},
			TargetDuration: 4 * time.Second,
			Segments: []Segment{{
				URI: "a.ts", Duration: 4 * time.Second,
				Keys: []Key{{Method: KeyMethodAES128, URI: "a", IV: "0xABCD{$ab}EF"}},
			}},
		},
		"variables-in-ids": &MultivariantPlaylist{
			Defines: []Define{{Name: "v", Value: "2"}},
			Renditions: []Rendition{
				{Type: MediaTypeAudio, GroupID: "g", Name: "1", StableRenditionID: "id-{$v}", Channels: "{$v}"},
				{Type: MediaTypeAudio, GroupID: "g", Name: "2", Channels: "1{$v}/JOC"},
				{Type: MediaTypeAudio, GroupID: "g", Name: "3", Channels: "2/{$v}"},
			},
			Variants: []Variant{{StreamInfo: StreamInfo{URI: "a", Bandwidth: 1, AllowedCPC: []string{"{$v}/PC"}}}},
		},
		"dateranges-no-start": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			DateRanges: []DateRange{
				{ID: "a", Duration: new(5 * time.Second), EndDate: time.Date(2020, 1, 1, 0, 0, 5, 0, time.UTC)},
				{ID: "b", EndDate: time.Date(0, 6, 1, 0, 0, 0, 0, time.UTC)},
			},
		},
		"daterange-fraction": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			DateRanges: []DateRange{
				{
					ID: "a", StartDate: time.Date(2010, 2, 19, 14, 54, 15, 0, time.UTC),
					Duration: new(time.Second), EndDate: time.Date(2010, 2, 19, 14, 54, 16, 0, time.UTC),
				},
				{
					ID: "b", StartDate: time.Date(2010, 2, 19, 14, 54, 19, 999999999, time.UTC),
					Duration: new(time.Second), EndDate: time.Date(2010, 2, 19, 14, 54, 21, 0, time.UTC),
				},
			},
		},
		"daterange-conflicts": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			DateRanges: []DateRange{
				{ID: "a", StartDate: start, Cue: []Cue{CuePre, CueOnce, CuePost}},
				{ID: "b", StartDate: start, Class: "c", EndOnNext: true, Duration: new(5 * time.Second)},
				{ID: "c", StartDate: start, Class: "c", EndOnNext: true, EndDate: start.Add(5 * time.Second)},
				{ID: "d", StartDate: start, EndDate: time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)},
				{ID: "e", StartDate: start, Duration: new(5 * time.Second), EndDate: start.Add(9 * time.Second)},
				{ID: "f", StartDate: start, EndDate: time.Date(2300, 1, 1, 0, 0, 0, 0, time.UTC), Duration: new(time.Duration(0))},
			},
		},
		"media-forced-no": &MultivariantPlaylist{
			Renditions: []Rendition{{Type: MediaTypeAudio, GroupID: "g", Name: "n"}},
		},
		"media-vod": &MediaPlaylist{
			Version:               8,
			Defines:               []Define{{Name: "k", Value: "0xAB"}},
			TargetDuration:        10 * time.Second,
			DiscontinuitySequence: new(uint64(4)),
			EndList:               true,
			Type:                  PlaylistTypeVOD,
			IFramesOnly:           true,
			UnknownTags:           []string{"#EXT-HEADER"},
			Segments: []Segment{
				{
					URI: "main.mp4", Duration: 9009 * time.Millisecond, Title: "Title",
					ProgramDateTime: time.Date(2010, 2, 19, 14, 54, 23, 31e6, time.FixedZone("", 8*60*60)),
					ByteRange:       &ByteRange{Length: 1000, Offset: new(uint64(720))},
					KeysBeforeMap:   []Key{{Method: KeyMethodAES128, URI: "key?{$k}", IV: "{$k}"}},
					Map:             &Map{URI: "init.mp4", ByteRange: &ByteRange{Length: 720, Offset: new(uint64(0))}},
					Keys: []Key{{
						Method: KeyMethodSampleAES, URI: "key2", IV: "0X000102030405060708090A0B0C0D0E0F",
						KeyFormat: "com.example", KeyFormatVersions: "1/2",
					}},
					Bitrate:     new(uint64(1200)),
					UnknownTags: []string{"#EXT-FIRST"},
				},
				{URI: "main.mp4", Duration: 3003 * time.Millisecond, ByteRange: &ByteRange{Length: 500}},
				{
					URI: "gap.mp4", Duration: 4 * time.Second, Discontinuities: 2, Gap: true,
					ProgramDateTime: time.Date(2010, 2, 19, 14, 54, 35, 123456700, time.UTC),
					Keys:            []Key{{Method: KeyMethodNone}},
					UnknownTags:     []string{"#EXT-THIRD"},
				},
			},
		},
		"media-low-latency": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			MediaSequence:  new(uint64(266)),
			PartTarget:     new(333340 * time.Microsecond),
			ServerControl: &ServerControl{
				CanSkipUntil: new(24 * time.Second), CanSkipDateRanges: true,
				HoldBack: new(12 * time.Second), PartHoldBack: new(time.Second), CanBlockReload: true,
			},
			Segments: []Segment{{
				URI: "266.mp4", Duration: 4000080 * time.Microsecond,
				KeysBeforeMap: []Key{{Method: KeyMethodAES256GCM, URI: "a"}},
				Map:           &Map{URI: "init.mp4"},
				Parts: []Part{
					{URI: "266.0.mp4", Duration: 333340 * time.Microsecond, Independent: true},
					{URI: "266.mp4", Duration: 333340 * time.Microsecond, ByteRange: &ByteRange{Length: 20000, Offset: new(uint64(0))}},
					{URI: "266.mp4", Duration: 333340 * time.Microsecond, ByteRange: &ByteRange{Length: 20001}, Gap: true},
				},
			}},
			Pending: &Segment{
				Discontinuities: 1,
				ProgramDateTime: time.Date(2019, 2, 14, 2, 13, 36, 106e6, time.UTC),
				KeysBeforeMap:   []Key{{Method: KeyMethodSampleAESCTR, URI: "b"}},
				Map:             &Map{URI: "init2.mp4"},
				Bitrate:         new(uint64(9)),
				Parts:           []Part{{URI: "267.0.mp4", Duration: 500 * time.Millisecond}},
				UnknownTags:     []string{"#EXT-PENDING"},
			},
		},
		"media-metadata": &MediaPlaylist{
			Version:        10,
			Defines:        []Define{{Name: "v", Value: "0xAB"}},
			TargetDuration: 4 * time.Second,
			Skip:           &Skip{SkippedSegments: 3, RecentlyRemovedDateRanges: []string{"old-1", "{$v}"}},
			DateRanges: []DateRange{
				{
					ID: "splice-6FFFFFF0", StartDate: time.Date(2014, 3, 5, 11, 15, 0, 0, time.UTC),
					PlannedDuration: new(59993 * time.Millisecond),
					SCTE35Out:       "0xFC002F000000000000FF000014056FFFFFF000E081622DCAFF000052636200000000000A0008029896F50000008700000000",
				},
				{ID: "splice-6FFFFFF0", Duration: new(time.Duration(0)), SCTE35In: "{$v}", SCTE35Cmd: "0XFC"},
				{
					ID: "ad-{$v}", Class: "com.example",
					StartDate: time.Date(2014, 3, 5, 12, 0, 0, 5e8, time.FixedZone("", 60*60)),
					EndDate:   time.Date(2014, 3, 5, 12, 30, 0, 0, time.UTC),
					Cue:       []Cue{CueOnce, CuePre, "{$v}"},
					Extensions: []Attribute{
						{Name: "X-URI", Value: "{$v}/ad,1", Quoted: true},
						{Name: "X-HEX", Value: "0xFF"},
						{Name: "X-VAR", Value: "{$v}"},
						{Name: "X-NUMBER", Value: "-1.50"},
					},
				},
				{ID: "next", Class: "c", StartDate: time.Date(2014, 3, 5, 13, 0, 0, 0, time.UTC), EndOnNext: true},
			},
			UnknownTags: []string{"#EXT-HEADER"},
			Segments: []Segment{{
				URI: "a.mp4", Duration: 4 * time.Second, ByteRange: &ByteRange{Length: 10},
				ProgramDateTime: time.Date(2014, 3, 5, 11, 15, 0, 0, time.UTC),
			}},
			Pending: &Segment{Parts: []Part{{URI: "b.mp4", Duration: 2 * time.Second, ByteRange: &ByteRange{Length: 5, Offset: new(uint64(0))}}}},
			PreloadHints: []PreloadHint{
				{Type: PreloadHintPart, URI: "b.mp4", ByteRangeStart: 5},
				{Type: PreloadHintMap, URI: "{$v}", ByteRangeLength: new(uint64(0))},
			},
			RenditionReports: []RenditionReport{
				{URI: "/1M/LL-HLS.m3u8", LastMSN: new(uint64(274)), LastPart: new(uint64(1))},
				{LastMSN: new(uint64(0)), LastPart: new(uint64(0))},
			},
		},
		"multivariant": &MultivariantPlaylist{
			Version: 13,
			Defines: []Define{{Name: "v", Value: "x"}},
			Renditions: []Rendition{
				{
					Type: MediaTypeAudio, URI: "eng.m3u8", GroupID: "A", Language: "en", AssocLanguage: "fr",
					Name: "English, 5.1", StableRenditionID: "Audio-37262+/=._", Default: true, AutoSelect: true,
					InstreamID: "a.1", BitDepth: 24, SampleRate: 48000,
					Characteristics: []string{"public.accessibility.describes-video", "public.machine-generated"},
					Channels:        "6/JOC,3OA/BED-4,DOF-6",
				},
				{Type: MediaTypeAudio, GroupID: "A", Name: "Default", Default: true, Channels: "2"},
				{Type: MediaTypeVideo, GroupID: "V", Name: "Main"},
				{Type: MediaTypeSubtitles, URI: "{$v}/fr.m3u8", GroupID: "S", Name: "French", Forced: true},
				{Type: MediaTypeClosedCaptions, GroupID: "C", Name: "CC", InstreamID: "SERVICE63"},
				{Type: MediaTypeClosedCaptions, GroupID: "C", Name: "CC2", InstreamID: "CC{$v}"},
			},
			Variants: []Variant{
				{
					StreamInfo: StreamInfo{
						URI: "{$v}/1.m3u8", Bandwidth: 1280000, AverageBandwidth: 1000000, Score: 1.25,
						Codecs:             []string{"hvc1.2.4.L153.b0", "mp4a.40.2"},
						SupplementalCodecs: []string{"dvh1.08.07/db4h", "{$v}"},
						Resolution:         Resolution{1920, 1080},
						HDCPLevel:          HDCPLevelType1,
						AllowedCPC:         []string{"com.example.drm1:SMART-TV/PC", "urn:uuid:1:HW"},
						VideoRange:         VideoRangePQ,
						ReqVideoLayout:     []string{"CH-STEREO/PROJ-HEQU", "CH-MONO", "{$v}"},
						StableVariantID:    "Video-128",
						Video:              "V",
						PathwayID:          "CDN-A",
					},
					FrameRate: 59.94, Audio: "A", Subtitles: "S", ClosedCaptions: "C",
				},
				{StreamInfo: StreamInfo{URI: "2.m3u8", VideoRange: "NEW"}, NoClosedCaptions: true},
				{StreamInfo: StreamInfo{URI: "3.m3u8", Bandwidth: 2}, ClosedCaptions: "NONE"},
			},
			IFrameVariants: []IFrameVariant{{StreamInfo{URI: "low/{$v}.m3u8", Bandwidth: 86000, Video: "V", HDCPLevel: HDCPLevelNone}}},
			SessionData: []SessionData{
				{DataID: "com.example.title", Language: "en", Value: "A title, with comma"},
				{DataID: "com.example.lyrics", URI: "lyrics.json"},
				{DataID: "com.example.raw", URI: "raw", Format: SessionDataRaw},
			},
			SessionKeys:     []Key{{Method: KeyMethodSampleAES, URI: "key", IV: "0xAB", KeyFormat: "identity", KeyFormatVersions: "1"}},
			ContentSteering: &ContentSteering{ServerURI: "/steering?video={$v}", PathwayID: "CDN-A"},
			UnknownTags:     []string{"#EXT-HEADER", "#EXT-BETWEEN"},
		},
		"ignored-multivariant": &MultivariantPlaylist{
			Variants:    []Variant{{StreamInfo: StreamInfo{URI: "5", Bandwidth: 1}}},
			UnknownTags: []string{"#EXT-BETWEEN"},
		},
		"skip-empty":         &MediaPlaylist{TargetDuration: 4 * time.Second, Skip: &Skip{RecentlyRemovedDateRanges: []string{}}},
		"ignored-dateranges": &MediaPlaylist{TargetDuration: 4 * time.Second},
		"ignored-part-inf":   &MediaPlaylist{TargetDuration: 4 * time.Second},
		"key-none-unknown":   &MediaPlaylist{TargetDuration: 4 * time.Second, Segments: []Segment{{URI: "a", Duration: time.Second, Keys: []Key{{Method: KeyMethodNone}}}}},
		"byterange-spelling": &MediaPlaylist{
			Defines:        []Define{{Name: "h"}},
			TargetDuration: 4 * time.Second,
			Segments: []Segment{
				{URI: "a.mp4", Duration: time.Second, ByteRange: &ByteRange{Length: 10, Offset: new(uint64(0))}},
				{URI: "./a.mp4", Duration: time.Second, ByteRange: &ByteRange{Length: 10}},
				{URI: "{$h}a.mp4", Duration: time.Second, ByteRange: &ByteRange{Length: 10}},
			},
		},
		"dates": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			DateRanges: []DateRange{
				{ID: "a", StartDate: date, EndDate: date, Duration: new(time.Duration(1))},
				{ID: "b", Class: "c", EndOnNext: true},
			},
			Segments: []Segment{
				{URI: "0", Duration: 4 * time.Second, ProgramDateTime: date},
				{URI: "1", Duration: 4 * time.Second, ProgramDateTime: date},
				{URI: "2", Duration: 4 * time.Second, ProgramDateTime: date},
				{URI: "3", Duration: 4 * time.Second, ProgramDateTime: date},
			},
		},
		"date-forms": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			DateRanges:     []DateRange{{ID: "a", StartDate: time.Date(2010, 2, 19, 0, 0, 0, 0, time.UTC)}},
			Segments: []Segment{
				{URI: "0", Duration: 4 * time.Second, ProgramDateTime: time.Date(2010, 2, 19, 0, 0, 0, 0, time.UTC)},
				{URI: "1", Duration: 4 * time.Second, ProgramDateTime: time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC)},
			},
		},
		"bitrate-zero": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			Segments: []Segment{
				{URI: "0", Duration: 4 * time.Second, Bitrate: new(uint64(5))},
				{URI: "1", Duration: 4 * time.Second, Bitrate: new(uint64(0))},
			},
			Pending: &Segment{Bitrate: new(uint64(0))},
		},
		"variables-in-values": &MediaPlaylist{
			Defines:        []Define{{Name: "r", Value: "5@0"}, {Name: "d", Value: "2020-01-01"}, {Name: "n", Value: "1"}, {Name: "e"}},
			TargetDuration: 4 * time.Second,
			DateRanges: []DateRange{
				{ID: "a", StartDateText: "{$d}T00:00:00Z", EndDateText: "{$d}"},
				{ID: "b", StartDate: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), EndDateText: "{$d}T01:00Z", Duration: new(time.Second)},
				{ID: "c", Class: "c", StartDateText: "{$d}", EndDateText: "{$d}", EndOnNext: true},
				{ID: "d", StartDateText: "2020-W{$n}1-1T00,5"},
			},
			Segments: []Segment{{
				URI: "0", Duration: 4 * time.Second,
				Map:   &Map{URI: "m", ByteRange: &ByteRange{Text: "{$r}"}},
				Keys:  []Key{{Method: KeyMethodAES128, URI: "k", IV: "0x{$e}00000000000000000000000000000000", KeyFormatVersions: "1/{$n}"}},
				Parts: []Part{{URI: "p", Duration: time.Second, ByteRange: &ByteRange{Text: "1{$r}"}}},
			}},
		},
		"media-no-segments": &MediaPlaylist{TargetDuration: 6 * time.Second, Type: PlaylistTypeEvent},
		"map-twice": &MediaPlaylist{
			TargetDuration: 4 * time.Second,
			Segments: []Segment{{
				URI: "a", Duration: 4 * time.Second, Map: &Map{URI: "b"},
				KeysBeforeMap: []Key{{Method: KeyMethodAES128, URI: "1"}, {Method: KeyMethodAES128, URI: "2"}},
			}},
		},
		"ignored-attributes": &MediaPlaylist{
			Defines:        []Define{{QueryParam: "a"}},
			TargetDuration: 4 * time.Second,
			DateRanges:     []DateRange{{ID: "a"}},
		},
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			got, _ := roundTrip(t, readFixture(t, name))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := map[string]int{
		"bad-empty":                    1,
		"bad-first-line":               1,
		"bad-bom":                      1,
		"bad-extm3u-space":             1,
		"bad-utf8":                     2,
		"bad-control":                  2,
		"bad-bare-cr":                  2,
		"bad-cr-at-end":                2,
		"bad-extm3u-twice":             2,
		"bad-version-twice":            4,
		"bad-version-sign":             2,
		"bad-version-missing":          2,
		"bad-version-overflow":         2,
		"bad-tag-whitespace":           2,
		"bad-independent-value":        2,
		"bad-independent-twice":        3,
		"bad-start-twice":              3,
		"bad-start-missing":            2,
		"bad-start-quoted":             2,
		"bad-start-number":             2,
		"bad-define-none":              2,
		"bad-define-two":               2,
		"bad-define-value":             2,
		"bad-define-empty":             2,
		"bad-define-unquoted":          2,
		"bad-define-charset":           2,
		"bad-define-twice":             3,
		"bad-define-import":            2,
		"bad-define-self":              2,
		"bad-reference-uri":            3,
		"bad-reference-order":          2,
		"bad-reference-ignored":        3,
		"bad-uri-space":                3,
		"bad-extinf-comma":             2,
		"bad-extinf-negative":          2,
		"bad-mixed":                    4,
		"bad-target-zero":              2,
		"bad-target-float":             2,
		"bad-target-overflow":          2,
		"bad-target-twice":             3,
		"bad-media-sequence":           2,
		"bad-discontinuity-sequence":   2,
		"bad-playlist-type":            2,
		"bad-endlist-value":            2,
		"bad-endlist-twice":            3,
		"bad-part-inf-missing":         2,
		"bad-part-inf-negative":        2,
		"bad-server-control-empty":     2,
		"bad-server-control-skip":      2,
		"bad-server-control-skip-zero": 2,
		"bad-byterange-syntax":         2,
		"bad-byterange-reference":      3,
		"bad-byterange-first":          4,
		"bad-byterange-other-uri":      7,
		"bad-byterange-whole":          6,
		"bad-byterange-skip-zero":      6,
		"bad-byterange-skip-second":    8,
		"bad-discontinuity-value":      2,
		"bad-key-method-missing":       2,
		"bad-key-method-quoted":        2,
		"bad-key-uri-missing":          2,
		"bad-key-uri-reference":        2,
		"bad-key-iv-letter":            2,
		"bad-key-method":               2,
		"bad-tab-skip-name":            2,
		"bad-date-year":                2,
		"bad-byterange-port":           7,
		"bad-key-iv-long":              2,
		"bad-key-iv-reference":         2,
		"bad-key-iv-text":              3,
		"bad-key-versions":             2,
		"bad-map-uri-missing":          2,
		"bad-map-uri-empty":            2,
		"bad-map-offset":               2,
		"bad-map-reference":            2,
		"bad-date-hour":                2,
		"bad-date-month":               2,
		"bad-date-zero":                2,
		"bad-date-reference":           3,
		"bad-bitrate":                  2,
		"bad-part-uri-missing":         2,
		"bad-part-duration-missing":    2,
		"bad-part-byterange":           2,
		"bad-daterange-id-missing":     2,
		"bad-daterange-duplicate":      2,
		"bad-daterange-empty":          2,
		"bad-daterange-reference":      2,
		"bad-daterange-hex-reference":  2,
		"bad-daterange-x-reference":    2,
		"bad-daterange-date":           2,
		"bad-map-byterange-text":       3,
		"bad-map-byterange-comma":      3,
		"bad-part-byterange-reference": 2,
		"bad-skip-missing":             2,
		"bad-skip-integer":             2,
		"bad-skip-ids":                 2,
		"bad-skip-unquoted":            2,
		"bad-skip-twice":               3,
		"bad-hint-type-missing":        2,
		"bad-hint-uri-missing":         2,
		"bad-hint-start":               3,
		"bad-hint-length":              2,
		"bad-hint-reference":           2,
		"bad-report-uri-empty":         2,
		"bad-report-integer":           2,
		"bad-report-reference":         2,
		"bad-report-empty":             2,

		"bad-media-type-missing":        2,
		"bad-attributes-after-req":      2,
		"bad-media-group-missing":       2,
		"bad-media-name-missing":        2,
		"bad-media-type-quoted":         2,
		"bad-media-reference":           2,
		"bad-media-subtitles-uri":       2,
		"bad-media-captions-uri":        2,
		"bad-media-captions-id-missing": 2,
		"bad-media-captions-id":         2,
		"bad-media-instream-id":         2,
		"bad-media-forced":              2,
		"bad-media-bit-depth":           2,
		"bad-media-sample-rate":         2,
		"bad-media-channels-type":       2,
		"bad-media-channels":            2,
		"bad-media-channels-empty":      2,
		"bad-media-channels-count":      3,
		"bad-media-autoselect":          2,
		"bad-media-characteristics":     2,
		"bad-media-stable-id":           2,
		"bad-stream-bandwidth-missing":  2,
		"bad-stream-bandwidth-float":    2,
		"bad-stream-uri-missing":        2,
		"bad-stream-uri-second":         3,
		"bad-stream-uri-extra":          4,
		"bad-stream-uri-after-ignored":  4,
		"bad-stream-uri-before":         2,
		"bad-stream-uri-space":          3,
		"bad-stream-uri-reference":      3,
		"bad-stream-score-zero":         2,
		"bad-stream-score-sign":         2,
		"bad-stream-score-exponent":     2,
		"bad-stream-frame-rate":         2,
		"bad-stream-resolution":         2,
		"bad-stream-codecs":             2,
		"bad-stream-supplemental":       2,
		"bad-stream-supplemental-field": 2,
		"bad-stream-cpc":                2,
		"bad-stream-video-range-quoted": 2,
		"bad-stream-layout-empty":       2,
		"bad-stream-layout-entry":       2,
		"bad-stream-layout-specifier":   2,
		"bad-stream-layout-twice":       2,
		"bad-stream-stable-id":          2,
		"bad-stream-captions-empty":     2,
		"bad-iframe-bandwidth-missing":  2,
		"bad-iframe-uri-missing":        2,
		"bad-iframe-stable-id":          2,
		"bad-session-data-id-missing":   2,
		"bad-session-data-none":         2,
		"bad-session-data-both":         2,
		"bad-session-data-empty":        2,
		"bad-session-key-none":          2,
		"bad-session-key-uri-missing":   2,
		"bad-session-key-iv":            2,
		"bad-steering-uri-missing":      2,
		"bad-steering-twice":            3,
		"bad-key-iv-gcm":                2,

		"bad-tab-title":                     2,
		"bad-tab-title-after-text":          2,
		"bad-tab-duration":                  2,
		"bad-control-blank-title":           2,
		"bad-tab-comment":                   3,
		"bad-tab-quoted":                    2,
		"bad-tab-uri":                       2,
		"bad-tab-unknown":                   3,
		"bad-tab-skip":                      2,
		"bad-tab-skip-ignored":              2,
		"bad-key-none-uri":                  2,
		"bad-key-none-iv":                   2,
		"bad-key-none-format":               2,
		"bad-key-none-versions":             2,
		"bad-byterange-other-directory":     7,
		"bad-media-channels-long":           2,
		"bad-media-channels-overflow":       2,
		"bad-media-channels-identifier":     2,
		"bad-media-channels-reference":      3,
		"bad-media-instream-id-reference":   3,
		"bad-media-stable-id-reference":     3,
		"bad-stream-stable-id-reference":    3,
		"bad-stream-supplemental-reference": 3,
		"bad-stream-cpc-reference":          3,
		"bad-report-uri-absolute":           2,
		"bad-date-ordinal":                  2,

		"bad-extinf-missing":     5,
		"bad-extinf-twice":       5,
		"bad-byterange-twice":    4,
		"bad-date-twice":         4,
		"bad-extinf-end":         3,
		"bad-target-missing":     1,
		"bad-skip-after-segment": 5,

		"bad-media-sequence-after-segment":               5,
		"bad-discontinuity-sequence-after-segment":       5,
		"bad-discontinuity-sequence-after-discontinuity": 4,

		"bad-part-before-discontinuity": 4,
		"bad-part-before-key":           4,
		"bad-part-before-map":           4,

		"bad-cue-out-duration":           3,
		"bad-cue-out-negative":           3,
		"bad-cue-out-attribute-duration": 3,
		"bad-cue-out-form":               3,
		"bad-cue-out-space":              3,
		"bad-cue-out-twice":              4,
		"bad-cue-out-cont-form":          3,
		"bad-cue-out-cont-duration":      3,
		"bad-cue-out-cont-elapsed":       3,
		"bad-cue-out-cont-base64":        3,
		"bad-cue-out-cont-duplicate":     3,
		"bad-cue-out-cont-quote":         3,
		"bad-cue-out-cont-twice":         4,
		"bad-cue-in-value":               3,
		"bad-cue-in-twice":               4,
		"bad-oatcls-base64":              3,
		"bad-oatcls-empty":               3,
		"bad-oatcls-long":                3,
		"bad-oatcls-twice":               4,
		"bad-scte35-cue-missing":         3,
		"bad-scte35-base64":              3,
		"bad-scte35-cue-out":             3,
		"bad-scte35-cue-in":              3,
		"bad-scte35-duration":            3,
		"bad-scte35-unquoted-quote":      3,
		"bad-splicepoint-base64":         3,
		"bad-splicepoint-twice":          4,
	}
	for name, line := range tests {
		t.Run(name, func(t *testing.T) {
			p, err := Parse(readFixture(t, name))
			var parseErr *ParseError
			if !errors.As(err, &parseErr) || p != nil {
				t.Fatalf("got (%v, %v), want a *ParseError", p, err)
			}
			if parseErr.Line != line {
				t.Errorf("got %v, want line %d", err, line)
			}
		})
	}
}

func TestParseErrorText(t *testing.T) {
	for text, want := range map[string]string{
		"#EXT-X-VERSION:9223372036854775808":                                      `version "9223372036854775808" is out of range`,
		`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="b",DEFAULT=YES,AUTOSELECT=NO`: "AUTOSELECT: must be YES when DEFAULT is YES",
	} {
		want = "m3u8: line 2: " + want
		if _, err := Parse([]byte("#EXTM3U\n" + text + "\n")); err == nil || err.Error() != want {
			t.Errorf("%s: got error %v, want %s", text, err, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	files, err := filepath.Glob("testdata/*.m3u8")
	if err != nil {
		f.Fatal(err)
	}
	for _, name := range files {
		f.Add(readFixture(f, strings.TrimSuffix(filepath.Base(name), ".m3u8")))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if p, err := Parse(data); err == nil {
			roundTrip(t, data)
			p.Validate()
		}
	})
}
