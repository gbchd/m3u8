package m3u8

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The tags in this file mark ad breaks with SCTE-35 cues. They are outside
// rfc8216bis, which marks breaks with EXT-X-DATERANGE instead. Their names
// and values follow what packagers write, so the attribute lists are read
// more leniently than Section 4.2 asks: names may have lowercase letters,
// are matched in any case, and an unquoted value may be empty.

// CueForm says how a tag wrote its values, so that the writer writes them back
// the same way.
type CueForm uint8

// The forms of EXT-X-CUE-OUT and EXT-X-CUE-OUT-CONT.
const (
	CueFormBare       CueForm = iota // no value: #EXT-X-CUE-OUT, #EXT-X-CUE-OUT-CONT
	CueFormPlain                     // #EXT-X-CUE-OUT:30, #EXT-X-CUE-OUT-CONT:5.005/30
	CueFormAttributes                // #EXT-X-CUE-OUT:DURATION=30, #EXT-X-CUE-OUT-CONT:ElapsedTime=5.005,Duration=30,SCTE35=<base64>
)

// CueIn is EXT-X-CUE-IN, the end of an ad break. The tag is outside
// rfc8216bis. It follows the form of AWS Elemental, which writes it without a
// value.
//
// Line, here and in the other cue types, is the line the tag was read on,
// counted from 1, or 0 for a tag built in code. MarshalText ignores it.
type CueIn struct {
	Line int
}

// CueOut is EXT-X-CUE-OUT, the start of an ad break. The tag is outside
// rfc8216bis. It follows the forms of AWS Elemental (#EXT-X-CUE-OUT:30) and
// Google Ad Manager (#EXT-X-CUE-OUT:DURATION=30), and is also read without a
// value. An empty value (#EXT-X-CUE-OUT:) counts as none.
//
// In the attribute form, MarshalText writes DURATION first and then
// Attributes, whatever the order and spelling of the tag that was read.
type CueOut struct {
	Duration   *time.Duration // length of the break; nil when not given
	Form       CueForm
	Attributes []Attribute // other attributes of the attribute form, in order
	Line       int
}

// CueOutCont is EXT-X-CUE-OUT-CONT, a segment inside an ad break. The tag is
// outside rfc8216bis. It follows the form of AWS Elemental
// (#EXT-X-CUE-OUT-CONT:ElapsedTime=5.005,Duration=30,SCTE35=<base64>) and the
// shorter one of other packagers (#EXT-X-CUE-OUT-CONT:5.005/30), and is also
// read without a value. An empty value counts as none.
//
// In the attribute form, MarshalText writes ElapsedTime, Duration and SCTE35
// first and then Attributes, whatever the order and spelling of the tag that
// was read.
type CueOutCont struct {
	Elapsed    *time.Duration // ElapsedTime, or the number before the slash
	Duration   *time.Duration // Duration, or the number after the slash
	Cue        []byte         // SCTE35, a splice_info_section() decoded from base64; nil if absent
	Form       CueForm
	Attributes []Attribute // other attributes of the attribute form, in order
	Line       int
}

// OATCLS is EXT-OATCLS-SCTE35, the cue of an ad break, usually next to
// EXT-X-CUE-OUT. The tag is outside rfc8216bis. It follows the form of AWS
// Elemental: #EXT-OATCLS-SCTE35:<base64>.
type OATCLS struct {
	Cue  []byte // a splice_info_section(), decoded from base64
	Line int
}

// SCTE35 is EXT-X-SCTE35, a cue of an ad break. The tag is outside
// rfc8216bis. It follows the form of Adobe Primetime:
// #EXT-X-SCTE35:CUE="<base64>",ID="1",DURATION=30,CUE-OUT=YES.
//
// MarshalText writes CUE, ID, DURATION, CUE-OUT and CUE-IN first and then
// Attributes, whatever the order and spelling of the tag that was read.
type SCTE35 struct {
	Cue        []byte         // CUE, a splice_info_section() decoded from base64; required
	ID         string         // ID
	Duration   *time.Duration // DURATION; nil when not given
	CueOut     string         // CUE-OUT: "YES", "NO", "CONT" or ""
	CueIn      bool           // CUE-IN=YES
	Attributes []Attribute    // every other attribute, such as TYPE, TIME or UPID, in order
	Line       int
}

// SplicePoint is EXT-X-SPLICEPOINT-SCTE35, a cue of an ad break. The tag is
// outside rfc8216bis, and no vendor documents it. It follows the form seen in
// streams, the same as EXT-OATCLS-SCTE35: #EXT-X-SPLICEPOINT-SCTE35:<base64>.
type SplicePoint struct {
	Cue  []byte // a splice_info_section(), decoded from base64
	Line int
}

