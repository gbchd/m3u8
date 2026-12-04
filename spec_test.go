package m3u8

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// specCase is a playlist in testdata and what the spec says about it. The
// expectations are written from the spec, never from what the code returns.
type specCase struct {
	Name   string          // testdata/<Name>.m3u8
	Rules  []string        // IDs in the list of rules
	Kind   string          // media or multivariant
	Expect string          // read, reject, report or advise
	Line   int             // reject: the line the error names; 0: any line
	Want   json.RawMessage // the struct, unless Expect is reject
	// Written lines are the lines of the file, whatever their order and the
	// order of their attributes.
	SameLines bool
	Doubt     string // the other reading, if the spec has two
}

// These have no MarshalText, so that encoding/json writes their fields.
type (
	mediaFields        MediaPlaylist
	multivariantFields MultivariantPlaylist
)

func specCases(t *testing.T) []specCase {
	t.Helper()
	files, err := filepath.Glob("testdata/spec-*.json")
	if err != nil {
		t.Fatal(err)
	}
	all := make([]specCase, 0, len(files))
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var cases []specCase
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		if err := d.Decode(&cases); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		all = append(all, cases...)
	}
	return all
}

// fields returns the JSON of the struct that c.Want stands for.
func (c specCase) fields(t *testing.T) string {
	t.Helper()
	var p any = new(mediaFields)
	if c.Kind == "multivariant" {
		p = new(multivariantFields)
	}
	d := json.NewDecoder(bytes.NewReader(c.Want))
	d.DisallowUnknownFields()
	if err := d.Decode(p); err != nil {
		t.Fatalf("Want: %v", err)
	}
	return toJSON(t, p)
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// sortedLines returns the lines with their attributes sorted, then sorts them.
func sortedLines(text string) []string {
	var lines []string
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || line[0] == '#' && !strings.HasPrefix(line, "#EXT") {
			continue
		}
		if name, list, ok := strings.Cut(line, ":"); ok && line[0] == '#' && strings.Contains(list, "=") {
			quoted, start := false, 0
			var attributes []string
			for i, r := range list {
				quoted = quoted != (r == '"')
				if r == ',' && !quoted {
					attributes = append(attributes, list[start:i])
					start = i + 1
				}
			}
			attributes = append(attributes, list[start:])
			slices.Sort(attributes)
			line = name + ":" + strings.Join(attributes, ",")
		}
		lines = append(lines, line)
	}
	slices.Sort(lines)
	return lines
}

// TestSpecFormat checks the cases without parsing a playlist.
func TestSpecFormat(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range specCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			if seen[c.Name] || !strings.HasPrefix(c.Name, "spec-") || len(c.Rules) == 0 {
				t.Error("needs rules and a name of its own that starts with spec-")
			}
			seen[c.Name] = true
			readFixture(t, c.Name)
			if c.Kind != "media" && c.Kind != "multivariant" {
				t.Errorf("Kind is %q", c.Kind)
			}
			switch c.Expect {
			case "reject":
				if c.Want != nil || c.SameLines {
					t.Error("reject has no Want and no SameLines")
				}
			case "read", "report", "advise":
				c.fields(t)
			default:
				t.Errorf("Expect is %q", c.Expect)
			}
		})
	}
}

// checkRules checks that errs, from Validate, name only sections of c.Rules if the
// case is a report, and that it is empty otherwise.
func (c specCase) checkRules(t *testing.T, errs []error) {
	t.Helper()
	if c.Expect != "report" {
		if len(errs) > 0 {
			t.Errorf("Validate: got %v, want no error", errs)
		}
		return
	}
	if len(errs) == 0 {
		t.Errorf("Validate: got no error, want one about %v", c.Rules)
	}
	for _, err := range errs {
		var ruleErr *RuleError
		if !errors.As(err, &ruleErr) {
			t.Fatalf("Validate: got %v, want a *RuleError", err)
		}
		inSection := func(rule string) bool { return strings.HasPrefix(rule, ruleErr.Section+"#") }
		if !slices.ContainsFunc(c.Rules, inSection) {
			t.Errorf("Validate: got %v, want only errors about %v", err, c.Rules)
		}
	}
}

func TestSpec(t *testing.T) {
	for _, c := range specCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			data := readFixture(t, c.Name)
			if c.Expect == "reject" {
				_, err := Parse(data)
				var parseErr *ParseError
				if !errors.As(err, &parseErr) {
					t.Fatalf("got %v, want a *ParseError", err)
				}
				if c.Line != 0 && parseErr.Line != c.Line {
					t.Errorf("got %v, want line %d", err, c.Line)
				}
				return
			}
			p, text := roundTrip(t, data)
			var got string
			switch p := p.(type) {
			case *MediaPlaylist:
				got = toJSON(t, (*mediaFields)(p))
			case *MultivariantPlaylist:
				got = toJSON(t, (*multivariantFields)(p))
			}
			if want := c.fields(t); got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
			if c.SameLines {
				if got, want := sortedLines(text), sortedLines(string(data)); !slices.Equal(got, want) {
					t.Errorf("wrote %q\nwant  %q", got, want)
				}
			}
			c.checkRules(t, p.Validate())
		})
	}
}
