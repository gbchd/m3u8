package m3u8

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func TestCutLine(t *testing.T) {
	tests := []struct{ in, text, rest string }{
		{"", "", ""},
		{"a", "a", ""},
		{"a\r", "a\r", ""}, // no line break, so the \r is text
		{"a\n", "a", ""},
		{"a\r\nb", "a", "b"},
		{"a\r\r\nb\n", "a\r", "b\n"},
		{"\n\na", "", "\na"},
	}
	for _, tt := range tests {
		if text, rest := cutLine(tt.in); text != tt.text || rest != tt.rest {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", tt.in, text, rest, tt.text, tt.rest)
		}
	}
}

// TestCheckText puts every byte, and some longer characters, at every place of a
// text.
func TestCheckText(t *testing.T) {
	values := make([]string, 0, 300)
	values = append(values, "é", "\u0085", "\u009f", "\u00a0", "\u2028", "\xc2", "\xff\xff")
	for c := range 256 {
		values = append(values, string([]byte{byte(c)}))
	}
	for _, v := range values {
		for n := range 20 {
			for i := range n + 1 {
				s := strings.Repeat("~", i) + v + strings.Repeat(" ", n-i)
				want := utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
				if err := checkText(s); (err == nil) != want {
					t.Fatalf("%q: got %v", s, err)
				}
			}
		}
	}
}

func TestSplitTag(t *testing.T) {
	tests := []struct{ in, name, rest string }{
		{"#EXT", "EXT", ""},
		{"#EXT-X-A:1:2", "EXT-X-A", ":1:2"},
		{"#EXT-X-A 1:2", "EXT-X-A", " 1:2"},
		{"#EXT-X-A\t", "EXT-X-A", "\t"},
		{"#EXT-X-é:", "EXT-X-é", ":"},
	}
	for _, tt := range tests {
		if name, rest := splitTag(tt.in); name != tt.name || rest != tt.rest {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", tt.in, name, rest, tt.name, tt.rest)
		}
	}
}

// TestErrorOrder checks which of several errors is returned.
func TestErrorOrder(t *testing.T) {
	const (
		meaning = "#EXT-X-TARGETDURATION:x\n"
		kinds   = "#EXT-X-MEDIA:x\n"
		shape   = "#EXT-X-VERSION\n"
		text    = "\x01\n"
	)
	tests := []struct {
		in   string
		line int
	}{
		{"", 1},
		{"\ufeff#EXTM3U\n" + text, 1},
		{"#EXTM3U \n" + text, 1},
		{"#EXTM3U\n" + meaning + meaning, 2},
		{"#EXTM3U\n" + meaning + kinds, 3},
		{"#EXTM3U\n" + meaning + shape + kinds, 3},
		{"#EXTM3U\n" + meaning + kinds + shape, 4},
		{"#EXTM3U\n" + meaning + kinds + text + shape, 4},
		{"#EXTM3U\n" + kinds + "#EXT-X-ENDLIST\n" + meaning, 3},
		{"#EXTM3U\n#EXT-X-ENDLIST\na\n" + shape, 4},
		{"#EXTM3U\n#EXT-X-ENDLIST\n" + kinds + "a\n" + text, 5},
	}
	for _, tt := range tests {
		_, err := Parse([]byte(tt.in))
		var parseErr *ParseError
		if !errors.As(err, &parseErr) || parseErr.Line != tt.line {
			t.Errorf("%q: got %v, want an error on line %d", tt.in, err, tt.line)
		}
	}
}

// TestOnce checks that each tag that must not appear twice has its own bit.
func TestOnce(t *testing.T) {
	names := []string{
		"EXTM3U", "EXT-X-VERSION", "EXT-X-INDEPENDENT-SEGMENTS", "EXT-X-START", "EXT-X-TARGETDURATION",
		"EXT-X-MEDIA-SEQUENCE", "EXT-X-DISCONTINUITY-SEQUENCE", "EXT-X-ENDLIST", "EXT-X-PLAYLIST-TYPE",
		"EXT-X-I-FRAMES-ONLY", "EXT-X-PART-INF", "EXT-X-SERVER-CONTROL", "EXT-X-SKIP", "EXT-X-CONTENT-STEERING",
	}
	seen := uint(0)
	for _, name := range names {
		info, known := findTag(name)
		if !known || info.once == 0 || info.once&(info.once-1) != 0 || seen&info.once != 0 {
			t.Errorf("%s: got known %v and once %b", name, known, info.once)
		}
		seen |= info.once
	}
}

