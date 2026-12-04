package m3u8

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// parseDuration reads a decimal-floating-point number of seconds. It works on
// the digits because a float64 cannot hold every nanosecond.
func parseDuration(s string) (time.Duration, error) {
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("number of seconds %q is negative", s)
	}
	return parseSignedDuration(s)
}

// parseSignedDuration reads a signed-decimal-floating-point number of seconds.
func parseSignedDuration(s string) (time.Duration, error) {
	digits, negative := strings.CutPrefix(s, "-")
	whole, frac, _ := strings.Cut(digits, ".")
	if whole == "" && frac == "" || !allBytes(whole, isDigit) || !allBytes(frac, isDigit) {
		return 0, fmt.Errorf("invalid number of seconds %q", s)
	}
	limit := uint64(math.MaxInt64)
	if negative {
		limit++
	}
	n := uint64(0) // nanoseconds
	for i := range len(whole) + 9 {
		digit := byte('0')
		if i < len(whole) {
			digit = whole[i]
		} else if j := i - len(whole); j < len(frac) {
			digit = frac[j]
		}
		// The first test keeps the multiplication from wrapping.
		if n > limit/10 {
			return 0, fmt.Errorf("number of seconds %q is too large", s)
		}
		n = n*10 + uint64(digit-'0')
	}
	if len(frac) > 9 && frac[9] >= '5' {
		n++
	}
	if n > limit {
		return 0, fmt.Errorf("number of seconds %q is too large", s)
	}
	if negative {
		return -time.Duration(n), nil // #nosec G115 -- n is at most limit, and the negation of MinInt64 is itself
	}
	return time.Duration(n), nil // #nosec G115 -- n is at most limit
}

// appendDuration writes seconds with as many decimals as needed.
func appendDuration(buf []byte, d time.Duration) []byte {
	sec, ns := d/time.Second, d%time.Second
	if d < 0 {
		buf = append(buf, '-')
		sec, ns = -sec, -ns
	}
	buf = strconv.AppendInt(buf, int64(sec), 10)
	if ns != 0 {
		buf = append(buf, '.')
	}
	for ; ns != 0; ns = ns % 1e8 * 10 {
		buf = append(buf, '0'+byte(ns/1e8)) // #nosec G115 -- a digit
	}
	return buf
}
