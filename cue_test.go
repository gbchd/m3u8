package m3u8

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Real splice_info_section() cues: a splice_insert that starts a 30 s break,
// the splice_insert that ends it, and a time_signal.
const (
	cueOutBase64      = "/DAlAAAAAAAAAP/wFAUAAAACf+/+LRQrAP4AKTLgAAEAAAAAk+rfZA=="
	cueInBase64       = "/DAgAAAAAAAAAP/wDwUAAAACf0/+LT1d4AABAAAAAFifYd8="
	timeSignalBase64  = "/DAWAAAAAAAAAP/wBQb+LRQrAAAAZ5ZawQ=="
	maxCueSizeBase64  = 5464 // base64 length of maxCueSize bytes
	cueOutDuration    = 30 * time.Second
	cueOutContElapsed = 10 * time.Second
)

// clearCueLines sets the Line of every cue to 0. The writer moves cues within
// a segment, so their lines change in a round trip.
func clearCueLines(p Playlist) {
	m, ok := p.(*MediaPlaylist)
	if !ok {
		return
	}
	for i := range m.Segments {
		m.Segments[i].clearCueLines()
	}
	if m.Pending != nil {
		m.Pending.clearCueLines()
	}
}

func (s *Segment) clearCueLines() {
	if s.CueIn != nil {
		s.CueIn.Line = 0
	}
	if s.CueOut != nil {
		s.CueOut.Line = 0
	}
	if s.CueOutCont != nil {
		s.CueOutCont.Line = 0
	}
	if s.OATCLS != nil {
		s.OATCLS.Line = 0
	}
	for i := range s.SCTE35 {
		s.SCTE35[i].Line = 0
	}
	if s.SplicePoint != nil {
		s.SplicePoint.Line = 0
	}
}

func decodeCue(t *testing.T, s string) []byte {
	t.Helper()
	cue, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return cue
}

func TestParseCues(t *testing.T) {
	out, in, signal := decodeCue(t, cueOutBase64), decodeCue(t, cueInBase64), decodeCue(t, timeSignalBase64)
	seg := func(uri string, s Segment) Segment {
		s.URI, s.Duration = uri, 10*time.Second
		return s
	}
	tests := map[string]*MediaPlaylist{
		"cue-breaks": {
			Version:        3,
			TargetDuration: 10 * time.Second,
			MediaSequence:  new(uint64(100)),
			Segments: []Segment{
				seg("a.ts", Segment{}),
				seg("b.ts", Segment{
					OATCLS: &OATCLS{Cue: out},
					CueOut: &CueOut{Duration: new(cueOutDuration), Form: CueFormPlain},
				}),
				seg("c.ts", Segment{CueOutCont: &CueOutCont{
					Elapsed: new(cueOutContElapsed), Duration: new(cueOutDuration), Form: CueFormPlain,
				}}),
				seg("d.ts", Segment{CueOutCont: &CueOutCont{
					Elapsed: new(20020 * time.Millisecond), Duration: new(cueOutDuration), Form: CueFormPlain,
				}}),
				seg("e.ts", Segment{
					CueIn: &CueIn{},
					CueOut: &CueOut{
						Duration: new(20 * time.Second), Form: CueFormAttributes,
						Attributes: []Attribute{{Name: "BreakId", Value: "b-2", Quoted: true}, {Name: "Empty"}},
					},
				}),
				seg("f.ts", Segment{
					CueOutCont: &CueOutCont{
						Elapsed: new(cueOutContElapsed), Duration: new(20 * time.Second), Cue: out, Form: CueFormAttributes,
					},
					UnknownTags: []string{"#EXT-FIRST"},
				}),
				seg("g.ts", Segment{CueIn: &CueIn{}, CueOut: &CueOut{}}),
				seg("h.ts", Segment{CueOutCont: &CueOutCont{}}),
				seg("i.ts", Segment{CueIn: &CueIn{}, OATCLS: &OATCLS{Cue: in}}),
			},
			Pending: &Segment{
				CueOut: &CueOut{},
				CueOutCont: &CueOutCont{
					Duration: new(time.Duration(0)), Cue: signal, Form: CueFormAttributes,
					Attributes: []Attribute{{Name: "Other", Value: "1"}},
				},
			},
		},
		"cue-scte35": {
			TargetDuration: 10 * time.Second,
			Segments: []Segment{
				seg("a.ts", Segment{SCTE35: []SCTE35{{
					Cue: out, ID: "2", Duration: new(cueOutDuration), CueOut: "YES",
					Attributes: []Attribute{
						{Name: "TIME", Value: "757111.6"},
						{Name: "TYPE", Value: "0x34"},
						{Name: "UPID", Value: "0x0C:ABCD", Quoted: true},
					},
				}}}),
				seg("b.ts", Segment{SCTE35: []SCTE35{
					{Cue: out, ID: "2", CueOut: "CONT"},
					{Cue: signal, Attributes: []Attribute{{Name: "TYPE", Value: "0x30"}, {Name: "TIME", Value: "757121.6"}}},
				}}),
				seg("c.ts", Segment{SCTE35: []SCTE35{{Cue: in, ID: "2", CueOut: "NO", CueIn: true}}}),
			},
		},
		"cue-splicepoint": {
			TargetDuration: 10 * time.Second,
			Segments: []Segment{
				seg("a.ts", Segment{SplicePoint: &SplicePoint{Cue: out}}),
				seg("b.ts", Segment{}),
				seg("c.ts", Segment{SplicePoint: &SplicePoint{Cue: in}}),
			},
		},
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			got, _ := roundTrip(t, readFixture(t, name))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Parse(%s.m3u8)\ngot  %+v\nwant %+v", name, got, want)
			}
		})
	}
}

