package m3u8

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// DateRange is EXT-X-DATERANGE.
type DateRange struct {
	ID              string
	Class           string
	StartDate       time.Time
	Cue             []Cue
	EndDate         time.Time
	Duration        *time.Duration // zero is a real value
	PlannedDuration *time.Duration // zero is a real value
	EndOnNext       bool
	SCTE35Cmd       string // hexadecimal text, starts with 0x
	SCTE35Out       string
	SCTE35In        string
	Extensions      []Attribute // X- attributes

	// A date that uses a variable, as written. StartDate or EndDate is then
	// zero, because the value of a variable is not known.
	StartDateText string
	EndDateText   string
}

// Cue is one entry of the CUE of a DateRange.
type Cue string

// The cues of the spec.
const (
	CuePre  Cue = "PRE"
	CuePost Cue = "POST"
	CueOnce Cue = "ONCE"
)

// parseDateRange ignores a tag with illegal syntax (Section 4.4.5.1). It still
// fails on the same attribute twice (Section 4.2), an undeclared variable
// (Section 6.3.1) and a missing ID. Values that conflict are kept.
func parseDateRange(a *attributeReader) (DateRange, error) {
	if errors.Is(a.err, errDuplicateAttribute) {
		return DateRange{}, a.err
	}
	if a.err != nil {
		return DateRange{}, errIgnoreTag
	}
	d := DateRange{
		ID:              a.quoted("ID"),
		Class:           a.quoted("CLASS"),
		Duration:        a.optionalDuration("DURATION"),
		PlannedDuration: a.optionalDuration("PLANNED-DURATION"),
		EndOnNext:       a.enum("END-ON-NEXT", "YES") == "YES",
		SCTE35Cmd:       a.hex("SCTE35-CMD"),
		SCTE35Out:       a.hex("SCTE35-OUT"),
		SCTE35In:        a.hex("SCTE35-IN"),
		Extensions:      readExtensions(a),
	}
	d.StartDate, d.StartDateText = a.date("START-DATE")
	d.EndDate, d.EndDateText = a.date("END-DATE")
	// Unknown entries of a list are left out, but none has whitespace (Section 4.2).
	for _, s := range a.entries("CUE") {
		if strings.ContainsAny(s, " \t") {
			a.fail("CUE", errors.New("list has an entry with whitespace"))
		}
		if c := Cue(s); c.valid() {
			d.Cue = append(d.Cue, c)
		}
	}
	err := a.finish()
	if errors.Is(err, errIgnoreTag) {
		return DateRange{}, err
	}
	if err := checkDateRangeVariables(a); err != nil {
		return DateRange{}, err
	}
	if !a.has("ID") {
		return DateRange{}, errors.New("ID: required attribute is missing")
	}
	if err != nil {
		return DateRange{}, errIgnoreTag
	}
	return d, nil
}

// readExtensions reads the X- attributes.
func readExtensions(a *attributeReader) []Attribute {
	var list []Attribute
	for i, attr := range a.list {
		if strings.HasPrefix(attr.Name, "X-") {
			a.list[i].used = true
			a.fail(attr.Name, attr.checkExtension(a.vars))
			list = append(list, attr.Attribute)
		}
	}
	return list
}

// checkDateRangeVariables checks the variables in the known attributes. Without
// quotes, only a hexadecimal-sequence can use one (Section 4.3).
func checkDateRangeVariables(a *attributeReader) error {
	for _, attr := range a.list {
		isHex := strings.HasPrefix(attr.Name, "SCTE35-") || strings.HasPrefix(attr.Name, "X-")
		if !attr.used || !attr.Quoted && !isHex {
			continue
		}
		if err := a.vars.check(attr.Value); err != nil {
			return fmt.Errorf("%s: %w", attr.Name, err)
		}
	}
	return nil
}

// valid reports whether c can be one entry of a CUE list. The value of a
// variable is not known, so only the text around it is checked.
func (c Cue) valid() bool {
	switch c {
	case CuePre, CuePost, CueOnce:
		return true
	}
	return hasVariable(string(c)) && !strings.ContainsAny(string(c), ", \t")
}

// checkExtension checks an X- attribute (Section 4.4.5.1).
func (x Attribute) checkExtension(vars variables) error {
	switch {
	case !strings.HasPrefix(x.Name, "X-") || !isAttributeName(x.Name):
		return fmt.Errorf("invalid extension attribute name %q", x.Name)
	case x.Value == "":
		return errors.New("value is empty")
	case x.Quoted:
		return vars.check(x.Value)
	case isSignedDecimal(x.Value):
		return nil
	}
	return checkHex(x.Value, vars)
}

func (d *DateRange) minSize() int {
	n := len("#EXT-X-DATERANGE:ID=\"\"\n") + len(d.ID) + attributeSize("CLASS", d.Class) +
		dateSize("START-DATE", d.StartDate) + entriesSize("CUE", d.Cue) + dateSize("END-DATE", d.EndDate) +
		attributeSize("START-DATE", d.StartDateText) + attributeSize("END-DATE", d.EndDateText) +
		attributeSize("SCTE35-CMD", d.SCTE35Cmd) + attributeSize("SCTE35-OUT", d.SCTE35Out) + attributeSize("SCTE35-IN", d.SCTE35In)
	for i := range d.Extensions {
		n += attributeSize(d.Extensions[i].Name, d.Extensions[i].Value)
	}
	return n
}

func (w *writer) dateRange(d *DateRange) {
	for _, c := range d.Cue {
		if !c.valid() {
			w.fail(fmt.Errorf("invalid cue %q", string(c)))
		}
	}
	a := w.attributes("EXT-X-DATERANGE")
	if len(d.Extensions) > 0 {
		if w.names.few == nil {
			w.names.few = make([]string, 0, 16)
		}
		w.names.clear()
		a.names = &w.names
	}
	a.requiredQuoted("ID", d.ID)
	a.quoted("CLASS", d.Class)
	a.date("START-DATE", d.StartDate, d.StartDateText)
	a.entries("CUE", d.Cue)
	a.date("END-DATE", d.EndDate, d.EndDateText)
	a.optionalDuration("DURATION", d.Duration)
	a.optionalDuration("PLANNED-DURATION", d.PlannedDuration)
	a.yes("END-ON-NEXT", d.EndOnNext)
	a.hex("SCTE35-CMD", d.SCTE35Cmd)
	a.hex("SCTE35-OUT", d.SCTE35Out)
	a.hex("SCTE35-IN", d.SCTE35In)
	for _, x := range d.Extensions {
		writeExtension(&a, x)
	}
	a.finish()
}

func writeExtension(a *attributeWriter, x Attribute) {
	if a.names.has(x.Name) {
		a.w.fail(fmt.Errorf("%s appears twice", x.Name))
	}
	a.fail(x.Name, x.checkExtension(a.w.vars))
	if x.Quoted {
		a.text(x.Name, x.Value)
	} else {
		a.add(x.Name, x.Value)
	}
}
