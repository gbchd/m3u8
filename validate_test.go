package m3u8

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// problems returns the errors of p as text, without the package name.
func problems(t *testing.T, p Playlist) []string {
	t.Helper()
	errs := p.Validate()
	list := make([]string, 0, len(errs))
	for _, err := range errs {
		var ruleErr *RuleError
		if !errors.As(err, &ruleErr) || ruleErr.Section == "" || errors.Unwrap(err) == nil {
			t.Errorf("got %v, want a *RuleError with a section", err)
		}
		list = append(list, strings.TrimPrefix(err.Error(), "m3u8: section "))
	}
	return list
}

func TestValidate(t *testing.T) {
	date := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	sec := func(n float64) *time.Duration {
		return new(time.Duration(n * float64(time.Second)))
	}
	dated := []Segment{{URI: "a", Duration: time.Second, ProgramDateTime: date}}
	ranges := func(list ...DateRange) *MediaPlaylist {
		return &MediaPlaylist{TargetDuration: time.Second, Segments: dated, DateRanges: list}
	}
	at := func(start, duration float64) Segment {
		return Segment{URI: "a", Duration: *sec(duration), ProgramDateTime: date.Add(*sec(start))}
	}
	ms := func(n float64) time.Time { return date.Add(*sec(n / 1000)) }
	year0 := Segment{URI: "a", Duration: 2 * time.Second, ProgramDateTime: time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)}
	hourLater := year0
	hourLater.ProgramDateTime = year0.ProgramDateTime.Add(time.Hour)
	undated := func(duration float64) Segment { return Segment{URI: "a", Duration: *sec(duration)} }
	cut := func(duration float64) Segment {
		return Segment{URI: "a", Duration: *sec(duration), Discontinuities: 1}
	}
	cutAt := func(start, duration float64) Segment {
		s := at(start, duration)
		s.Discontinuities = 1
		return s
	}
	gap := func(duration, part float64) Segment {
		return Segment{URI: "a", Duration: *sec(duration), Gap: true, Parts: []Part{{URI: "b", Duration: *sec(part), Gap: true}}}
	}
	groups := func(a, b Rendition) *MultivariantPlaylist {
		a.Type, a.GroupID, a.Name = MediaTypeAudio, "a", "n"
		b.Type, b.GroupID, b.Name = MediaTypeAudio, "b", "n"
		return &MultivariantPlaylist{Renditions: []Rendition{a, b}}
	}
	dates := func(list ...Segment) *MediaPlaylist {
		return &MediaPlaylist{Version: 3, TargetDuration: 100 * time.Second, Segments: list}
	}
	parted := func(duration, part float64) Segment {
		return Segment{URI: "a", Duration: *sec(duration), Parts: []Part{{URI: "b", Duration: *sec(part)}}}
	}
	parts := func(list ...Segment) *MediaPlaylist {
		return &MediaPlaylist{TargetDuration: 4 * time.Second, PartTarget: sec(5), ServerControl: &ServerControl{PartHoldBack: sec(10)}, Segments: list}
	}
	undatedPending := func(list ...float64) *Segment {
		s := &Segment{}
		for _, duration := range list {
			s.Parts = append(s.Parts, Part{URI: "b", Duration: *sec(duration), Independent: true})
		}
		return s
	}
	pending := func(start float64, list ...float64) *Segment {
		s := undatedPending(list...)
		s.ProgramDateTime = date.Add(*sec(start))
		return s
	}
	live := func(p *Segment, list ...Segment) *MediaPlaylist {
		return &MediaPlaylist{
			Version: 3, TargetDuration: 100 * time.Second, PartTarget: sec(100), ServerControl: &ServerControl{PartHoldBack: sec(200)},
			Segments: list, Pending: p,
		}
	}
	const (
		interstitial = "com.apple.hls.interstitial"
		preload      = "com.apple.hls.preload"
	)
	tests := map[string]struct {
		playlist Playlist
		want     []string
	}{
		"nil media":         {(*MediaPlaylist)(nil), nil},
		"nil multivariant":  {(*MultivariantPlaylist)(nil), nil},
		"zero media":        {&MediaPlaylist{}, nil},
		"zero multivariant": {&MultivariantPlaylist{}, nil},
		"zero values": {&MediaPlaylist{
			ServerControl: &ServerControl{}, Segments: []Segment{{}}, Pending: &Segment{Parts: []Part{{}}, Map: &Map{}, Keys: []Key{{}}},
			PreloadHints: []PreloadHint{{}}, DateRanges: []DateRange{{}}, Start: &Start{}, Defines: []Define{{}},
		}, []string{
			"8: Pending: EXT-X-MAP without EXT-X-I-FRAMES-ONLY needs EXT-X-VERSION 6 or higher",
			"8: Defines[0]: EXT-X-DEFINE needs EXT-X-VERSION 8 or higher",
			"4.4.1.2: EXT-X-VERSION is missing, the playlist needs 8",
			"4.4.3.7: Pending: EXT-X-PART needs EXT-X-PART-INF",
			"4.4.5.1: EXT-X-DATERANGE needs an EXT-X-PROGRAM-DATE-TIME",
			"4.4.5.1: DateRanges[0]: START-DATE is missing",
		}},
		"zero multivariant values": {&MultivariantPlaylist{
			Renditions: []Rendition{{}}, Variants: []Variant{{}}, IFrameVariants: []IFrameVariant{{}},
			SessionData: []SessionData{{}}, SessionKeys: []Key{{}}, ContentSteering: &ContentSteering{},
		}, nil},

		"version of each feature": {&MediaPlaylist{
			Version: 1, IFramesOnly: true, Skip: &Skip{RecentlyRemovedDateRanges: []string{}},
			Defines: []Define{{Import: "a"}, {QueryParam: "b"}}, ServerControl: &ServerControl{CanSkipUntil: sec(6)},
			Segments: []Segment{{Duration: time.Second}, {
				Duration: time.Millisecond, ByteRange: &ByteRange{}, Map: &Map{},
				KeysBeforeMap: []Key{{Method: KeyMethodSampleAES, IV: "0x1", KeyFormat: "a", KeyFormatVersions: "1"}},
			}},
		}, []string{
			"8: Segments[1]: IV needs EXT-X-VERSION 2 or higher",
			"8: Segments[1]: EXTINF with a fraction needs EXT-X-VERSION 3 or higher",
			"8: Segments[1]: EXT-X-BYTERANGE needs EXT-X-VERSION 4 or higher",
			"8: Segments[1]: METHOD=SAMPLE-AES needs EXT-X-VERSION 5 or higher",
			"8: Segments[1]: KEYFORMAT needs EXT-X-VERSION 5 or higher",
			"8: Segments[1]: KEYFORMATVERSIONS needs EXT-X-VERSION 5 or higher",
			"8: IFramesOnly: EXT-X-I-FRAMES-ONLY needs EXT-X-VERSION 4 or higher",
			"8: Segments[1]: EXT-X-MAP needs EXT-X-VERSION 5 or higher",
			"8: Defines[0]: EXT-X-DEFINE needs EXT-X-VERSION 8 or higher",
			"8: Defines[1]: QUERYPARAM needs EXT-X-VERSION 11 or higher",
			"8: Skip: EXT-X-SKIP needs EXT-X-VERSION 9 or higher",
			"8: Skip: EXT-X-SKIP of date ranges needs EXT-X-VERSION 10 or higher",
			"4.4.1.2: EXT-X-VERSION is 1, the playlist needs 11",
		}},
		"version of SAMPLE-AES-CTR": {&MediaPlaylist{Segments: []Segment{{
			Duration: time.Second, Keys: []Key{{Method: KeyMethodSampleAESCTR, URI: "a"}},
		}}}, nil},
		"whitespace in media URIs": {&MediaPlaylist{
			Version: 6, PartTarget: sec(0), ServerControl: &ServerControl{PartHoldBack: sec(0)},
			Segments: []Segment{{
				URI: "a", Map: &Map{URI: "b c"}, Parts: []Part{{URI: "d e"}, {URI: "{$f} g"}},
				Keys: []Key{{Method: KeyMethodSampleAES, URI: "h i"}},
			}, {Keys: []Key{{Method: KeyMethodSampleAES, URI: "r s"}}}},
			PreloadHints: []PreloadHint{{URI: "j k"}}, RenditionReports: []RenditionReport{{URI: "l m"}},
			Pending: &Segment{Keys: []Key{{Method: KeyMethodSampleAES, URI: "n o"}}, Parts: []Part{{URI: "p q"}}},
		}, []string{
			`4.1: Segments[0]: key URI "h i" contains whitespace`,
			`4.1: Segments[0]: map URI "b c" contains whitespace`,
			`4.1: Segments[0].Parts[0]: URI "d e" contains whitespace`,
			`4.1: Segments[1]: key URI "r s" contains whitespace`,
			`4.1: Pending: key URI "n o" contains whitespace`,
			`4.1: Pending.Parts[0]: URI "p q" contains whitespace`,
			`4.1: PreloadHints[0]: URI "j k" contains whitespace`,
			`4.1: RenditionReports[0]: URI "l m" contains whitespace`,
		}},
		"whitespace in a multivariant playlist": {&MultivariantPlaylist{
			Renditions:      []Rendition{{URI: "a b", Language: "{$c} d", Name: "e f", Characteristics: []string{"a", "{$c} d", " b", " c"}}},
			Variants:        []Variant{{StreamInfo: StreamInfo{SupplementalCodecs: []string{"g h", "g i"}, AllowedCPC: []string{"a:B", " c:D"}}}},
			IFrameVariants:  []IFrameVariant{{StreamInfo{URI: "i j", Codecs: []string{"k l", "k m"}}}},
			SessionData:     []SessionData{{URI: "m n", Value: "o p"}},
			SessionKeys:     []Key{{URI: "q r"}},
			ContentSteering: &ContentSteering{ServerURI: "s t"},
		}, []string{
			`4.1: Renditions[0]: URI "a b" contains whitespace`,
			`4.1: Renditions[0]: CHARACTERISTICS " b" contains whitespace`,
			`4.1: Variants[0]: SUPPLEMENTAL-CODECS "g h" contains whitespace`,
			`4.1: IFrameVariants[0]: CODECS "k l" contains whitespace`,
			`4.1: IFrameVariants[0]: URI "i j" contains whitespace`,
			`4.1: SessionData[0]: URI "m n" contains whitespace`,
			`4.1: SessionKeys[0]: URI "q r" contains whitespace`,
			`4.1: ContentSteering: SERVER-URI "s t" contains whitespace`,
		}},

		"largest durations": {&MediaPlaylist{
			Version: 3, TargetDuration: 1<<63 - 1, PartTarget: new(time.Duration(1<<63 - 1)),
			ServerControl: &ServerControl{HoldBack: sec(1), PartHoldBack: new(time.Duration(1<<63 - 1)), CanSkipUntil: sec(1)},
			Segments: []Segment{{Duration: 1<<63 - 1, ProgramDateTime: date, Parts: []Part{
				{Duration: 1<<63 - 1}, {Duration: 1<<63 - 1}, {Duration: 1<<63 - 1},
			}}, {Parts: []Part{{Duration: 1<<63 - 1}, {Duration: 1<<63 - 1}, {Duration: 1<<63 - 1}}}},
		}, []string{
			"4.4.3.8: CAN-SKIP-UNTIL is below six times EXT-X-TARGETDURATION",
			"4.4.3.8: HOLD-BACK is below three times EXT-X-TARGETDURATION",
			"4.4.3.8: PART-HOLD-BACK is below twice PART-TARGET",
			"3.2: Segments[1]: parts are longer than EXTINF",
		}},
		"I-frame byte ranges": {&MediaPlaylist{
			Version: 5, IFramesOnly: true, Segments: []Segment{
				{URI: "a", Map: &Map{URI: "a", ByteRange: &ByteRange{Length: 10, Offset: new(uint64(10))}}, ByteRange: &ByteRange{Length: 5, Offset: new(uint64(5))}},
				{URI: "a", ByteRange: &ByteRange{Length: 1}},
				{URI: "a"},
				{URI: "a", ByteRange: &ByteRange{Length: 1}},
				{URI: "b", ByteRange: &ByteRange{Length: 1, Offset: new(uint64(10))}},
				{URI: "a", ByteRange: &ByteRange{Length: 1<<64 - 1, Offset: new(uint64(19))}},
				{URI: "a", ByteRange: &ByteRange{Offset: new(uint64(15))}},
				{URI: "{$a}", Map: &Map{URI: "{$a}", ByteRange: &ByteRange{Length: 1, Offset: new(uint64)}}, ByteRange: &ByteRange{Length: 1, Offset: new(uint64)}},
				{URI: "a", Map: &Map{URI: "a", ByteRange: &ByteRange{Text: "{$a}"}}, ByteRange: &ByteRange{Length: 1, Offset: new(uint64)}},
				{URI: "a", Map: &Map{URI: "a"}, ByteRange: &ByteRange{Length: 1, Offset: new(uint64)}},
			},
		}, []string{
			"4.4.3.6: Segments[1]: byte range of an I-frame overlaps EXT-X-MAP",
			"4.4.3.6: Segments[5]: byte range of an I-frame overlaps EXT-X-MAP",
		}},
		"key of a map": {&MediaPlaylist{Version: 6, Segments: []Segment{
			{Keys: []Key{{Method: KeyMethodAES128}}, Map: &Map{}}, // the key comes after the map
			{Map: &Map{}},
			{KeysBeforeMap: []Key{{Method: KeyMethodAES128, KeyFormat: "a"}, {Method: KeyMethodAES128, IV: "0x1"}}, Map: &Map{}},
			{KeysBeforeMap: []Key{{Method: KeyMethodSampleAES, KeyFormat: "a"}}, Map: &Map{}},
			{KeysBeforeMap: []Key{{Method: KeyMethodAES128}, {Method: KeyMethodSampleAES, KeyFormat: "{$a}"}}, Map: &Map{}},
			{KeysBeforeMap: []Key{{Method: KeyMethodAES128, KeyFormat: "{$a}"}}, Map: &Map{}},
			{KeysBeforeMap: []Key{{Method: KeyMethodSampleAES, KeyFormat: "a"}}, Map: &Map{}},
			{KeysBeforeMap: []Key{{Method: KeyMethodAES128}, {Method: KeyMethodNone}}, Map: &Map{}},
		}}, []string{
			"4.4.4.5: Segments[1]: EXT-X-MAP is encrypted with AES-128, so its EXT-X-KEY needs an IV",
			"4.4.4.5: Segments[2]: EXT-X-MAP is encrypted with AES-128, so its EXT-X-KEY needs an IV",
			"4.4.4.5: Segments[5]: EXT-X-MAP is encrypted with AES-128, so its EXT-X-KEY needs an IV",
		}},
		// Without KEYFORMAT, the second key would not replace the first one.
		"default key format of a map": {&MediaPlaylist{Version: 6, Segments: []Segment{{
			KeysBeforeMap: []Key{{Method: KeyMethodAES128}, {Method: KeyMethodAES128, IV: "0x1", KeyFormat: "identity"}}, Map: &Map{},
		}}}, nil},
		"sums of parts": {parts(
			parted(4, 4.5), parted(4, 4.6), parted(4, 3.5), parted(4, 3.4),
		), []string{"3.2: Segments[1]: parts are longer than EXTINF", "3.2: Segments[3]: parts are shorter than EXTINF"}},
		"parts that are too short": {parts(parted(4, 4), parted(4, 1)), []string{"3.2: Segments[1]: parts are shorter than EXTINF"}},
		"sum of parts above the largest duration": {&MediaPlaylist{
			TargetDuration: 4 * time.Second, PartTarget: sec(4e9), ServerControl: &ServerControl{PartHoldBack: sec(8e9)},
			Segments: []Segment{{Duration: 4 * time.Second, Parts: slices.Repeat([]Part{{Duration: 4e9 * time.Second}}, 3)}},
		}, []string{"3.2: Segments[0]: parts are longer than EXTINF"}},
		"largest HOLD-BACK": {&MediaPlaylist{
			TargetDuration: 9223372036 * time.Second, ServerControl: &ServerControl{HoldBack: new(9223372036 * time.Second)},
		}, []string{"4.4.3.8: HOLD-BACK is below three times EXT-X-TARGETDURATION"}},
		"parts of a gap without a part target": {&MediaPlaylist{Segments: []Segment{{Gap: true, Parts: []Part{{}}}}}, []string{
			"4.4.3.7: Segments[0]: EXT-X-PART needs EXT-X-PART-INF",
			"6.2.1: Segments[0].Parts[0]: part of a gap segment needs GAP=YES",
		}},
		// The first segment that has parts can have lost some.
		"lost parts":                             {parts(parted(4, 1), parted(4, 4)), nil},
		"lost parts after a segment without any": {parts(undated(4), parted(4, 1)), nil},
		"offset after skipped segments": {&MediaPlaylist{
			Version: 9, IFramesOnly: true, Skip: &Skip{SkippedSegments: 1}, ServerControl: &ServerControl{CanSkipUntil: sec(6)},
			Segments: []Segment{{URI: "a", Map: &Map{URI: "a", ByteRange: &ByteRange{Length: 10, Offset: new(uint64)}}, ByteRange: &ByteRange{Length: 1}}},
		}, nil},
		"pending parts": {&MediaPlaylist{
			PartTarget: sec(1), ServerControl: &ServerControl{PartHoldBack: sec(2)}, TargetDuration: 5 * time.Second,
			Segments: dated,
			Pending: &Segment{Gap: true, ProgramDateTime: date, Parts: []Part{
				{Duration: 849 * time.Millisecond, Gap: true}, {Duration: 849 * time.Millisecond}, {Duration: 850 * time.Millisecond, Gap: true}, {Duration: 2 * time.Second},
			}},
		}, []string{
			"6.2.1: Pending.Parts[1]: part of a gap segment needs GAP=YES",
			"6.2.1: Pending.Parts[3]: part of a gap segment needs GAP=YES",
			"4.4.4.9: Pending.Parts[3]: DURATION is above PART-TARGET",
			"6.2.1: Pending: its dates overlap those of Segments[0]",
		}},

		"pending parts above the target duration": {&MediaPlaylist{
			TargetDuration: 6 * time.Second, PartTarget: sec(1), ServerControl: &ServerControl{PartHoldBack: sec(2)},
			Pending: &Segment{Parts: slices.Repeat([]Part{{Duration: time.Second}}, 20)},
		}, []string{"6.2.1: Pending: parts are longer than EXT-X-TARGETDURATION"}},
		"pending parts as long as the target duration": {&MediaPlaylist{
			TargetDuration: 6 * time.Second, PartTarget: sec(1), ServerControl: &ServerControl{PartHoldBack: sec(2)},
			Pending: &Segment{Parts: slices.Repeat([]Part{{Duration: time.Second}}, 6)},
		}, nil},
		// The sum of 6.5 s can be rounded up.
		"pending parts of a rounded target duration": {&MediaPlaylist{
			TargetDuration: 6 * time.Second, PartTarget: sec(1), ServerControl: &ServerControl{PartHoldBack: sec(2)},
			Pending: &Segment{Parts: append(slices.Repeat([]Part{{Duration: time.Second}}, 6), Part{Duration: time.Second / 2})},
		}, nil},
		"largest pending parts": {&MediaPlaylist{
			Version: 3, TargetDuration: 1<<63 - 1, PartTarget: new(time.Duration(1<<63 - 1)), ServerControl: &ServerControl{PartHoldBack: new(time.Duration(1<<63 - 1))},
			Segments: []Segment{at(10, 10.5)}, Pending: &Segment{ProgramDateTime: date, Parts: slices.Repeat([]Part{{Duration: 1<<63 - 1}}, 3)},
		}, []string{
			"4.4.3.8: PART-HOLD-BACK is below twice PART-TARGET",
			"6.2.1: Pending: its dates overlap those of Segments[0]",
		}},

		"range tags": {ranges(
			DateRange{ID: "a", Class: "x", StartDate: date, EndDate: date.Add(-time.Second)},
			DateRange{ID: "a", Class: "y", StartDate: date.Add(1), EndDate: date},
			DateRange{ID: "b", EndOnNext: true, EndDateText: "{$a}", Duration: sec(1), Cue: []Cue{CuePost, CuePre}},
			DateRange{ID: "c", StartDateText: "{$a}", EndDate: date},
			DateRange{ID: "c", StartDate: date.In(time.FixedZone("", 3600)), Class: "{$a}", Extensions: []Attribute{{Name: "X-A", Value: "1"}}},
			DateRange{ID: "c", StartDate: date, Class: "x", Extensions: []Attribute{{Name: "X-A", Value: "1", Quoted: true}}},
			DateRange{ID: "d", StartDate: date, EndDate: date.Add(time.Second), Duration: new(time.Second + 999*time.Microsecond)},
			DateRange{ID: "e", StartDate: date, EndDate: date.Add(time.Second), Duration: new(time.Second - time.Millisecond)},
		), []string{
			"4.4.5.1: DateRanges[1]: CLASS differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[1]: START-DATE differs from an earlier tag with the same ID",
			"6.2.1: DateRanges[1]: ID is used again for a range with another START-DATE",
			"4.4.5.1: DateRanges[1]: END-DATE differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[2]: START-DATE is missing",
			"4.4.5.1: DateRanges[2]: END-ON-NEXT needs CLASS",
			"4.4.5.1: DateRanges[5]: X-A differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[2]: CUE has both PRE and POST",
			"4.4.5.1: DateRanges[2]: END-ON-NEXT does not allow DURATION",
			"4.4.5.1: DateRanges[2]: END-ON-NEXT does not allow END-DATE",
			"4.4.5.1: DateRanges[0]: END-DATE is before START-DATE",
			"4.4.5.1: DateRanges[7]: END-DATE is not START-DATE plus DURATION",
		}},
		"END-DATE that is too early": {ranges(DateRange{ID: "a", StartDate: date, EndDate: date.Add(5 * time.Second), Duration: sec(9)}),
			[]string{"4.4.5.1: DateRanges[0]: END-DATE is not START-DATE plus DURATION"}},
		// Another tag can be of the same range, and have what is missing.
		"range ID with a variable": {ranges(
			DateRange{ID: "{$a}", StartDate: date, Class: "c", Duration: sec(5)},
			DateRange{ID: "{$a}", StartDate: date.Add(1), Class: "c", EndOnNext: true},
			DateRange{ID: "b", EndOnNext: true},
			DateRange{ID: "d", Class: interstitial},
			DateRange{ID: "e", Class: preload},
			DateRange{ID: "f", Class: preload, Cue: []Cue{CuePre}},
		), []string{"F: DateRanges[5]: preload does not allow CUE"}},
		"skipped date ranges": {&MediaPlaylist{
			Version: 10, Skip: &Skip{RecentlyRemovedDateRanges: []string{}}, ServerControl: &ServerControl{CanSkipUntil: sec(6)},
			Segments: dated, DateRanges: []DateRange{{ID: "a", EndOnNext: true}, {ID: "b", Class: interstitial}, {ID: "c", Class: preload}},
		}, nil},
		"skipped segments": {&MediaPlaylist{
			Version: 9, Skip: &Skip{SkippedSegments: 1}, ServerControl: &ServerControl{CanSkipUntil: sec(6)},
			Segments: []Segment{{Duration: time.Second}}, DateRanges: []DateRange{{ID: "a", StartDate: date}, {ID: "b"}},
		}, []string{"4.4.5.1: DateRanges[1]: START-DATE is missing"}},
		"no skipped segments": {&MediaPlaylist{
			Version: 9, Skip: &Skip{}, ServerControl: &ServerControl{CanSkipUntil: sec(6)},
			Segments: []Segment{{Duration: time.Second}}, DateRanges: []DateRange{{ID: "a", StartDate: date}},
		}, []string{"4.4.5.1: EXT-X-DATERANGE needs an EXT-X-PROGRAM-DATE-TIME"}},
		"CUE of one range": {ranges(
			DateRange{ID: "a", StartDate: date, Cue: []Cue{CuePre}}, DateRange{ID: "a", Cue: []Cue{CuePost}},
		), []string{"4.4.5.1: DateRanges[1]: CUE differs from an earlier tag with the same ID"}},
		"ranges inside a long one": {ranges(
			DateRange{ID: "a", Class: "c", StartDate: date, Duration: sec(100)},
			DateRange{ID: "b", Class: "c", StartDate: date.Add(10 * time.Second), Duration: sec(10)},
			DateRange{ID: "d", Class: "c", StartDate: date.Add(30 * time.Second), Duration: sec(10)},
			DateRange{ID: "e", Class: "c", StartDate: date.Add(200 * time.Second), EndOnNext: true},
		), []string{
			"4.4.5.1: DateRanges[1]: overlaps DateRanges[0] of the same CLASS, which uses END-ON-NEXT",
			"4.4.5.1: DateRanges[2]: overlaps DateRanges[0] of the same CLASS, which uses END-ON-NEXT",
		}},
		"Following Range in an earlier tag": {ranges(
			DateRange{ID: "a", Class: "c", StartDate: date.Add(10 * time.Second), Duration: sec(5)},
			DateRange{ID: "b", Class: "c", StartDate: date.Add(20 * time.Second)},
			DateRange{ID: "d", Class: "c", StartDate: date, EndOnNext: true},
			DateRange{ID: "e", Class: "c", StartDate: date.Add(5 * time.Second), EndOnNext: true},
			DateRange{ID: "f", Class: "c", StartDate: date.Add(5 * time.Second), Duration: sec(1)},
		), []string{"4.4.5.1: DateRanges[3]: overlaps DateRanges[4] of the same CLASS, which uses END-ON-NEXT"}},
		"start dates of variables": {ranges(
			DateRange{ID: "a", Class: "c", StartDateText: "{$a}", Duration: sec(5)},
			DateRange{ID: "b", Class: "c", StartDateText: "{$b}", EndOnNext: true},
		), nil},
		"overlapping ranges": {ranges(
			DateRange{ID: "a", Class: "c", StartDate: ms(20), Duration: sec(0.01)},
			DateRange{ID: "b", Class: "c", StartDate: date, EndOnNext: true},                                                    // to 10
			DateRange{ID: "d", Class: "c", StartDate: ms(10), EndDate: ms(25)},                                                  // overlaps a
			DateRange{ID: "e", Class: "c", StartDate: ms(30)},                                                                   // touches a
			DateRange{ID: "f", Class: "c", StartDate: date, Duration: sec(0.001)},                                               // overlaps b
			DateRange{ID: "g", Class: "c", StartDate: ms(40), EndDateText: "{$a}"},                                              // not known
			DateRange{ID: "h", Class: "c", StartDate: ms(50)},                                                                   //
			DateRange{ID: "i", Class: "{$c}", StartDate: ms(50), EndOnNext: true},                                               // not known
			DateRange{ID: "j", Class: "d", StartDate: date, Duration: sec(2)}, DateRange{ID: "k", Class: "d", StartDate: ms(1)}, // no END-ON-NEXT
		), []string{
			"4.4.5.1: DateRanges[1]: overlaps DateRanges[4] of the same CLASS, which uses END-ON-NEXT",
			"4.4.5.1: DateRanges[0]: overlaps DateRanges[2] of the same CLASS, which uses END-ON-NEXT",
		}},
		"classes": {ranges(
			DateRange{ID: "a", StartDate: date, Class: interstitial, Extensions: []Attribute{
				{"X-ASSET-URI", "{$a}", true}, {"X-ASSET-LIST", "{$a}", false}, {"X-RESUME-OFFSET", "0x1", false},
				{"X-PLAYOUT-LIMIT", "{$a}", false}, {"X-SKIP-CONTROL-LABEL-ID", "{$a}1", true}, {"X-OTHER", "1", false},
				{"X-SNAP", "{$a}, IN", true}, {"X-SKIP-CONTROL-OFFSET", "{$a}", false},
			}},
			DateRange{ID: "b", StartDate: date, Class: preload, Extensions: []Attribute{{"X-URI", "{$a}", false}, {"X-TARGET-ID", "1", false}}},
			DateRange{ID: "c", StartDate: date, Class: "com.example", Extensions: []Attribute{{"X-ASSET-URI", "1", false}}},
			DateRange{ID: "d", StartDate: date, Class: interstitial, Extensions: []Attribute{{"X-ASSET-URI", "{$a}", true}, {"X-PLAYOUT-LIMIT", "{$a}", true}, {"X-RESUME-OFFSET", "{$a}", false}}},
		), []string{
			"F: DateRanges[1]: preload needs X-TARGET-CLASS",
			"F: DateRanges[1]: preload needs DURATION or END-DATE",
			"4.4.5.1: DateRanges[0]: X-ASSET-LIST of an interstitial is not a quoted-string",
			"4.4.5.1: DateRanges[0]: X-RESUME-OFFSET of an interstitial is not a signed-decimal-floating-point",
			"F: DateRanges[1]: X-URI of a preload is not a quoted-string",
			"F: DateRanges[1]: X-TARGET-ID of a preload is not a quoted-string",
			"4.4.5.1: DateRanges[3]: X-PLAYOUT-LIMIT of an interstitial is not a decimal-floating-point",
			"D.2: DateRanges[0]: interstitial has both X-ASSET-URI and X-ASSET-LIST",
		}},
		"lists of an interstitial": {ranges(DateRange{ID: "a", StartDate: date, Class: interstitial, Extensions: []Attribute{
			{"X-ASSET-LIST", "a", true}, {"X-SNAP", "OUT, IN", true}, {"X-RESTRICT", ",SKIP", true},
		}}, DateRange{ID: "b", StartDate: date, Class: interstitial, Extensions: []Attribute{
			{"X-ASSET-LIST", "a", true}, {"X-SNAP", "OUT,FUTURE", true}, {"X-RESTRICT", "SKIP", false},
		}}), []string{
			"4.4.5.1: DateRanges[0]: X-SNAP of an interstitial is not an enumerated-string-list",
			"4.4.5.1: DateRanges[0]: X-RESTRICT of an interstitial is not an enumerated-string-list",
			"4.4.5.1: DateRanges[1]: X-RESTRICT of an interstitial is not an enumerated-string-list",
		}},
		"whitespace in URIs of date ranges": {ranges(
			DateRange{ID: "a", StartDate: date, Class: interstitial, Extensions: []Attribute{{"X-ASSET-URI", "http://h/a b", true}}},
			DateRange{ID: "b", StartDate: date, Class: interstitial, Extensions: []Attribute{{"X-ASSET-LIST", "c d", true}}},
			DateRange{ID: "c", StartDate: date, Class: preload, Duration: sec(1), Extensions: []Attribute{
				{"X-URI", "e f", true}, {"X-TARGET-ID", "g h", true}, {"X-TARGET-CLASS", "i", true},
			}},
			DateRange{ID: "d", StartDate: date, Class: interstitial, Extensions: []Attribute{{"X-ASSET-URI", "http://{$a} b", true}}},
			DateRange{ID: "e", StartDate: date, Class: "c", Extensions: []Attribute{{"X-ASSET-URI", "a b", true}, {"X-URI", "a b", true}}},
		), []string{
			`4.1: DateRanges[0]: X-ASSET-URI "http://h/a b" contains whitespace`,
			`4.1: DateRanges[1]: X-ASSET-LIST "c d" contains whitespace`,
			`4.1: DateRanges[2]: X-URI "e f" contains whitespace`,
		}},
		// A tag can leave out only what the first tag with its ID has.
		"attributes only in a later tag": {ranges(
			DateRange{ID: "a", StartDate: date, EndOnNext: true}, DateRange{ID: "a", Class: "c"},
			DateRange{ID: "b", StartDate: date, Class: interstitial},
			DateRange{ID: "b", Extensions: []Attribute{{"X-ASSET-URI", "http://h/a", true}}},
			DateRange{ID: "b", Class: interstitial},
			DateRange{ID: "c", StartDate: date, Class: preload},
			DateRange{ID: "c", Duration: sec(1), Extensions: []Attribute{{"X-URI", "a", true}, {"X-TARGET-ID", "b", true}, {"X-TARGET-CLASS", "c", true}}},
			DateRange{ID: "d", StartDate: date}, DateRange{ID: "d", Class: "d"}, DateRange{ID: "d", Class: "d"}, DateRange{ID: "d", EndOnNext: true},
			DateRange{ID: "e", StartDate: date, Class: "{$a}"}, DateRange{ID: "e", Class: interstitial},
			DateRange{ID: "f", StartDate: date}, DateRange{ID: "f", Class: interstitial, Extensions: []Attribute{{"X-ASSET-URI", "http://h/a", true}}}, DateRange{ID: "f", Class: interstitial},
			DateRange{ID: "g", StartDate: date}, DateRange{ID: "g", Class: interstitial, Extensions: []Attribute{{"X-ASSET-LIST", "a", true}}}, DateRange{ID: "g", Class: interstitial},
		), []string{
			"4.4.5.1: DateRanges[0]: END-ON-NEXT needs CLASS",
			"D.2: DateRanges[2]: interstitial needs X-ASSET-URI or X-ASSET-LIST",
			"F: DateRanges[5]: preload needs X-URI",
			"F: DateRanges[5]: preload needs X-TARGET-ID",
			"F: DateRanges[5]: preload needs X-TARGET-CLASS",
			"F: DateRanges[5]: preload needs DURATION or END-DATE",
			"4.4.5.1: DateRanges[10]: END-ON-NEXT needs CLASS",
			"D.2: DateRanges[12]: interstitial needs X-ASSET-URI or X-ASSET-LIST",
			"D.2: DateRanges[15]: interstitial needs X-ASSET-URI or X-ASSET-LIST",
			"D.2: DateRanges[18]: interstitial needs X-ASSET-URI or X-ASSET-LIST",
		}},
		"attribute of a tag between": {ranges(
			DateRange{ID: "a", StartDate: date}, DateRange{ID: "a", Class: "a"}, DateRange{ID: "a", EndOnNext: true},
		), []string{"4.4.5.1: DateRanges[2]: END-ON-NEXT needs CLASS"}},
		"attributes in the first tag": {ranges(
			DateRange{ID: "a", StartDate: date, Class: "c"}, DateRange{ID: "a", Class: "c"}, DateRange{ID: "a", EndOnNext: true},
			DateRange{ID: "b", StartDate: date}, DateRange{ID: "b", Class: interstitial, Extensions: []Attribute{{"X-ASSET-URI", "http://h/a", true}}},
			DateRange{ID: "d", StartDate: date, Duration: sec(1), Extensions: []Attribute{{"X-URI", "a", true}}},
			DateRange{ID: "d", Class: preload, Extensions: []Attribute{{"X-TARGET-ID", "b", true}, {"X-TARGET-CLASS", "c", true}}},
			DateRange{ID: "e", StartDate: date}, DateRange{ID: "e", Class: "e"}, DateRange{ID: "e", Class: "e", EndOnNext: true},
			DateRange{ID: "f", StartDate: date, Class: interstitial, Extensions: []Attribute{{"X-ASSET-LIST", "a", true}}},
			DateRange{ID: "f", Class: interstitial}, DateRange{ID: "f"},
		), nil},
		"range ID with a variable after the range": {ranges(
			DateRange{ID: "b", Duration: sec(1)}, DateRange{ID: "{$a}", StartDate: date}, DateRange{ID: "c"},
		), []string{"4.4.5.1: DateRanges[0]: START-DATE is missing"}},
		"range ID of a variable": {ranges(DateRange{ID: "b", StartDate: date}, DateRange{ID: "{$a}"}), nil},
		"hexadecimal prefixes": {ranges(
			DateRange{ID: "a", StartDate: date, SCTE35Cmd: "0X1F", Extensions: []Attribute{{"X-A", "0X1", false}, {"X-B", "0X1", true}}},
			DateRange{ID: "a", SCTE35Cmd: "0x1F", Extensions: []Attribute{{"X-A", "0x1", false}, {"X-B", "0x1", true}}},
			DateRange{ID: "b", StartDate: date, SCTE35Cmd: "0x1F"}, DateRange{ID: "b", SCTE35Cmd: "0x01F"},
			DateRange{ID: "c", StartDate: date, Class: "0X1"}, DateRange{ID: "c", Class: "0x1"},
		), []string{
			"4.4.5.1: DateRanges[1]: X-B differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: SCTE35-CMD differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[5]: CLASS differs from an earlier tag with the same ID",
		}},
		"numbers": {ranges(
			DateRange{ID: "a", StartDate: date, Extensions: []Attribute{{"X-A", "0", false}, {"X-B", "0", false}, {"X-C", "1", false}, {"X-D", ".5", false}, {"X-E", "-0.50", false}}},
			DateRange{ID: "a", Extensions: []Attribute{{"X-A", "0.0", false}, {"X-B", "-0", false}, {"X-C", "01.", false}, {"X-D", "0.50", false}, {"X-E", "-.5", false}}},
			DateRange{ID: "b", Class: "1", StartDate: date, Extensions: []Attribute{{"X-A", "10", false}, {"X-B", "1", false}, {"X-C", "1.5", false}, {"X-D", "1", false}, {"X-E", "1", true}, {"X-F", "1.5", false}}},
			DateRange{ID: "b", Class: "1.0", Extensions: []Attribute{{"X-A", "1", false}, {"X-B", "-1", false}, {"X-C", "15", false}, {"X-D", "1", true}, {"X-E", "1.0", true}, {"X-F", "1.05", false}}},
		), []string{
			"4.4.5.1: DateRanges[3]: CLASS differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: X-A differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: X-B differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: X-C differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: X-D differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: X-E differs from an earlier tag with the same ID",
			"4.4.5.1: DateRanges[3]: X-F differs from an earlier tag with the same ID",
		}},
		// Dates and durations can be rounded to the millisecond.
		"ranges that overlap by a rounding": {ranges(
			DateRange{ID: "a", Class: "a", StartDate: date, Duration: sec(15.0817334)}, DateRange{ID: "b", Class: "a", StartDate: date.Add(*sec(15.081)), EndOnNext: true},
			DateRange{ID: "c", Class: "c", StartDate: date, Duration: sec(15.082)}, DateRange{ID: "d", Class: "c", StartDate: date.Add(*sec(15.081)), EndOnNext: true},
		), []string{"4.4.5.1: DateRanges[3]: overlaps DateRanges[2] of the same CLASS, which uses END-ON-NEXT"}},
		// The range with END-ON-NEXT ends later than it starts, wherever that is.
		"range without a following one": {ranges(
			DateRange{ID: "a", Class: "a", StartDate: date, EndOnNext: true}, DateRange{ID: "b", Class: "a", StartDate: date, Duration: sec(5)},
			DateRange{ID: "c", Class: "c", StartDate: date, EndOnNext: true}, DateRange{ID: "d", Class: "c", StartDate: date, EndOnNext: true},
			DateRange{ID: "e", Class: "e", StartDate: date, EndOnNext: true}, DateRange{ID: "f", Class: "e", StartDate: date, Duration: sec(0)},
			DateRange{ID: "g", Class: "g", StartDate: date, EndOnNext: true}, DateRange{ID: "h", Class: "g", StartDate: date},
		), []string{
			"4.4.5.1: DateRanges[1]: overlaps DateRanges[0] of the same CLASS, which uses END-ON-NEXT",
			"4.4.5.1: DateRanges[3]: overlaps DateRanges[2] of the same CLASS, which uses END-ON-NEXT",
		}},
		"smallest part target": {&MediaPlaylist{
			PartTarget: new(time.Duration(3)), ServerControl: &ServerControl{PartHoldBack: new(time.Duration(6))},
			Pending: &Segment{Parts: []Part{{Duration: 2}, {Duration: 3}}},
		}, []string{"4.4.4.9: Pending.Parts[0]: DURATION is below 85 % of PART-TARGET"}},
		"dates that go back": {dates(at(0, 10), at(-3600, 10), at(-10, 10), at(10, 10), at(0, 0)), nil},
		"dates of a loop":    {dates(at(0, 10), at(10, 10), at(0, 10)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		"dates after a jump": {dates(at(0, 10), at(-3600, 10), at(0, 10)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		// The last span overlaps the long one, which is not the one before it.
		"dates inside a long span": {dates(at(0, 10), undated(90.5), at(-50, 0.5), at(50, 10), at(80, 10)), []string{
			"6.2.1: Segments[3]: its dates overlap those of Segments[0]",
			"6.2.1: Segments[4]: its dates overlap those of Segments[0]",
		}},
		"dates of a loop without dates": {dates(at(0, 1), undated(1), undated(1), undated(1), undated(1), at(0.2, 1), undated(1), undated(1), undated(1)),
			[]string{"6.2.1: Segments[5]: its dates overlap those of Segments[0]"}},
		"dates that overlap by less than a second": {dates(at(0, 9.5), at(8.501, 9.5), at(-9.5, 0.5), at(-9.25, 9.5), at(5000, 0.5), at(5000.25, 0.1)), nil},
		"dates before the year 1":                  {dates(year0, hourLater), nil},
		"same date before the year 1":              {dates(year0, year0), []string{"6.2.1: Segments[1]: its dates overlap those of Segments[0]"}},
		"dates that overlap by a second":           {dates(at(0, 9.5), at(8.5, 9.5)), []string{"6.2.1: Segments[1]: its dates overlap those of Segments[0]"}},
		// Section 6.2.1 allows only a part of the segment before.
		"dates of a whole short segment": {dates(at(0, 9.5), undated(0.5), at(9.25, 9.5), at(100.25, 0.5), at(100, 9.5), at(200.25, 1), at(200, 1.5)), []string{
			"6.2.1: Segments[2]: its dates overlap those of Segments[0]",
			"6.2.1: Segments[4]: its dates overlap those of Segments[3]",
		}},
		"dates of a whole first segment":       {dates(at(10, 0.6), undated(0.6), at(9, 1.6)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		"dates of a part of the first segment": {dates(at(10, 0.6), undated(0.6), at(9, 1.59)), nil},
		// Each EXTINF can be rounded up by half a second (Section 4.4.4.1).
		"dates and rounded durations": {dates(at(0, 10), undated(10), undated(10), at(27.6, 10), at(36.2, 10),
			at(100, 10.25), undated(1), at(110.2, 0.6), at(200, 10.2), undated(0.9), at(210.1, 0.5)), nil},
		"dates and rounded durations that are too long": {dates(at(0, 10), undated(10), undated(10), at(27.4, 10)),
			[]string{"6.2.1: Segments[3]: its dates overlap those of Segments[0]"}},
		// A pending segment is at least as long as its parts, and can still end before
		// the next one starts.
		"date of a pending segment":                     {live(pending(8, 1), at(0, 9.5)), []string{"6.2.1: Pending: its dates overlap those of Segments[0]"}},
		"date of a pending segment with short parts":    {live(pending(8, 0.999), at(0, 9.5)), nil},
		"date of a pending segment without parts":       {live(pending(8), at(0, 9.5)), nil},
		"date of a pending segment before a short one":  {live(pending(9.2), at(10, 0.1)), nil},
		"date of a pending segment before a longer one": {live(pending(8.5, 3.5), at(10, 10.5)), []string{"6.2.1: Pending: its dates overlap those of Segments[0]"}},
		"dates of many pending parts":                   {live(pending(0, 5, 5), at(6, 6)), []string{"6.2.1: Pending: its dates overlap those of Segments[0]"}},
		"date of a pending segment after the others":    {live(pending(20.5, 3.5), at(10, 10.5)), nil},
		"same date as a pending segment":                {live(pending(0), at(0, 9.5)), []string{"6.2.1: Pending: its dates overlap those of Segments[0]"}},
		// MarshalText does not write the Duration.
		"pending segment without a date": {live(&Segment{Duration: 10 * time.Second, Gap: true}, at(5, 10), at(0, 4)), nil},
		"pending parts without a date": {
			live(undatedPending(1, 1, 1, 1), at(6, 6), at(0, 6)),
			[]string{"6.2.1: Segments[1]: its dates overlap those of Segments[0]"},
		},
		"pending parts without a date and a duration": {
			live(&Segment{Duration: 10 * time.Second, Parts: undatedPending(1.5).Parts}, at(6, 6), at(0, 6)),
			[]string{"6.2.1: Segments[1]: its dates overlap those of Segments[0]"},
		},
		"pending segment without a date or parts": {live(&Segment{}, at(10, 1.5), at(0.5, 10.499999999)), nil},
		"one pending part without a date":         {live(undatedPending(1), at(6, 6), at(0, 6)), nil},
		// The dates before the first one go backward from it (Section 6.3.3).
		"dates before the first date":                     {dates(undated(10.5), at(10.5, 10.5), at(0, 10.5)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		"dates before the first date of several segments": {dates(undated(5.5), Segment{}, undated(5), at(10.5, 10.5), at(-9, 11)), []string{"6.2.1: Segments[4]: its dates overlap those of Segments[0]"}},
		"dates before the first date and skipped segments": {&MediaPlaylist{
			Version: 9, TargetDuration: 11 * time.Second, Skip: &Skip{SkippedSegments: 1}, ServerControl: &ServerControl{CanSkipUntil: sec(66)},
			Segments: []Segment{undated(10.5), at(10.5, 10.5), at(0, 10.5)},
		}, nil},
		// The first segment can start at -0.5 s, 0 s or 0.5 s.
		"rounded dates before the first date":          {dates(undated(10), at(10, 10.5), at(-10, 11.499)), nil},
		"rounded dates before the first date, overlap": {dates(undated(10), at(10, 10.5), at(-10, 11.5)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		"only a pending date":                          {live(pending(0, 5), undated(10.5), undated(10.5)), nil},
		"small overlap before the first date":          {dates(undated(10.5), at(10.5, 10.5), at(-9.5, 10.499), at(0, 0.5), at(5, 0.5), at(10, 1.4)), nil},
		"largest durations before the first date": {&MediaPlaylist{
			Version: 3, Segments: []Segment{{Duration: 1<<63 - 1}, {Duration: 1<<63 - 1}, at(0, 10.5), at(-100, 10.5)},
		}, []string{"6.2.1: Segments[3]: its dates overlap those of Segments[0]"}},
		"date after an empty segment": {&MediaPlaylist{
			TargetDuration: time.Second, Segments: []Segment{{ProgramDateTime: date}, {ProgramDateTime: date}},
		}, nil},
		"end date of a variable": {ranges(
			DateRange{ID: "a", Class: "c", StartDate: date, EndOnNext: true, EndDateText: "{$a}"},
			DateRange{ID: "b", Class: "c", StartDate: date, Duration: sec(1)},
			DateRange{ID: "d", Class: "c", StartDate: date.Add(2 * time.Second)},
		), []string{"4.4.5.1: DateRanges[0]: END-ON-NEXT does not allow END-DATE"}},
		"class of a variable in a later tag": {ranges(
			DateRange{ID: "a", StartDate: date, Class: "c"}, DateRange{ID: "a", Class: "{$v}"},
		), nil},
		"dates of a whole last segment":       {dates(at(0, 10.5), undated(0.5), at(10.5, 5.5)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		"dates of a whole short last segment": {dates(at(0, 9.5), undated(0.5), at(9.25, 0.75)), []string{"6.2.1: Segments[2]: its dates overlap those of Segments[0]"}},
		"dates of a part of the last segment": {dates(at(0, 10), undated(0.5), at(9.75, 5.5)), nil},
		"dates after an empty segment":        {dates(at(10, 0), undated(0.6), at(9, 1.3)), nil},
		// An inserted ad has no known dates (Section 6.2.1).
		"ad without dates":                      {dates(at(0, 9.6), cut(9.6), undated(9.6), at(9.6, 9.6)), nil},
		"ad without dates, overlap before it":   {dates(at(0, 9.6), undated(9.6), cut(9.6), at(9.6, 9.6)), []string{"6.2.1: Segments[3]: its dates overlap those of Segments[0]"}},
		"ad before the first date":              {dates(cut(10.5), cutAt(10.5, 10.5), at(0, 10.5)), nil},
		"ad and segments before the first date": {dates(undated(50.5), cut(10.5), at(10.5, 10.5), at(0, 10.5)), []string{"6.2.1: Segments[3]: its dates overlap those of Segments[1]"}},
		"short parts of a gap segment":          {parts(parted(4, 4), gap(4, 1)), nil},
		"long parts of a gap segment":           {parts(gap(4, 5)), nil},
		"short parts after a gap segment":       {parts(gap(4, 4), parted(4, 1)), []string{"3.2: Segments[1]: parts are shorter than EXTINF"}},
		"map and range of a pending segment": {&MediaPlaylist{Version: 6, TargetDuration: time.Second, Pending: &Segment{
			KeysBeforeMap: []Key{{Method: KeyMethodAES128, URI: "k"}}, Map: &Map{URI: "m"},
		}}, []string{"4.4.4.5: Pending: EXT-X-MAP is encrypted with AES-128, so its EXT-X-KEY needs an IV"}},
		"range of a pending segment": {&MediaPlaylist{TargetDuration: time.Second, Pending: &Segment{ByteRange: &ByteRange{Length: 5}}}, []string{
			"8: Pending: EXT-X-BYTERANGE needs EXT-X-VERSION 4 or higher",
			"4.4.1.2: EXT-X-VERSION is missing, the playlist needs 4",
		}},
		"group languages with a variable":         {groups(Rendition{Language: "{$v}"}, Rendition{Language: "en"}), nil},
		"group languages with a later variable":   {groups(Rendition{Language: "en"}, Rendition{Language: "{$v}"}), nil},
		"group associates with a variable":        {groups(Rendition{AssocLanguage: "{$v}"}, Rendition{AssocLanguage: "en"}), nil},
		"group associates with a later variable":  {groups(Rendition{AssocLanguage: "en"}, Rendition{AssocLanguage: "{$v}"}), nil},
		"group characteristics with a variable":   {groups(Rendition{Characteristics: []string{"{$v}"}}, Rendition{Characteristics: []string{"c"}}), nil},
		"group characteristics, a later variable": {groups(Rendition{Characteristics: []string{"c"}}, Rendition{Characteristics: []string{"{$v}"}}), nil},
		"splice in one tag": {&MediaPlaylist{
			TargetDuration: time.Second, Segments: dated, EndList: true,
			DateRanges: []DateRange{{ID: "a", StartDate: date, SCTE35Out: "0x1", SCTE35In: "0x1"}},
		}, nil},
		"splice with an end date": {&MediaPlaylist{
			TargetDuration: time.Second, Segments: dated, EndList: true,
			DateRanges: []DateRange{{ID: "a", StartDate: date, SCTE35Out: "0x1"}, {ID: "a", SCTE35In: "0x1", EndDate: date.Add(1)}},
		}, nil},
		"splice and a range ID of a variable": {&MediaPlaylist{
			TargetDuration: time.Second, Segments: dated, EndList: true,
			DateRanges: []DateRange{{ID: "a", StartDate: date, SCTE35Out: "0x1"}, {ID: "a", SCTE35In: "0x1"}, {ID: "{$a}", StartDate: date, Duration: sec(1)}},
		}, nil},
		// The tag with the duration can still come.
		"open splice": {ranges(
			DateRange{ID: "a", StartDate: date, SCTE35Out: "0x1"}, DateRange{ID: "a", SCTE35In: "0x1"},
		), nil},

		"groups": {&MultivariantPlaylist{Renditions: []Rendition{
			{Type: MediaTypeAudio, GroupID: "a", Name: "1", Language: "x", AssocLanguage: "{$a}", Characteristics: []string{"a"}},
			{Type: MediaTypeAudio, GroupID: "a", Name: "2", Default: true},
			{Type: MediaTypeAudio, GroupID: "a", Name: "2", Default: true},
			{Type: MediaTypeAudio, GroupID: "b", Name: "1", Language: "y", AssocLanguage: "z", Characteristics: []string{"{$a}"}},
			{Type: MediaTypeAudio, GroupID: "b", Name: "3"},
			{Type: MediaTypeVideo, GroupID: "a", Name: "1"},
			{Type: MediaTypeVideo, GroupID: "{$a}", Name: "2"},
			{Type: MediaTypeVideo, GroupID: "b", Name: "2"},
			{Type: MediaTypeSubtitles, GroupID: "a", Name: "{$a}"},
			{Type: MediaTypeSubtitles, GroupID: "a", Name: "{$a}"},
			{Type: MediaTypeSubtitles, GroupID: "b", Name: "1"},
		}}, []string{
			"4.4.6.1.1: Renditions[2]: has the NAME of Renditions[1], which is in the same group",
			"4.4.6.1.1: Renditions[2]: is a second DEFAULT in the group of Renditions[1]",
			"4.4.6.1.1: Renditions[3]: LANGUAGE differs from Renditions[0], which has the same NAME and TYPE",
			"4.4.6.1.1: Renditions[4]: no member of the group of Renditions[0] has this NAME",
			"4.4.6.1.1: Renditions[3]: its group has no member with the NAME of Renditions[1]",
		}},
		// One missing member is enough: many groups can each lack many.
		"group without several members": {&MultivariantPlaylist{Renditions: []Rendition{
			{Type: MediaTypeAudio, GroupID: "a", Name: "1"}, {Type: MediaTypeAudio, GroupID: "a", Name: "2"}, {Type: MediaTypeAudio, GroupID: "a", Name: "3"},
			{Type: MediaTypeAudio, GroupID: "b", Name: "1"},
		}}, []string{"4.4.6.1.1: Renditions[3]: its group has no member with the NAME of Renditions[1]"}},
		"INSTREAM-ID of a video": {&MultivariantPlaylist{
			Version: 12, Renditions: []Rendition{{Type: MediaTypeVideo, GroupID: "a", Name: "a", InstreamID: "1"}},
		}, []string{
			"8: Renditions[0]: INSTREAM-ID of a type other than CLOSED-CAPTIONS needs EXT-X-VERSION 13 or higher",
			"4.4.1.2: EXT-X-VERSION is 12, the playlist needs 13",
		}},
		"group references": {&MultivariantPlaylist{
			Renditions: []Rendition{{Type: MediaTypeVideo, GroupID: "{$a}", Name: "1"}, {Type: MediaTypeAudio, GroupID: "a", Name: "1"}},
			Variants:   []Variant{{StreamInfo: StreamInfo{Video: "x"}, Audio: "{$a}", Subtitles: "x"}},
		}, []string{`4.4.6.2: Variants[0]: SUBTITLES "x" is not the GROUP-ID of a rendition of type SUBTITLES`}},
		"group of a variable before another": {&MultivariantPlaylist{
			Renditions: []Rendition{{Type: MediaTypeAudio, GroupID: "{$a}", Name: "1"}, {Type: MediaTypeAudio, GroupID: "a", Name: "1"}},
			Variants:   []Variant{{Audio: "x"}},
		}, nil},
		"video layouts": {&MultivariantPlaylist{
			Version: 8, Defines: []Define{{QueryParam: "a"}},
			Renditions: []Rendition{{Type: MediaTypeClosedCaptions, GroupID: "a", Name: "a", InstreamID: "SERVICE{$a}"}},
			Variants:   []Variant{{}, {StreamInfo: StreamInfo{ReqVideoLayout: []string{"CH-MONO"}}}, {StreamInfo: StreamInfo{ReqVideoLayout: []string{"CH-MONO"}}}},
			IFrameVariants: []IFrameVariant{
				{StreamInfo{ReqVideoLayout: []string{"CH-MONO"}, SupplementalCodecs: []string{"a/b{$a}", "a/abcd/", "a/b"}}},
				{StreamInfo{ReqVideoLayout: []string{"CH-MONO"}}},
			},
		}, []string{
			"8: Defines[0]: QUERYPARAM needs EXT-X-VERSION 11 or higher",
			"8: Variants[1]: REQ-VIDEO-LAYOUT needs EXT-X-VERSION 12 or higher",
			"8: IFrameVariants[0]: REQ-VIDEO-LAYOUT needs EXT-X-VERSION 12 or higher",
			"4.4.1.2: EXT-X-VERSION is 8, the playlist needs 12",
			`4.4.6.2: IFrameVariants[0]: SUPPLEMENTAL-CODECS "a/abcd/" has a brand without four characters`,
		}},
		"version of session keys": {&MultivariantPlaylist{Version: 1, SessionKeys: []Key{
			{Method: KeyMethodAES128, URI: "a"}, {Method: KeyMethodAES128, URI: "b", IV: "0x1"},
			{Method: KeyMethodSampleAES, URI: "c", KeyFormat: "d", KeyFormatVersions: "1"}, {Method: KeyMethodSampleAES, URI: "d", IV: "0x1"},
		}}, []string{
			"4.4.4.4: SessionKeys[1]: IV needs EXT-X-VERSION 2 or higher",
			"4.4.4.4: SessionKeys[2]: KEYFORMAT needs EXT-X-VERSION 5 or higher",
			"4.4.4.4: SessionKeys[2]: KEYFORMATVERSIONS needs EXT-X-VERSION 5 or higher",
			"4.4.1.2: EXT-X-VERSION is 1, the playlist needs 5",
		}},
		"version of the first session key": {&MultivariantPlaylist{SessionKeys: []Key{{Method: KeyMethodAES128, URI: "a", IV: "0x1"}}}, []string{
			"4.4.4.4: SessionKeys[0]: IV needs EXT-X-VERSION 2 or higher",
			"4.4.1.2: EXT-X-VERSION is missing, the playlist needs 2",
		}},
		"method of a session key": {&MultivariantPlaylist{SessionKeys: []Key{{Method: KeyMethodSampleAES, URI: "a"}}}, nil},
		"session keys at version 5": {&MultivariantPlaylist{Version: 5, SessionKeys: []Key{
			{Method: KeyMethodSampleAES, URI: "a", IV: "0x1", KeyFormat: "b", KeyFormatVersions: "1"},
		}}, nil},
		"session tags": {&MultivariantPlaylist{
			Version:     2,
			SessionData: []SessionData{{DataID: "{$a}"}, {DataID: "{$a}"}, {DataID: "a", Language: "{$a}"}, {DataID: "a", Language: "{$a}"}, {DataID: "a"}, {DataID: "b"}, {DataID: "a"}},
			SessionKeys: []Key{{URI: "a", IV: "0x01"}, {URI: "{$a}"}, {URI: "{$a}"}, {URI: "a", IV: "0X1"}},
		}, []string{
			"4.4.6.4: SessionData[6]: has the DATA-ID and LANGUAGE of SessionData[4]",
			"4.4.6.5: SessionKeys[3]: is the same as SessionKeys[0]",
		}},
		"session keys with variables": {&MultivariantPlaylist{Version: 5, SessionKeys: []Key{
			{URI: "a", IV: "0x{$a}"}, {URI: "a", IV: "0x{$a}"}, {URI: "b", KeyFormatVersions: "{$a}"}, {URI: "b", KeyFormatVersions: "{$a}"},
			{URI: "c", KeyFormat: "{$a}"}, {URI: "c", KeyFormat: "{$a}"},
		}}, nil},
		"pathway of a variable": {&MultivariantPlaylist{
			ContentSteering: &ContentSteering{PathwayID: "a"}, Variants: []Variant{{StreamInfo: StreamInfo{PathwayID: "{$a}"}}},
		}, nil},
		"variable pathway": {&MultivariantPlaylist{ContentSteering: &ContentSteering{PathwayID: "{$a}"}}, nil},
		"no variants":      {&MultivariantPlaylist{ContentSteering: &ContentSteering{PathwayID: "."}}, []string{`4.4.6.6: ContentSteering: no variant has the PATHWAY-ID "."`}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := problems(t, test.playlist); !slices.Equal(got, test.want) {
				t.Errorf("got  %s\nwant %s", strings.Join(got, "\n     "), strings.Join(test.want, "\n     "))
			}
		})
	}
}