func TestParseCueLines(t *testing.T) {
	p, err := Parse(readFixture(t, "cue-breaks"))
	if err != nil {
		t.Fatal(err)
	}
	m := p.(*MediaPlaylist)
	got := []int{
		m.Segments[1].OATCLS.Line, m.Segments[1].CueOut.Line, m.Segments[2].CueOutCont.Line,
		m.Segments[4].CueIn.Line, m.Segments[4].CueOut.Line, m.Pending.CueOut.Line, m.Pending.CueOutCont.Line,
	}
	if want := []int{7, 8, 11, 17, 18, 36, 37}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines of cue-breaks.m3u8: got %v, want %v", got, want)
	}

	p, err = Parse(readFixture(t, "cue-scte35"))
	if err != nil {
		t.Fatal(err)
	}
	m = p.(*MediaPlaylist)
	got = []int{m.Segments[0].SCTE35[0].Line, m.Segments[1].SCTE35[1].Line}
	if want := []int{3, 7}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines of cue-scte35.m3u8: got %v, want %v", got, want)
	}
}

// TestMarshalCues checks the form, names and order that the writer keeps, and
// that EXT-X-CUE-IN comes before EXT-X-CUE-OUT on one segment.
func TestMarshalCues(t *testing.T) {
	tests := map[string]string{
		"cue-breaks": `#EXTM3U
#EXT-X-VERSION:3
#EXT-X-TARGETDURATION:10
#EXT-X-MEDIA-SEQUENCE:100
#EXTINF:10,
a.ts
#EXT-OATCLS-SCTE35:` + cueOutBase64 + `
#EXT-X-CUE-OUT:30
#EXTINF:10,
b.ts
#EXT-X-CUE-OUT-CONT:10/30
#EXTINF:10,
c.ts
#EXT-X-CUE-OUT-CONT:20.02/30
#EXTINF:10,
d.ts
#EXT-X-CUE-IN
#EXT-X-CUE-OUT:DURATION=20,BreakId="b-2",Empty=
#EXTINF:10,
e.ts
#EXT-X-CUE-OUT-CONT:ElapsedTime=10,Duration=20,SCTE35=` + cueOutBase64 + `
#EXTINF:10,
#EXT-FIRST
f.ts
#EXT-X-CUE-IN
#EXT-X-CUE-OUT
#EXTINF:10,
g.ts
#EXT-X-CUE-OUT-CONT
#EXTINF:10,
h.ts
#EXT-X-CUE-IN
#EXT-OATCLS-SCTE35:` + cueInBase64 + `
#EXTINF:10,
i.ts
#EXT-X-CUE-OUT
#EXT-X-CUE-OUT-CONT:Duration=0,SCTE35=` + timeSignalBase64 + `,Other=1
`,
		"cue-scte35": `#EXTM3U
#EXT-X-TARGETDURATION:10
#EXT-X-SCTE35:CUE="` + cueOutBase64 + `",ID="2",DURATION=30,CUE-OUT=YES,TIME=757111.6,TYPE=0x34,UPID="0x0C:ABCD"
#EXTINF:10,
a.ts
#EXT-X-SCTE35:CUE="` + cueOutBase64 + `",ID="2",CUE-OUT=CONT
#EXT-X-SCTE35:CUE="` + timeSignalBase64 + `",TYPE=0x30,TIME=757121.6
#EXTINF:10,
b.ts
#EXT-X-SCTE35:CUE="` + cueInBase64 + `",ID="2",CUE-OUT=NO,CUE-IN=YES
#EXTINF:10,
c.ts
`,
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			if _, got := roundTrip(t, readFixture(t, name)); got != want {
				t.Errorf("MarshalText of %s.m3u8\ngot\n%s\nwant\n%s", name, got, want)
			}
		})
	}
}

