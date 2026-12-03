package m3u8

import (
	"fmt"
	"strconv"
	"strings"
)

// Resolution is a decimal-resolution, in pixels.
type Resolution struct{ Width, Height uint64 }

// ByteRange is a part of a resource.
type ByteRange struct {
	Length uint64
	Offset *uint64 // nil: starts where the previous range ended
	// Text is a BYTERANGE attribute that uses a variable, as written. Length and
	// Offset are then zero, because the value of a variable is not known.
	Text string
}

// parseInteger reads a decimal-integer.
func parseInteger(s string) (uint64, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	// Section 4.2 limits the length to 20 characters.
	if err != nil || len(s) > 20 {
		return 0, fmt.Errorf("invalid decimal-integer %q", s)
	}
	return n, nil
}

// parseFloat reads a decimal-floating-point.
func parseFloat(s string) (float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || !isSignedDecimal(s) || s[0] == '-' {
		return 0, fmt.Errorf("invalid decimal-floating-point %q", s)
	}
	return f, nil
}

// parseResolution reads a decimal-resolution.
func parseResolution(s string) (Resolution, error) {
	width, height, found := strings.Cut(s, "x")
	w, err := parseInteger(width)
	h, err2 := parseInteger(height)
	if !found || err != nil || err2 != nil {
		return Resolution{}, fmt.Errorf("invalid decimal-resolution %q", s)
	}
	return Resolution{w, h}, nil
}

// checkHex checks a hexadecimal-sequence (Section 4.2). The value of a variable
// is not known, so only the text around it is checked.
func checkHex(s string, vars variables) error {
	if err := vars.check(s); err != nil {
		return err
	}
	rest := replaceVariables(s, "")
	valid := isHexSequence(s)
	if rest != s {
		valid = strings.Trim(rest, "0123456789ABCDEFxX") == ""
	}
	if !valid {
		return fmt.Errorf("invalid hexadecimal-sequence %q", s)
	}
	return nil
}

// upperHex makes hexadecimal digits uppercase, except in variable names.
func upperHex(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'f' {
			b[i] = c - 'a' + 'A'
		}
	}
	for pos := 0; ; {
		start, end := nextVariable(s[pos:])
		if start < 0 {
			return string(b)
		}
		copy(b[pos+start:pos+end], s[pos+start:pos+end])
		pos += end
	}
}

// isHexSequence reports whether s is a hexadecimal-sequence (Section 4.2).
func isHexSequence(s string) bool {
	return len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') && allBytes(s[2:], isHexDigit)
}

// isSignedDecimal reports whether s is a signed-decimal-floating-point
// (Section 4.2).
func isSignedDecimal(s string) bool {
	whole, frac, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
	return (whole != "" || frac != "") && allBytes(whole, isDigit) && allBytes(frac, isDigit)
}

func isHexDigit(c byte) bool { return isDigit(c) || 'A' <= c && c <= 'F' }

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isLetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

// isLabelByte allows the characters of attribute names (Section 4.2) and of
// CHANNELS and ALLOWED-CPC lists.
func isLabelByte(c byte) bool { return isDigit(c) || 'A' <= c && c <= 'Z' || c == '-' }

// allBytes reports whether every byte of s is valid.
func allBytes(s string, valid func(byte) bool) bool {
	for i := range len(s) {
		if !valid(s[i]) {
			return false
		}
	}
	return true
}

// parseByteRange reads <n>[@<o>] (Section 4.4.4.2).
func parseByteRange(s string) (*ByteRange, error) {
	length, offset, found := strings.Cut(s, "@")
	n, err := parseInteger(length)
	if err != nil {
		return nil, err
	}
	b := &ByteRange{Length: n}
	if found {
		o, err := parseInteger(offset)
		if err != nil {
			return nil, err
		}
		b.Offset = &o
	}
	return b, nil
}

// checkReference checks a value that uses a variable (Section 4.3). The value of
// the variable is not known, so only the text around it is checked.
func checkReference(s, allowed string, vars variables) error {
	if err := vars.check(s); err != nil {
		return err
	}
	if !hasVariable(s) || strings.Trim(replaceVariables(s, ""), allowed) != "" {
		return fmt.Errorf("invalid value %q", s)
	}
	return nil
}

// The characters that can be around a variable.
const (
	byteRangeChars = "0123456789@"
	dateChars      = "0123456789-+:.,TWZ"
)

func appendByteRange(buf []byte, b *ByteRange) []byte {
	buf = strconv.AppendUint(buf, b.Length, 10)
	if b.Offset != nil {
		buf = append(buf, '@')
		buf = strconv.AppendUint(buf, *b.Offset, 10)
	}
	return buf
}
