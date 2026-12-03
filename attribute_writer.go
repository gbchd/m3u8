package m3u8

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// attributeWriter writes a tag with an attribute list. Its methods have the names
// of the attributeReader methods that read the result.
type attributeWriter struct {
	w     *writer
	start int // of the list in the buffer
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