// TestMarshalCueOrder checks every cue tag of one segment, in the order the
// writer puts them.
func TestMarshalCueOrder(t *testing.T) {
	cue := decodeCue(t, timeSignalBase64)
	m := &MediaPlaylist{
		TargetDuration: time.Second,
		Segments: []Segment{{
			URI:         "a",
			CueIn:       &CueIn{Line: 9},
			CueOut:      &CueOut{},
			CueOutCont:  &CueOutCont{},
			OATCLS:      &OATCLS{Cue: cue},
			SCTE35:      []SCTE35{{Cue: cue}, {Cue: cue, CueIn: true}},
			SplicePoint: &SplicePoint{Cue: cue},
		}},
	}
	got := marshal(t, m)
	want := strings.Join([]string{
		"#EXTM3U",
		"#EXT-X-TARGETDURATION:1",
		"#EXT-X-CUE-IN",
		"#EXT-OATCLS-SCTE35:" + timeSignalBase64,
		`#EXT-X-SCTE35:CUE="` + timeSignalBase64 + `"`,
		`#EXT-X-SCTE35:CUE="` + timeSignalBase64 + `",CUE-IN=YES`,
		"#EXT-X-SPLICEPOINT-SCTE35:" + timeSignalBase64,
		"#EXT-X-CUE-OUT",
		"#EXT-X-CUE-OUT-CONT",
		"#EXTINF:0,",
		"a",
		"",
	}, "\n")
	if string(got) != want {
		t.Errorf("MarshalText\ngot\n%s\nwant\n%s", got, want)
	}
}

func TestParseCueErrorText(t *testing.T) {
	for text, want := range map[string]string{
		"#EXT-X-CUE-OUT:30\n#EXT-X-CUE-OUT:30": "line 4: segment has two EXT-X-CUE-OUT tags",
		"#EXT-X-CUE-OUT-CONT:5":                `line 3: EXT-X-CUE-OUT-CONT value "5" is neither <elapsed>/<duration> nor an attribute list`,
		"#EXT-X-CUE-OUT-CONT:Duration=x":       `line 3: Duration: invalid number of seconds "x"`,
		`#EXT-X-SCTE35:ID="1"`:                 "line 3: CUE: required attribute is missing",
		"#EXT-OATCLS-SCTE35:%":                 "line 3: cue is not base64: illegal base64 data at input byte 0",
		"#EXT-X-CUE-IN:1":                      `line 3: unexpected ":1" after EXT-X-CUE-IN`,
		"#EXT-X-SCTE35:CUE=AA==,cue-out=MAYBE": `line 3: cue-out: value "MAYBE" is not YES, NO or CONT`,
		"#EXT-X-CUE-OUT:Duration=1,duration=2": "line 3: duration: attribute appears twice",
		"#EXT-X-SPLICEPOINT-SCTE35:" + strings.Repeat("A", maxCueSizeBase64+4): "line 3: cue is longer than 4096 bytes",
	} {
		data := "#EXTM3U\n#EXT-X-TARGETDURATION:1\n" + text + "\n#EXTINF:1,\na\n"
		if _, err := Parse([]byte(data)); err == nil || err.Error() != "m3u8: "+want {
			t.Errorf("Parse(%q): got error %v, want m3u8: %s", text, err, want)
		}
	}
}