// maxCueSize is the size of the largest splice_info_section() that SCTE 35
// allows.
const maxCueSize = 4096

// The names of the attributes that the fields of the cue types hold, in upper
// case. Each list is in the order that MarshalText writes them.
var (
	cueOutNames     = []string{"DURATION"}
	cueOutContNames = []string{"ELAPSEDTIME", "DURATION", "SCTE35"}
	scte35Names     = []string{"CUE", "ID", "DURATION", "CUE-OUT", "CUE-IN"}
)

// The values of CUE-OUT in EXT-X-SCTE35.
var scte35CueOuts = []string{"YES", "NO", "CONT"}

// parseCueTag reads a tag of this file into s.
func (s *Segment) parseCueTag(l *line) error {
	switch l.name {
	case "EXT-X-CUE-IN":
		return setOnce(&s.CueIn, l, func(l *line) (*CueIn, error) { return &CueIn{Line: l.num}, nil })
	case "EXT-X-CUE-OUT":
		return setOnce(&s.CueOut, l, parseCueOut)
	case "EXT-X-CUE-OUT-CONT":
		return setOnce(&s.CueOutCont, l, parseCueOutCont)
	case "EXT-OATCLS-SCTE35":
		return setOnce(&s.OATCLS, l, func(l *line) (*OATCLS, error) {
			cue, err := parseCue(l.value)
			return &OATCLS{Cue: cue, Line: l.num}, err
		})
	case "EXT-X-SPLICEPOINT-SCTE35":
		return setOnce(&s.SplicePoint, l, func(l *line) (*SplicePoint, error) {
			cue, err := parseCue(l.value)
			return &SplicePoint{Cue: cue, Line: l.num}, err
		})
	case "EXT-X-SCTE35":
		c, err := parseSCTE35(l)
		if err == nil {
			s.SCTE35 = append(s.SCTE35, c)
		}
		return err
	}
	return nil
}

// setOnce parses a tag that a segment has at most once.
func setOnce[T any](field **T, l *line, parse func(*line) (*T, error)) error {
	if *field != nil {
		return fmt.Errorf("segment has two %s tags", l.name)
	}
	v, err := parse(l)
	if err == nil {
		*field = v
	}
	return err
}

