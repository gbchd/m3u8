package m3u8

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// errIgnoreTag means the spec says to ignore the tag (Section 6.3.1).
var errIgnoreTag = errors.New("ignored tag")

var errDuplicateAttribute = errors.New("attribute appears twice")

// Attribute keeps its value as written, without the quotes.
type Attribute struct {
	Name   string
	Value  string
	Quoted bool
}

type readAttribute struct {
	Attribute
	used bool
}

// attributeReader reads the values of an attribute list by name. It keeps the
// first error, which finish returns. Parse uses one reader for all tags, so
// nothing may keep list after its tag.
type attributeReader struct {
	list   []readAttribute
	names  nameSet // of list
	vars   variables
	ignore bool
	err    error
}

// read replaces the attributes with those of an attribute list (Section 4.2). If
// that fails, the reader has no attributes and finish returns the error.
func (a *attributeReader) read(s string) *attributeReader {
	if a.list == nil {
		a.list, a.names.few = make([]readAttribute, 0, 8), make([]string, 0, 8)
	}
	a.list, a.ignore, a.err = a.list[:0], false, nil
	a.names.clear()
	if err := a.split(s); err != nil {
		a.list, a.err = a.list[:0], err
	}
	return a
}

func (a *attributeReader) split(s string) error {
	for more := true; more; {
		n := 0
		for n < len(s) && isLabelByte(s[n]) {
			n++
		}
		if n == 0 || n == len(s) || s[n] != '=' {
			return fmt.Errorf("invalid attribute list at %q", s)
		}
		name, rest := s[:n], s[n+1:]
		attr := Attribute{Name: name}
		if strings.HasPrefix(rest, `"`) {
			var found bool
			attr.Quoted = true
			attr.Value, rest, found = strings.Cut(rest[1:], `"`)
			if !found {
				return fmt.Errorf("%s has no closing quote", name)
			}
			s, more = strings.CutPrefix(rest, ",")
			if !more && rest != "" {
				return fmt.Errorf("unexpected %q after %s", rest, name)
			}
		} else {
			attr.Value, s, more = strings.Cut(rest, ",")
			if attr.Value == "" || !allBytes(attr.Value, func(c byte) bool { return c != '"' && c != ' ' && c != '\t' }) {
				return fmt.Errorf("invalid value %q for %s", attr.Value, name)
			}
		}
		if !a.names.add(name) {
			return fmt.Errorf("%s: %w", name, errDuplicateAttribute)
		}
		a.list = append(a.list, readAttribute{Attribute: attr})
	}
	return nil
}

func isAttributeName(s string) bool {
	return s != "" && allBytes(s, isLabelByte)
}

// finish is called after every known attribute is read. It returns
// errIgnoreTag if the spec says to ignore the tag, which comes before other
// errors because a newer version may have changed the rules of such a tag.
func (a *attributeReader) finish() error {
	for _, attr := range a.list {
		if !attr.used && strings.HasPrefix(attr.Name, "REQ-") {
			return errIgnoreTag
		}
	}
	if a.ignore {
		return errIgnoreTag
	}
	return a.err
}

// fail keeps err if it is the first error.
func (a *attributeReader) fail(name string, err error) {
	if a.err == nil && err != nil {
		a.err = fmt.Errorf("%s: %w", name, err)
	}
}

func (a *attributeReader) has(name string) bool {
	return a.find(name) != nil
}

// find returns nil if the attribute is missing.
func (a *attributeReader) find(name string) *readAttribute {
	for i := range a.list {
		if a.list[i].Name == name {
			return &a.list[i]
		}
	}
	return nil
}

// require fails if one of the attributes is missing.
func (a *attributeReader) require(names ...string) {
	for _, name := range names {
		if !a.has(name) {
			a.fail(name, errors.New("required attribute is missing"))
		}
	}
}

// forbid fails if one of the attributes is present.
func (a *attributeReader) forbid(names ...string) {
	for _, name := range names {
		if a.has(name) {
			a.fail(name, errors.New("attribute is not allowed here"))
		}
	}
}

// lookup returns the value as written. ok is false if it is missing or does
// not have the right quoting.
func (a *attributeReader) lookup(name string, quoted bool) (value string, ok bool) {
	attr := a.find(name)
	if attr == nil {
		return "", false
	}
	attr.used = true
	if attr.Quoted != quoted {
		if quoted {
			a.fail(name, errors.New("value must be in quotes"))
		} else {
			a.fail(name, errors.New("value must not be in quotes"))
		}
		return "", false
	}
	return attr.Value, true
}

// The methods below read one attribute of the given type. Unless a comment says
// otherwise, they return the zero value if it is missing.