func TestMarshalCueErrors(t *testing.T) {
	cue := []byte{0xFC}
	tests := map[string]Segment{
		"EXT-X-CUE-OUT: bare form has a duration or attributes":                                 {CueOut: &CueOut{Duration: new(time.Second)}},
		"EXT-X-CUE-OUT: plain form needs a duration and no attributes":                          {CueOut: &CueOut{Form: CueFormPlain}},
		"EXT-X-CUE-OUT: attribute form has no attributes":                                       {CueOut: &CueOut{Form: CueFormAttributes}},
		"EXT-X-CUE-OUT: invalid form 3":                                                         {CueOut: &CueOut{Form: 3}},
		"EXT-X-CUE-OUT: duration is negative":                                                   {CueOut: &CueOut{Form: CueFormPlain, Duration: new(-time.Second)}},
		"DURATION is negative":                                                                  {CueOut: &CueOut{Form: CueFormAttributes, Duration: new(-time.Second)}},
		"attribute DURATION is a field, not one of Attributes":                                  {CueOut: &CueOut{Form: CueFormAttributes, Attributes: []Attribute{{Name: "DURATION", Value: "1"}}}},
		`invalid attribute name "A B"`:                                                          {CueOut: &CueOut{Form: CueFormAttributes, Attributes: []Attribute{{Name: "A B", Value: "1"}}}},
		`A: unquoted value "1,2" has a comma or a double quote`:                                 {CueOut: &CueOut{Form: CueFormAttributes, Attributes: []Attribute{{Name: "A", Value: "1,2"}}}},
		"A contains a double quote":                                                             {CueOut: &CueOut{Form: CueFormAttributes, Attributes: []Attribute{{Name: "A", Value: `"`, Quoted: true}}}},
		"EXT-X-CUE-OUT-CONT: bare form has values":                                              {CueOutCont: &CueOutCont{Cue: cue}},
		"EXT-X-CUE-OUT-CONT: plain form needs an elapsed time and a duration, and nothing else": {CueOutCont: &CueOutCont{Form: CueFormPlain, Elapsed: new(time.Second)}},
		"EXT-X-CUE-OUT-CONT: duration is negative":                                              {CueOutCont: &CueOutCont{Form: CueFormPlain, Elapsed: new(time.Second), Duration: new(-time.Second)}},
		"EXT-X-CUE-OUT-CONT: attribute form has no attributes":                                  {CueOutCont: &CueOutCont{Form: CueFormAttributes}},
		"attribute elapsedtime is a field, not one of Attributes":                               {CueOutCont: &CueOutCont{Form: CueFormAttributes, Attributes: []Attribute{{Name: "elapsedtime", Value: "1"}}}},
		"SCTE35: cue is empty":                                                                  {CueOutCont: &CueOutCont{Form: CueFormAttributes, Cue: []byte{}}},
		"EXT-OATCLS-SCTE35: cue is empty":                                                       {OATCLS: &OATCLS{}},
		"EXT-X-SPLICEPOINT-SCTE35: cue is longer than 4096 bytes":                               {SplicePoint: &SplicePoint{Cue: make([]byte, maxCueSize+1)}},
		"SCTE35[1]: CUE: cue is empty":                                                          {SCTE35: []SCTE35{{Cue: cue}, {}}},
		`SCTE35[0]: invalid CUE-OUT "MAYBE"`:                                                    {SCTE35: []SCTE35{{Cue: cue, CueOut: "MAYBE"}}},
		"SCTE35[0]: ID contains a double quote":                                                 {SCTE35: []SCTE35{{Cue: cue, ID: `"`}}},
		"SCTE35[0]: attribute Cue-In is a field, not one of Attributes":                         {SCTE35: []SCTE35{{Cue: cue, Attributes: []Attribute{{Name: "Cue-In", Value: "YES"}}}}},
	}
	for want, s := range tests {
		s.URI = "a"
		m := &MediaPlaylist{TargetDuration: time.Second, Segments: []Segment{s}}
		want = "m3u8: Segments[0]: " + want
		if _, err := m.MarshalText(); err == nil || err.Error() != want {
			t.Errorf("MarshalText: got error %v, want %s", err, want)
		}
	}
}
