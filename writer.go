package m3u8

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// writer builds playlist text and keeps the first error.
type writer struct {
	buf   []byte
	start int // of the line that is being written
	vars  variables
	names nameSet // of the attributes of a date range
	err   error
}

// newBuffer makes a buffer for text that is at least minSize long. The minSize
// methods add up the parts that are written for sure, so a buffer is never much
// larger than the text.
func newBuffer(minSize int) []byte { return make([]byte, 0, minSize+minSize/4+128) }

// linesSize returns the length of lines with their line breaks.
func linesSize(lines []string) int {
	n := len(lines)
	for _, s := range lines {
		n += len(s)
	}
	return n
}

func (w *writer) bytes() ([]byte, error) {
	if w.err != nil {
		return nil, fmt.Errorf("m3u8: %w", w.err)
	}
	return w.buf, nil
}

// fail keeps err if it is the first error. It is short so that the compiler can
// inline it, because most calls have no error.
func (w *writer) fail(err error) {
	if err != nil && w.err == nil {
		w.err = err
	}
}

// items writes the n items of a list. It stops at the first error and adds the name
// of the list and the index of the item to it.
func (w *writer) items(list string, n int, write func(i int)) {
	for i := 0; i < n && w.err == nil; i++ {
		write(i)
		if w.err != nil {
			w.err = fmt.Errorf("%s[%d]: %w", list, i, w.err)
		}
	}
}

// text adds s to the line.
func (w *writer) text(s string) { w.buf = append(w.buf, s...) }

func (w *writer) quote() { w.buf = append(w.buf, '"') }

// date adds a date to the line.
func (w *writer) date(t time.Time) {
	w.fail(checkDate(t))
	w.buf = appendDate(w.buf, t)
}

// endLine ends the line. Every line goes through it, so no value can add a line
// break or other text that Parse rejects.
func (w *writer) endLine() {
	w.fail(checkText(w.buf[w.start:]))
	w.buf = append(w.buf, '\n')
	w.start = len(w.buf)
}

// line writes one line.
func (w *writer) line(s string) {
	w.text(s)
	w.endLine()
}

// flag writes a tag without a value.
func (w *writer) flag(name string) {
	w.buf = append(w.buf, '#')
	w.line(name)
}

// startTag starts a tag with a value, which comes next.
func (w *writer) startTag(name string) {
	w.buf = append(w.buf, '#')
	w.text(name)
	w.buf = append(w.buf, ':')
}

// integerTag writes a tag whose value is an integer.
func (w *writer) integerTag(name string, n uint64) {
	w.startTag(name)
	w.buf = strconv.AppendUint(w.buf, n, 10)
	w.endLine()
}

func (w *writer) uri(s string) {
	w.fail(checkURI(s, w.vars))
	w.line(s)
}

func (w *writer) unknownTags(lines []string) {
	w.items("UnknownTags", len(lines), func(i int) {
		s := lines[i]
		if !strings.HasPrefix(s, "#EXT") {
			w.fail(fmt.Errorf("unknown tag %q does not start with #EXT", s))
			return
		}
		name, _ := splitTag(s)
		if _, known := findTag(name); known {
			w.fail(fmt.Errorf("unknown tag %q is a known tag", s))
		}
		w.line(s)
	})
}
