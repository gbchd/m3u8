package m3u8

import (
	"fmt"
	"strings"
)

// variables holds the names of the variables declared so far.
type variables map[string]bool

// check checks that every variable used in s is declared (Section 6.3.1).
func (v variables) check(s string) error {
	for {
		start, end := nextVariable(s)
		if start < 0 {
			return nil
		}
		if name := s[start+len("{$") : end-len("}")]; !v[name] {
			return fmt.Errorf("variable %q is not declared before it is used", name)
		}
		s = s[end:]
	}
}

// nextVariable finds the first {$name} in s (Section 4.3). It returns -1 if
// there is none.
func nextVariable(s string) (start, end int) {
	if strings.IndexByte(s, '{') < 0 {
		return -1, -1 // most text
	}
	for {
		i := strings.Index(s[end:], "{$")
		if i < 0 {
			return -1, -1
		}
		start = end + i
		name := start + len("{$")
		end = name
		for end < len(s) && isVariableNameByte(s[end]) {
			end++
		}
		if end > name && end < len(s) && s[end] == '}' {
			return start, end + 1
		}
		// A name has no brace, so the next variable cannot start before end.
	}
}

func isVariableNameByte(c byte) bool {
	return isLetter(c) || isDigit(c) || c == '_' || c == '-'
}

// isVariableName applies Section 4.4.2.3.
func isVariableName(s string) bool { return s != "" && allBytes(s, isVariableNameByte) }

// hasVariable reports whether s uses a variable.
func hasVariable(s string) bool {
	start, _ := nextVariable(s)
	return start >= 0
}

// replaceVariables replaces each variable in s. It returns s if there is none.
func replaceVariables(s, replacement string) string {
	start, end := nextVariable(s)
	if start < 0 {
		return s
	}
	var b strings.Builder
	for start >= 0 {
		b.WriteString(s[:start])
		b.WriteString(replacement)
		s = s[end:]
		start, end = nextVariable(s)
	}
	b.WriteString(s)
	return b.String()
}

// matches reports whether s is valid. The value of a variable is not known, so
// it becomes \x00, which text never contains, and valid says where a variable can
// be.
func matches(valid func(string) bool, s string) bool {
	return valid(replaceVariables(s, "\x00"))
}

// checkPattern checks that s is empty or valid.
func checkPattern(name string, valid func(string) bool, s string) error {
	if s != "" && !matches(valid, s) {
		return fmt.Errorf("invalid %s %q", name, s)
	}
	return nil
}
