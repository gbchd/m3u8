package m3u8

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"
)

// Start is EXT-X-START.
type Start struct {
	TimeOffset time.Duration // zero is a real value
	Precise    bool
}

// Define is EXT-X-DEFINE. It sets exactly one of Name, Import or QueryParam.
type Define struct {
	Name, Value string // Value may be empty
	Import      string
	QueryParam  string
}

// header holds the tags both playlist kinds share.
type header struct {
	version             int
	independentSegments bool
	start               *Start
	defines             []Define
}

type headerParser struct {
	header
	media bool
	seen  uint // once bits of the tags so far
}

func (p *headerParser) checkOnce(l *line) error {
	if p.seen&l.once != 0 {
		return fmt.Errorf("%s appears twice", l.name)
	}
	p.seen |= l.once
	return nil
}

func (p *headerParser) parseTag(l *line, a *attributeReader) error {
	var err error
	switch l.name {
	case "EXT-X-VERSION":
		p.version, err = parseVersion(l.value)
	case "EXT-X-INDEPENDENT-SEGMENTS":
		p.independentSegments = true
	case "EXT-X-START":
		p.start, err = parseStart(a.read(l.value))
	case "EXT-X-DEFINE":
		if a.vars == nil {
			a.vars = variables{}
		}
		var d Define
		if d, err = parseDefine(a.read(l.value)); err == nil {
			err = d.declare(a.vars, p.media)
		}
		if err == nil {
			p.defines = append(p.defines, d)
		}
	}
	return err
}

func parseVersion(value string) (int, error) {
	n, err := parseInteger(value)
	if err != nil {
		return 0, err
	}
	if n > math.MaxInt {
		return 0, fmt.Errorf("version %q is out of range", value)
	}
	return int(n), nil
}

func parseStart(a *attributeReader) (*Start, error) {
	a.require("TIME-OFFSET")
	s := Start{
		TimeOffset: a.signedDuration("TIME-OFFSET"),
		Precise:    a.yes("PRECISE"),
	}
	if err := a.finish(); err != nil {
		return nil, err
	}
	return &s, nil
}

func parseDefine(a *attributeReader) (Define, error) {
	d := Define{
		Name:       a.quoted("NAME"),
		Import:     a.quoted("IMPORT"),
		QueryParam: a.quoted("QUERYPARAM"),
	}
	// VALUE is ignored without NAME.
	val, _ := a.text("VALUE")
	if d.Name != "" {
		a.require("VALUE")
		d.Value = val
	}
	return d, a.finish()
}

// declare checks d (Section 4.4.2.3) and adds its name to vars. The values
// that IMPORT and QUERYPARAM point to are outside the playlist, so they are
// not checked.
func (d Define) declare(vars variables, media bool) error {
	names := slices.DeleteFunc([]string{d.Name, d.Import, d.QueryParam}, func(s string) bool { return s == "" })
	switch {
	case len(names) != 1:
		return errors.New("EXT-X-DEFINE needs exactly one of NAME, IMPORT and QUERYPARAM")
	case !isVariableName(names[0]):
		return fmt.Errorf("invalid variable name %q", names[0])
	case vars[names[0]]:
		return fmt.Errorf("variable %q is declared twice", names[0])
	case d.Import != "" && !media:
		return errors.New("IMPORT is not allowed in a multivariant playlist")
	case d.Value != "" && d.Name == "":
		return errors.New("VALUE needs NAME")
	}
	vars[names[0]] = true
	return nil
}

// header writes the shared tags. Definitions come first because variables must
// be declared before they are used (Section 6.3.1).
func (w *writer) header(h header, media bool) {
	w.flag("EXTM3U")
	if h.version < 0 {
		w.fail(errors.New("version is negative"))
	}
	if h.version != 0 {
		w.startTag("EXT-X-VERSION")
		w.line(strconv.Itoa(h.version))
	}
	w.items("Defines", len(h.defines), func(i int) { w.define(h.defines[i], media) })
	if h.independentSegments {
		w.flag("EXT-X-INDEPENDENT-SEGMENTS")
	}
	if h.start != nil {
		a := w.attributes("EXT-X-START")
		a.signedDuration("TIME-OFFSET", h.start.TimeOffset)
		a.yes("PRECISE", h.start.Precise)
		a.finish()
	}
}

func (w *writer) define(d Define, media bool) {
	a := w.attributes("EXT-X-DEFINE")
	a.quoted("NAME", d.Name)
	if d.Name != "" {
		a.text("VALUE", d.Value)
	}
	a.quoted("IMPORT", d.Import)
	a.quoted("QUERYPARAM", d.QueryParam)
	a.finish()
	// Last, because a variable cannot be used in its own definition.
	if w.vars == nil {
		w.vars = variables{}
	}
	w.fail(d.declare(w.vars, media))
}