// text reads a quoted-string that may be empty.
func (a *attributeReader) text(name string) (value string, ok bool) {
	value, ok = a.lookup(name, true)
	a.fail(name, a.vars.check(value))
	return value, ok
}

// quoted reads a quoted-string that must not be empty (Section 4.2).
func (a *attributeReader) quoted(name string) string {
	value, ok := a.text(name)
	if ok && value == "" {
		a.fail(name, errors.New("value is empty"))
	}
	return value
}

// entries reads a quoted, comma-separated list.
func (a *attributeReader) entries(name string) []string {
	value := a.quoted(name)
	if value == "" {
		return nil
	}
	list := strings.Split(value, ",")
	if slices.Contains(list, "") {
		a.fail(name, errors.New("list has an empty entry"))
	}
	return list
}

// enum reads an enumerated-string. Other values than those make finish ignore
// the tag.
func (a *attributeReader) enum[T ~string](name string, values ...T) T {
	value, ok := a.lookup(name, false)
	if ok && !slices.Contains(values, T(value)) {
		a.ignore = true
	}
	return T(value)
}

// yes reads an enumerated-string that is YES or NO.
func (a *attributeReader) yes(name string) bool {
	return a.enum(name, "YES", "NO") == "YES"
}

// unquoted reads a value without quotes.
func (a *attributeReader) unquoted[T any](name string, parse func(string) (T, error)) T {
	value, ok := a.lookup(name, false)
	if !ok {
		var zero T
		return zero
	}
	v, err := parse(value)
	a.fail(name, err)
	return v
}

func (a *attributeReader) integer(name string) uint64 {
	return a.unquoted(name, parseInteger)
}

// optionalInteger returns nil if the attribute is missing.
func (a *attributeReader) optionalInteger(name string) *uint64 {
	if !a.has(name) {
		return nil
	}
	return new(a.integer(name))
}

func (a *attributeReader) float(name string) float64 {
	return a.unquoted(name, parseFloat)
}

func (a *attributeReader) resolution(name string) Resolution {
	return a.unquoted(name, parseResolution)
}

func (a *attributeReader) duration(name string) time.Duration {
	return a.unquoted(name, parseDuration)
}

// optionalDuration returns nil if the attribute is missing.
func (a *attributeReader) optionalDuration(name string) *time.Duration {
	if !a.has(name) {
		return nil
	}
	return new(a.duration(name))
}

func (a *attributeReader) signedDuration(name string) time.Duration {
	return a.unquoted(name, parseSignedDuration)
}

// hex reads a hexadecimal-sequence as written.
func (a *attributeReader) hex(name string) string {
	return a.unquoted(name, func(s string) (string, error) { return s, checkHex(s, a.vars) })
}

// date reads a quoted date. If it uses a variable, it returns the text as written.
func (a *attributeReader) date(name string) (t time.Time, text string) {
	value, ok := a.lookup(name, true)
	if !ok {
		return time.Time{}, ""
	}
	if hasVariable(value) {
		a.fail(name, checkReference(value, dateChars, a.vars))
		return time.Time{}, value
	}
	t, err := parseDate(value)
	a.fail(name, err)
	return t, ""
}

// byteRange reads a quoted byte range.
func (a *attributeReader) byteRange(name string) *ByteRange {
	value, ok := a.lookup(name, true)
	if !ok {
		return nil
	}
	if hasVariable(value) {
		a.fail(name, checkReference(value, byteRangeChars, a.vars))
		return &ByteRange{Text: value}
	}
	b, err := parseByteRange(value)
	a.fail(name, err)
	return b
}

// nameSet finds names that appear twice. Comparing a few names one by one is
// faster than a map. For many names it is far slower, so then a map is used.
type nameSet struct {
	few  []string
	many map[string]bool // nil until there are more than maxFew names
}

// maxFew is high enough for every attribute that the spec gives one tag.
const maxFew = 32

// add reports whether name is new.
func (n *nameSet) add(name string) bool {
	if n.has(name) {
		return false
	}
	n.put(name)
	return true
}

func (n *nameSet) has(name string) bool {
	if n.many != nil {
		return n.many[name]
	}
	return slices.Contains(n.few, name)
}

// put adds a name without looking for it first.
func (n *nameSet) put(name string) {
	if n.many != nil {
		n.many[name] = true
		return
	}
	n.few = append(n.few, name)
	if len(n.few) > maxFew {
		n.many = map[string]bool{}
		for _, name := range n.few {
			n.many[name] = true
		}
	}
}

// clear drops the map. Emptying it would be slow after a tag with many names.
func (n *nameSet) clear() { n.few, n.many = n.few[:0], nil }
