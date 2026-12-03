package m3u8

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// attributeWriter writes a tag with an attribute list. Its methods have the names
// of the attributeReader methods that read the result.
type attributeWriter struct {
	w     *writer
	start int      // of the list in the buffer
	names *nameSet // if not nil, gets the name of each attribute
}

// attributes starts a tag with an attribute list, which finish ends.
func (w *writer) attributes(tag string) attributeWriter {
	w.startTag(tag)
	return attributeWriter{w: w, start: len(w.buf)}
}

// finish ends the tag.
func (a *attributeWriter) finish() { a.w.endLine() }

// name starts an attribute, whose value comes next.
func (a *attributeWriter) name(name string) {
	if a.names != nil {
		a.names.put(name)
	}
	if len(a.w.buf) > a.start {
		a.w.buf = append(a.w.buf, ',')
	}
	a.w.text(name)
	a.w.buf = append(a.w.buf, '=')
}

// add adds an attribute without checking it.
func (a *attributeWriter) add(name, value string) {
	a.name(name)
	a.w.text(value)
}

// attributeSize returns the length of an attribute without quotes, or 0 for an empty
// value.
func attributeSize(name, value string) int {
	if value == "" {
		return 0
	}
	return len(",=") + len(name) + len(value)
}

// entriesSize returns the length of a list without quotes, or 0 for an empty list.
func entriesSize[T ~string](name string, list []T) int {
	if len(list) == 0 {
		return 0
	}
	n := len("=") + len(name)
	for _, s := range list {
		n += len(",") + len(s)
	}
	return n
}

// dateSize is the length of a date attribute, or 0 for the zero time.
func dateSize(name string, t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return len(`,=""`) + len(name) + len("2000-01-01T00:00:00.000Z")
}

// The methods below add one attribute of the given type. Unless a comment says
// otherwise, they add nothing for the zero value.

// text adds a quoted-string that may be empty.
func (a *attributeWriter) text(name, value string) {
	a.checkQuotes(name, value)
	a.fail(name, a.w.vars.check(value))
	a.name(name)
	a.w.quote()
	a.w.text(value)
	a.w.quote()
}

func (a *attributeWriter) checkQuotes(name, value string) {
	if strings.IndexByte(value, '"') >= 0 {
		a.w.fail(fmt.Errorf("%s contains a double quote", name))
	}
}

// fail keeps an error about an attribute.
func (a *attributeWriter) fail(name string, err error) {
	if err != nil {
		a.w.fail(fmt.Errorf("%s: %w", name, err))
	}
}

// quoted adds a quoted-string.
func (a *attributeWriter) quoted(name, value string) {
	if value != "" {
		a.text(name, value)
	}
}

// requiredQuoted adds a quoted-string that must not be empty.
func (a *attributeWriter) requiredQuoted(name, value string) {
	if value == "" {
		a.w.fail(fmt.Errorf("%s is empty", name))
	}
	a.quoted(name, value)
}

// entries adds a quoted, comma-separated list. Each check runs on the whole list
// before the next one, because only the first error is kept.
func (a *attributeWriter) entries[T ~string](name string, list []T) {
	if len(list) == 0 {
		return
	}
	for _, s := range list {
		if s == "" || strings.IndexByte(string(s), ',') >= 0 {
			a.w.fail(fmt.Errorf("%s has an invalid entry %q", name, string(s)))
		}
	}
	for _, s := range list {
		a.checkQuotes(name, string(s))
	}
	a.name(name)
	a.w.quote()
	for i, s := range list {
		a.fail(name, a.w.vars.check(string(s))) // no variable contains a comma
		if i > 0 {
			a.w.buf = append(a.w.buf, ',')
		}
		a.w.text(string(s))
	}
	a.w.quote()
}

// enum adds an enumerated-string.
func (a *attributeWriter) enum[T ~string](name string, value T, values ...T) {
	if value != "" {
		a.requiredEnum(name, value, values...)
	}
}

// requiredEnum adds an enumerated-string that must be one of values.
func (a *attributeWriter) requiredEnum[T ~string](name string, value T, values ...T) {
	if !slices.Contains(values, value) {
		a.w.fail(fmt.Errorf("invalid %s %q", name, string(value)))
	}
	a.add(name, string(value))
}

// yes adds an attribute that is YES.
func (a *attributeWriter) yes(name string, value bool) {
	if value {
		a.add(name, "YES")
	}
}

func (a *attributeWriter) integer(name string, n uint64) {
	if n != 0 {
		a.requiredInteger(name, n)
	}
}

// optionalInteger adds nothing if n is nil.
func (a *attributeWriter) optionalInteger(name string, n *uint64) {
	if n != nil {
		a.requiredInteger(name, *n)
	}
}

// requiredInteger also adds zero.
func (a *attributeWriter) requiredInteger(name string, n uint64) {
	a.name(name)
	a.w.buf = strconv.AppendUint(a.w.buf, n, 10)
}

func (a *attributeWriter) float(name string, f float64) {
	if f == 0 {
		return
	}
	if f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		_, err := parseFloat(strconv.FormatFloat(f, 'f', -1, 64))
		a.w.fail(fmt.Errorf("%s: %w", name, err))
	}
	a.name(name)
	a.w.buf = strconv.AppendFloat(a.w.buf, f, 'f', -1, 64)
}

func (a *attributeWriter) resolution(name string, r Resolution) {
	if r != (Resolution{}) {
		a.requiredInteger(name, r.Width)
		a.w.buf = append(a.w.buf, 'x')
		a.w.buf = strconv.AppendUint(a.w.buf, r.Height, 10)
	}
}

// optionalDuration adds nothing if d is nil.
func (a *attributeWriter) optionalDuration(name string, d *time.Duration) {
	if d != nil {
		a.requiredDuration(name, *d)
	}
}

// requiredDuration also adds zero.
func (a *attributeWriter) requiredDuration(name string, d time.Duration) {
	if d < 0 {
		a.w.fail(fmt.Errorf("%s is negative", name))
	}
	a.signedDuration(name, d)
}

// signedDuration also adds zero.
func (a *attributeWriter) signedDuration(name string, d time.Duration) {
	a.name(name)
	a.w.buf = appendDuration(a.w.buf, d)
}

// hex adds a hexadecimal-sequence.
func (a *attributeWriter) hex(name, value string) {
	if value != "" {
		a.fail(name, checkHex(value, a.w.vars))
		a.add(name, value)
	}
}

// date adds a quoted date, or the text of a date that uses a variable.
func (a *attributeWriter) date(name string, t time.Time, text string) {
	if text != "" {
		if !t.IsZero() {
			a.w.fail(fmt.Errorf("%s has both a date and a text", name))
		}
		a.reference(name, text, dateChars)
	} else if !t.IsZero() {
		a.name(name)
		a.w.quote()
		a.w.date(t)
		a.w.quote()
	}
}

// byteRange adds a quoted byte range.
func (a *attributeWriter) byteRange(name string, b *ByteRange) {
	if b == nil {
		return
	}
	if b.Text != "" {
		if b.Length != 0 || b.Offset != nil {
			a.w.fail(fmt.Errorf("%s has both a range and a text", name))
		}
		a.reference(name, b.Text, byteRangeChars)
	} else {
		a.name(name)
		a.w.quote()
		a.w.buf = appendByteRange(a.w.buf, b)
		a.w.quote()
	}
}

// reference adds a quoted-string that uses a variable.
func (a *attributeWriter) reference(name, value, allowed string) {
	a.fail(name, checkReference(value, allowed, a.w.vars))
	a.text(name, value)
}