// parseCueOut reads #EXT-X-CUE-OUT, #EXT-X-CUE-OUT:30 or
// #EXT-X-CUE-OUT:DURATION=30. An empty value counts as none.
func parseCueOut(l *line) (*CueOut, error) {
	c := CueOut{Line: l.num}
	switch {
	case l.value == "":
		c.Form = CueFormBare
	case !strings.Contains(l.value, "="):
		d, err := parseDuration(l.value)
		if err != nil {
			return nil, err
		}
		c.Form, c.Duration = CueFormPlain, &d
	default:
		c.Form = CueFormAttributes
		list, err := splitVendorAttributes(l.value)
		if err != nil {
			return nil, err
		}
		var known [1]*Attribute
		if c.Attributes, err = pickAttributes(list, cueOutNames, known[:]); err != nil {
			return nil, err
		}
		if c.Duration, err = optionalVendorDuration(known[0]); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

// parseCueOutCont reads #EXT-X-CUE-OUT-CONT, #EXT-X-CUE-OUT-CONT:5.005/30 or
// #EXT-X-CUE-OUT-CONT:ElapsedTime=5.005,Duration=30,SCTE35=<base64>. An empty
// value counts as none.
func parseCueOutCont(l *line) (*CueOutCont, error) {
	c := CueOutCont{Line: l.num}
	switch {
	case l.value == "":
		c.Form = CueFormBare
	case !strings.Contains(l.value, "="):
		elapsed, total, found := strings.Cut(l.value, "/")
		if !found {
			return nil, fmt.Errorf("%s value %q is neither <elapsed>/<duration> nor an attribute list", l.name, l.value)
		}
		e, err := parseDuration(elapsed)
		if err != nil {
			return nil, err
		}
		d, err := parseDuration(total)
		if err != nil {
			return nil, err
		}
		c.Form, c.Elapsed, c.Duration = CueFormPlain, &e, &d
	default:
		c.Form = CueFormAttributes
		list, err := splitVendorAttributes(l.value)
		if err != nil {
			return nil, err
		}
		var known [3]*Attribute
		if c.Attributes, err = pickAttributes(list, cueOutContNames, known[:]); err != nil {
			return nil, err
		}
		if c.Elapsed, err = optionalVendorDuration(known[0]); err != nil {
			return nil, err
		}
		if c.Duration, err = optionalVendorDuration(known[1]); err != nil {
			return nil, err
		}
		if known[2] != nil {
			if c.Cue, err = parseCue(known[2].Value); err != nil {
				return nil, fmt.Errorf("%s: %w", known[2].Name, err)
			}
		}
	}
	return &c, nil
}

// parseSCTE35 reads #EXT-X-SCTE35:CUE="<base64>",... The known attributes may be
// quoted or not.
func parseSCTE35(l *line) (SCTE35, error) {
	list, err := splitVendorAttributes(l.value)
	if err != nil {
		return SCTE35{}, err
	}
	var known [5]*Attribute
	rest, err := pickAttributes(list, scte35Names, known[:])
	if err != nil {
		return SCTE35{}, err
	}
	cue, id, duration, cueOut, cueIn := known[0], known[1], known[2], known[3], known[4]
	if cue == nil {
		return SCTE35{}, errors.New("CUE: required attribute is missing")
	}
	c := SCTE35{Attributes: rest, Line: l.num}
	if c.Cue, err = parseCue(cue.Value); err != nil {
		return SCTE35{}, fmt.Errorf("%s: %w", cue.Name, err)
	}
	if id != nil {
		c.ID = id.Value
	}
	if c.Duration, err = optionalVendorDuration(duration); err != nil {
		return SCTE35{}, err
	}
	if cueOut != nil {
		if !slices.Contains(scte35CueOuts, cueOut.Value) {
			return SCTE35{}, fmt.Errorf("%s: value %q is not YES, NO or CONT", cueOut.Name, cueOut.Value)
		}
		c.CueOut = cueOut.Value
	}
	if cueIn != nil {
		if cueIn.Value != "YES" && cueIn.Value != "NO" {
			return SCTE35{}, fmt.Errorf("%s: value %q is not YES or NO", cueIn.Name, cueIn.Value)
		}
		c.CueIn = cueIn.Value == "YES"
	}
	return c, nil
}

// splitVendorAttributes splits the attribute list of a tag outside the spec.
// Unlike Section 4.2, a name may have lowercase letters and underscores, an
// unquoted value may be empty, and a name may appear twice. An unquoted value
// has no double quote, so that it can be written back.
func splitVendorAttributes(s string) ([]Attribute, error) {
	var list []Attribute
	for more := true; more; {
		n := 0
		for n < len(s) && isVendorNameByte(s[n]) {
			n++
		}
		if n == 0 || n == len(s) || s[n] != '=' {
			return nil, fmt.Errorf("invalid attribute list at %q", s)
		}
		attr := Attribute{Name: s[:n]}
		rest := s[n+1:]
		if value, ok := strings.CutPrefix(rest, `"`); ok {
			var found bool
			attr.Quoted = true
			attr.Value, rest, found = strings.Cut(value, `"`)
			if !found {
				return nil, fmt.Errorf("%s has no closing quote", attr.Name)
			}
			s, more = strings.CutPrefix(rest, ",")
			if !more && rest != "" {
				return nil, fmt.Errorf("unexpected %q after %s", rest, attr.Name)
			}
		} else {
			attr.Value, s, more = strings.Cut(rest, ",")
			if strings.Contains(attr.Value, `"`) {
				return nil, fmt.Errorf("invalid value %q for %s", attr.Value, attr.Name)
			}
		}
		list = append(list, attr)
	}
	return list, nil
}

func isVendorNameByte(c byte) bool { return isDigit(c) || isLetter(c) || c == '-' || c == '_' }

// pickAttributes puts in known[i] the attribute named names[i], in any case,
// and returns the others in order. A known name must not appear twice.
func pickAttributes(list []Attribute, names []string, known []*Attribute) ([]Attribute, error) {
	var rest []Attribute
	for i := range list {
		j := knownIndex(list[i].Name, names)
		if j < 0 {
			rest = append(rest, list[i])
			continue
		}
		if known[j] != nil {
			return nil, fmt.Errorf("%s: %w", list[i].Name, errDuplicateAttribute)
		}
		known[j] = &list[i]
	}
	return rest, nil
}

// knownIndex returns the index of name in names, in any case, or -1.
func knownIndex(name string, names []string) int {
	for i, known := range names {
		if strings.EqualFold(name, known) {
			return i
		}
	}
	return -1
}

// optionalVendorDuration reads a number of seconds, quoted or not. It returns
// nil if the attribute is missing.
func optionalVendorDuration(attr *Attribute) (*time.Duration, error) {
	if attr == nil {
		return nil, nil
	}
	d, err := parseDuration(attr.Value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", attr.Name, err)
	}
	return &d, nil
}

// parseCue decodes base64, with or without padding (RFC 4648, Section 4).
func parseCue(s string) ([]byte, error) {
	if s == "" {
		return nil, errors.New("cue is empty")
	}
	if len(s) > base64.StdEncoding.EncodedLen(maxCueSize) {
		return nil, fmt.Errorf("cue is longer than %d bytes", maxCueSize)
	}
	enc := base64.StdEncoding
	if len(s)%4 != 0 {
		enc = base64.RawStdEncoding
	}
	cue, err := enc.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("cue is not base64: %w", err)
	}
	if len(cue) > maxCueSize {
		return nil, fmt.Errorf("cue is longer than %d bytes", maxCueSize)
	}
	return cue, nil
}

// checkCue checks a cue before it is written.
func checkCue(cue []byte) error {
	switch {
	case len(cue) == 0:
		return errors.New("cue is empty")
	case len(cue) > maxCueSize:
		return fmt.Errorf("cue is longer than %d bytes", maxCueSize)
	}
	return nil
}

// cueTags writes the tags of this file. EXT-X-CUE-IN comes first, so that a
// segment that ends a break and starts the next one reads in order.
func (w *writer) cueTags(s *Segment) {
	if s.CueIn != nil {
		w.flag("EXT-X-CUE-IN")
	}
	if s.OATCLS != nil {
		w.cueTag("EXT-OATCLS-SCTE35", s.OATCLS.Cue)
	}
	w.items("SCTE35", len(s.SCTE35), func(i int) { w.scte35(&s.SCTE35[i]) })
	if s.SplicePoint != nil {
		w.cueTag("EXT-X-SPLICEPOINT-SCTE35", s.SplicePoint.Cue)
	}
	if s.CueOut != nil {
		w.cueOut(s.CueOut)
	}
	if s.CueOutCont != nil {
		w.cueOutCont(s.CueOutCont)
	}
}

// cueTag writes a tag whose value is a cue.
func (w *writer) cueTag(name string, cue []byte) {
	if err := checkCue(cue); err != nil {
		w.fail(fmt.Errorf("%s: %w", name, err))
	}
	w.startTag(name)
	w.buf = base64.StdEncoding.AppendEncode(w.buf, cue)
	w.endLine()
}

func (w *writer) cueOut(c *CueOut) {
	const name = "EXT-X-CUE-OUT"
	switch c.Form {
	case CueFormBare:
		if c.Duration != nil || len(c.Attributes) > 0 {
			w.fail(fmt.Errorf("%s: bare form has a duration or attributes", name))
		}
		w.flag(name)
	case CueFormPlain:
		if c.Duration == nil || len(c.Attributes) > 0 {
			w.fail(fmt.Errorf("%s: plain form needs a duration and no attributes", name))
			return
		}
		w.plainDuration(name, *c.Duration)
		w.endLine()
	case CueFormAttributes:
		if c.Duration == nil && len(c.Attributes) == 0 {
			w.fail(fmt.Errorf("%s: attribute form has no attributes", name))
		}
		a := w.attributes(name)
		a.optionalDuration("DURATION", c.Duration)
		a.vendor(c.Attributes, cueOutNames)
		a.finish()
	default:
		w.fail(fmt.Errorf("%s: invalid form %d", name, c.Form))
	}
}

func (w *writer) cueOutCont(c *CueOutCont) {
	const name = "EXT-X-CUE-OUT-CONT"
	switch c.Form {
	case CueFormBare:
		if c.Elapsed != nil || c.Duration != nil || c.Cue != nil || len(c.Attributes) > 0 {
			w.fail(fmt.Errorf("%s: bare form has values", name))
		}
		w.flag(name)
	case CueFormPlain:
		if c.Elapsed == nil || c.Duration == nil || c.Cue != nil || len(c.Attributes) > 0 {
			w.fail(fmt.Errorf("%s: plain form needs an elapsed time and a duration, and nothing else", name))
			return
		}
		w.plainDuration(name, *c.Elapsed)
		w.buf = append(w.buf, '/')
		w.buf = appendDuration(w.buf, *c.Duration)
		if *c.Duration < 0 {
			w.fail(fmt.Errorf("%s: duration is negative", name))
		}
		w.endLine()
	case CueFormAttributes:
		if c.Elapsed == nil && c.Duration == nil && c.Cue == nil && len(c.Attributes) == 0 {
			w.fail(fmt.Errorf("%s: attribute form has no attributes", name))
		}
		a := w.attributes(name)
		a.optionalDuration("ElapsedTime", c.Elapsed)
		a.optionalDuration("Duration", c.Duration)
		if c.Cue != nil {
			a.cue("SCTE35", c.Cue, false)
		}
		a.vendor(c.Attributes, cueOutContNames)
		a.finish()
	default:
		w.fail(fmt.Errorf("%s: invalid form %d", name, c.Form))
	}
}

// plainDuration starts a tag whose value starts with a number of seconds.
func (w *writer) plainDuration(name string, d time.Duration) {
	if d < 0 {
		w.fail(fmt.Errorf("%s: duration is negative", name))
	}
	w.startTag(name)
	w.buf = appendDuration(w.buf, d)
}

func (w *writer) scte35(c *SCTE35) {
	a := w.attributes("EXT-X-SCTE35")
	a.cue("CUE", c.Cue, true)
	if c.ID != "" {
		a.vendorQuoted("ID", c.ID)
	}
	a.optionalDuration("DURATION", c.Duration)
	if c.CueOut != "" {
		if !slices.Contains(scte35CueOuts, c.CueOut) {
			w.fail(fmt.Errorf("invalid CUE-OUT %q", c.CueOut))
		}
		a.add("CUE-OUT", c.CueOut)
	}
	a.yes("CUE-IN", c.CueIn)
	a.vendor(c.Attributes, scte35Names)
	a.finish()
}

// cue adds a cue in base64.
func (a *attributeWriter) cue(name string, cue []byte, quoted bool) {
	a.fail(name, checkCue(cue))
	a.name(name)
	if quoted {
		a.w.quote()
	}
	a.w.buf = base64.StdEncoding.AppendEncode(a.w.buf, cue)
	if quoted {
		a.w.quote()
	}
}

// vendorQuoted adds a quoted value of a tag outside the spec. Unlike text, it
// does not look for variables, which only the tags of the spec can use.
func (a *attributeWriter) vendorQuoted(name, value string) {
	a.checkQuotes(name, value)
	a.name(name)
	a.w.quote()
	a.w.text(value)
	a.w.quote()
}

// vendor adds the attributes kept from a tag outside the spec. None may have
// one of the known names, which fields of the struct hold.
func (a *attributeWriter) vendor(list []Attribute, known []string) {
	for _, attr := range list {
		switch {
		case attr.Name == "" || !allBytes(attr.Name, isVendorNameByte):
			a.w.fail(fmt.Errorf("invalid attribute name %q", attr.Name))
		case knownIndex(attr.Name, known) >= 0:
			a.w.fail(fmt.Errorf("attribute %s is a field, not one of Attributes", attr.Name))
		case attr.Quoted:
			a.vendorQuoted(attr.Name, attr.Value)
			continue
		case strings.ContainsAny(attr.Value, `",`):
			a.w.fail(fmt.Errorf("%s: unquoted value %q has a comma or a double quote", attr.Name, attr.Value))
		}
		a.add(attr.Name, attr.Value)
	}
}

// cueTagsSize returns a length that the text of the tags of this file is never
// below.
func (s *Segment) cueTagsSize() int {
	n := 0
	if s.CueIn != nil {
		n += len("#EXT-X-CUE-IN\n")
	}
	if s.OATCLS != nil {
		n += len("#EXT-OATCLS-SCTE35:\n") + base64.StdEncoding.EncodedLen(len(s.OATCLS.Cue))
	}
	for i := range s.SCTE35 {
		c := &s.SCTE35[i]
		n += len("#EXT-X-SCTE35:CUE=\"\"\n") + base64.StdEncoding.EncodedLen(len(c.Cue)) +
			attributeSize("ID", c.ID) + attributeSize("CUE-OUT", c.CueOut) + vendorSize(c.Attributes)
	}
	if s.SplicePoint != nil {
		n += len("#EXT-X-SPLICEPOINT-SCTE35:\n") + base64.StdEncoding.EncodedLen(len(s.SplicePoint.Cue))
	}
	if s.CueOut != nil {
		n += len("#EXT-X-CUE-OUT\n") + vendorSize(s.CueOut.Attributes)
	}
	if c := s.CueOutCont; c != nil {
		n += len("#EXT-X-CUE-OUT-CONT\n") + vendorSize(c.Attributes)
		if c.Cue != nil {
			n += len(",SCTE35=") + base64.StdEncoding.EncodedLen(len(c.Cue))
		}
	}
	return n
}

func vendorSize(list []Attribute) int {
	n := 0
	for i := range list {
		n += attributeSize(list[i].Name, list[i].Value)
	}
	return n
}