// TestHasNoTags sets one field at a time, so it fails if hasNoTags does not check
// a new field.
func TestHasNoTags(t *testing.T) {
	if !new(Segment).hasNoTags() || !(&Segment{UnknownTags: []string{"#EXT"}}).hasNoTags() {
		t.Error("got false for a segment without tags")
	}
	offset := uint64(0)
	full := reflect.ValueOf(Segment{
		URI: "a", Duration: 1, Title: "a", Discontinuities: 1, ProgramDateTime: time.Unix(0, 0), Gap: true,
		ByteRange: &ByteRange{Offset: &offset}, KeysBeforeMap: []Key{{}}, Map: &Map{}, Keys: []Key{{}}, Bitrate: new(uint64(1)), Parts: []Part{{}},
		CueIn: &CueIn{}, CueOut: &CueOut{}, CueOutCont: &CueOutCont{}, OATCLS: &OATCLS{}, SCTE35: []SCTE35{{}}, SplicePoint: &SplicePoint{},
	})
	for i := range full.NumField() {
		name := full.Type().Field(i).Name
		if name == "UnknownTags" {
			continue
		}
		if full.Field(i).IsZero() {
			t.Errorf("%s is not set in this test", name)
		}
		var s Segment
		reflect.ValueOf(&s).Elem().Field(i).Set(full.Field(i))
		if s.hasNoTags() {
			t.Errorf("%s: got true", name)
		}
	}
}

func TestNameSet(t *testing.T) {
	var set nameSet
	for range 2 { // the second time after clear
		for i := range 3 * maxFew {
			name := fmt.Sprint(i)
			if !set.add(name) {
				t.Errorf("%s: got false the first time", name)
			}
			for j := range i + 1 {
				if set.add(fmt.Sprint(j)) {
					t.Errorf("%d: got true again after %s", j, name)
				}
			}
		}
		if set.many == nil {
			t.Error("has no map, so many names are slow")
		}
		set.clear()
	}
}

// TestReaderReuse checks that nothing of a tag is left for the next one.
func TestReaderReuse(t *testing.T) {
	var a attributeReader
	if a.read(`REQ-A=1,A="x"`).finish() == nil {
		t.Error("got no error for an unknown REQ- attribute")
	}
	if a.read("A=1,A=2").finish() == nil {
		t.Error("got no error for a duplicate")
	}
	a.read("T=1").yes("T")
	if !errors.Is(a.finish(), errIgnoreTag) {
		t.Error("an unknown value does not ignore the tag")
	}
	a.read("A=1")
	if n := a.integer("A"); n != 1 || a.finish() != nil || a.has("T") || a.has("REQ-A") || len(a.list) != 1 {
		t.Errorf("got %d and %+v", n, a)
	}
	a.read("A=2") // used must be false again
	if a.list[0].used {
		t.Error("attribute is already used")
	}
}

// TestSegmentsMemory checks that text which only looks like EXTINF tags sets aside
// no memory.
func TestSegmentsMemory(t *testing.T) {
	for name, want := range map[string]int{"extinf-in-text": 2, "shared-media-crlf": 2, "short-tags-media": 2, "media-no-segments": 0} {
		data := readFixture(t, name)
		if got := countExtInfs(string(data)); got != want {
			t.Errorf("%s: counted %d EXTINF lines, want %d", name, got, want)
		}
		p, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		if s := p.(*MediaPlaylist).Segments; len(s) != want || cap(s) != want {
			t.Errorf("%s: got %d segments with room for %d, want %d", name, len(s), cap(s), want)
		}
	}
}

// TestCheckTextOrder checks that bad UTF-8 is reported before a control character,
// wherever it is, and that the first control character is reported.
func TestCheckTextOrder(t *testing.T) {
	for s, want := range map[string]string{
		"\x01\xff":         "text is not valid UTF-8",
		"\x01\ufffd\xff":   "text is not valid UTF-8",
		"\ufffd\x01\x02":   "control character U+0001 is not allowed",
		"\u0085\ufffd\x01": "control character U+0085 is not allowed",
	} {
		if err := checkText(s); err == nil || err.Error() != want {
			t.Errorf("%q: got error %v, want %s", s, err, want)
		}
	}
	if err := checkText("\ufffd"); err != nil {
		t.Errorf("got error %v for U+FFFD", err)
	}
}
