package m3u8

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// randomText joins random pieces.
func randomText(r *rand.Rand, pieces []string) string {
	var b strings.Builder
	for range r.IntN(10) {
		b.WriteString(pieces[r.IntN(len(pieces))])
	}
	return b.String()
}

// TestPatterns compares each check with the regular expression that says the same.
func TestPatterns(t *testing.T) {
	pieces := []string{"0", "1", "9", "a", "f", "g", "z", "A", "F", "G", "Z", "x", "X", "0x", "-", "+", ".", "/", ",", ":", "=", "_", "{$", "}", "{$a}", " ", "@", "[", "`", "{", "\x00", "\n", "\xff", "é"}
	channels := `^([0-9]+(/([A-Z0-9-]+(,[A-Z0-9-]+)*)?|/[A-Z0-9-]+(,[A-Z0-9-]+)*(/([A-Z0-9-]+(,[A-Z0-9-]+)*)?)+)?|[A-Z0-9,/\x00-]*\x00[A-Z0-9,/\x00-]*)$`
	tests := map[string]struct {
		pattern string
		check   func(string) bool
	}{
		"variable name":       {`^[a-zA-Z0-9_-]+$`, isVariableName},
		"hexadecimal":         {`^0[xX][0-9A-F]+$`, isHexSequence},
		"signed decimal":      {`^-?([0-9]+\.?[0-9]*|\.[0-9]+)$`, isSignedDecimal},
		"absolute URI":        {`^[a-zA-Z][a-zA-Z0-9+.-]*:`, isAbsoluteURI},
		"KEYFORMATVERSIONS":   {`^0*[1-9][0-9]*(/0*[1-9][0-9]*)*$`, isKeyFormatVersions},
		"stable ID":           {`^[a-zA-Z0-9+/=._\x00-]+$`, isStableID},
		"INSTREAM-ID":         {`^[a-zA-Z0-9.\x00]+$`, isInstreamID},
		"CHANNELS":            {channels, isChannels},
		"SUPPLEMENTAL-CODECS": {`^[^/]+(/[^/]+)*$`, isSupplementalCodec},
		"caption ID":          {`^(CC[1-4]|SERVICE([1-9]|[1-5][0-9]|6[0-3]))$|\x00`, isCaptionID},
		"ALLOWED-CPC":         {`^(.+:[A-Z0-9-]|.*\x00)[A-Z0-9-]*(/[A-Z0-9-]+)*$`, isAllowedCPC},
		"variable":            {`\{\$[a-zA-Z0-9_-]+\}`, hasVariable},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			re := regexp.MustCompile(tt.pattern)
			r := rand.New(rand.NewPCG(1, 2))
			// Few pieces make long matches likely.
			sets := [][]string{pieces, {"0", "1", "A", "-", "/", ","}, {"0", "7", ".", "-"}, {"a", ":", "A", "/", "\x00", "\n"}, {"0x", "A", "0"}, {"{$", "a", "}", "{", "$"}, {"CC", "SERVICE", "0", "1", "3", "4", "6", "9", "\x00"}}
			for range 30_000 {
				s := randomText(r, sets[r.IntN(len(sets))])
				if s == "" {
					continue // the checks are not used for empty text
				}
				if got, want := tt.check(s), re.MatchString(s); got != want {
					t.Fatalf("%q: got %v, want %v", s, got, want)
				}
			}
		})
	}
}

func TestVariables(t *testing.T) {
	re := regexp.MustCompile(`\{\$([a-zA-Z0-9_-]+)\}`)
	r := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"{$", "{", "$", "}", "{$a}", "{$b-_9}", "a", "f", ".", "\x00", "\xff"}
	for range 30_000 {
		s := randomText(r, pieces)
		if got, want := replaceVariables(s, "<>"), re.ReplaceAllString(s, "<>"); got != want {
			t.Fatalf("%q: got %q, want %q", s, got, want)
		}
		want := ""
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			if m[1] != "a" {
				want = fmt.Sprintf("variable %q is not declared before it is used", m[1])
				break
			}
		}
		got := ""
		if err := (variables{"a": true}).check(s); err != nil {
			got = err.Error()
		}
		if got != want {
			t.Fatalf("%q: got error %q, want %q", s, got, want)
		}
		upper := []byte(s)
		for i, c := range upper {
			if 'a' <= c && c <= 'f' {
				upper[i] = c - 'a' + 'A'
			}
		}
		for _, m := range re.FindAllStringIndex(s, -1) {
			copy(upper[m[0]:m[1]], s[m[0]:m[1]])
		}
		if got := upperHex(s); got != string(upper) {
			t.Fatalf("%q: got %q, want %q", s, got, upper)
		}
	}
}

// TestLongVariables checks that a long run of unfinished variables is not slow.
func TestLongVariables(t *testing.T) {
	for _, s := range []string{"{$", "{", "{$a", "{${"} {
		start := time.Now()
		if hasVariable(strings.Repeat(s, 1<<20)) {
			t.Errorf("%q: found a variable", s)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("%q: took %v", s, d)
		}
	}
}

// TestDatePatterns compares parseDate with a regular expression. The dates it
// tries all exist, so only the form of the text decides.
func TestDatePatterns(t *testing.T) {
	pattern := func(dash, colon string) string {
		return `(?:\d{4}` + dash + `(?:(?:0[1-9]|1[0-2])` + dash + `(?:0[1-9]|1\d|2[0-8])|W(?:0[1-9]|[1-4]\d)` + dash + `[1-7]|(?:00[1-9]|0[1-9]\d|[12]\d{2}))` +
			`(?:T(?:[01]\d|2[0-3])(?:` + colon + `[0-5]\d(?:` + colon + `[0-5]\d)?)?(?:[.,]\d+)?(?:Z|[+-](?:[01]\d|2[0-3])(?::?[0-5]\d)?)?)?)`
	}
	re := regexp.MustCompile(`^(?:` + pattern("-", ":") + `|` + pattern("", "") + `)$`)
	r := rand.New(rand.NewPCG(1, 2))
	parts := [][]string{{"2010", "201", "20100"}, {"-", ""}, {"02", "W07", "050", "2", "1"}, {"-", ""}, {"19", "5", "1", ""}, {"T", "t", ""}, {"14", "23", "9", "1"},
		{":", ""}, {"54", "60", "5", ""}, {":", ""}, {"23", "61", ""}, {"", ".5", ",5", ".", ".0000000000000000009", "\uff0e5"}, {"", "Z", "z", "+08", "-0530", "+08:30", "+24", "+1", "-05:", "+05:60", "Z\n", "+"}}
	for range 300_000 {
		var b strings.Builder
		for i, choices := range parts {
			if i >= 11 && r.IntN(2) == 0 {
				continue
			}
			// The first choices are the usual ones.
			if n := r.IntN(len(choices) * 2); n < len(choices) {
				b.WriteString(choices[n])
			} else {
				b.WriteString(choices[0])
			}
		}
		s := b.String()
		if _, err := parseDate(s); (err == nil) != re.MatchString(s) {
			t.Fatalf("%q: got error %v, want match %v", s, err, re.MatchString(s))
		}
	}
}

func TestDateFractions(t *testing.T) {
	hour := time.Date(2010, 2, 19, 14, 0, 0, 0, time.UTC)
	for s, want := range map[string]time.Duration{
		"2010-02-19T14:00:23.123456789123456789999Z": 23*time.Second + 123456789,
		"2010-02-19T14:00.5000000000000000009Z":      30 * time.Second,
		"2010-02-19T14:00,123456789012345678Z":       7407407340,
		"2010-02-19T14.123456789012345678Z":          444444440444,
	} {
		if got, err := parseDate(s); err != nil || got.Sub(hour) != want {
			t.Errorf("%s: got (%v, %v), want %v", s, got, err, hour.Add(want))
		}
	}
}

// TestDurationDigits compares parseSignedDuration with strconv near the limits.
func TestDurationDigits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 100_000 {
		whole := strconv.FormatUint(r.Uint64N(20_000_000_000), 10)
		if r.IntN(2) == 0 {
			whole = strings.Repeat("0", r.IntN(30)) + "9223372036"
		}
		frac := fmt.Sprintf("%010d", r.Uint64N(10_000_000_000))
		if r.IntN(2) == 0 {
			frac = fmt.Sprintf("85477580%02d", r.IntN(100))
		}
		sign := []string{"", "-"}[r.IntN(2)]
		n, err := strconv.ParseInt(sign+whole+frac[:9], 10, 64)
		ok := err == nil
		if ok && frac[9] >= '5' {
			step := int64(1)
			if sign == "-" {
				step = -1
			}
			// A number that wraps around changes sides.
			ok = (n+step > n) == (step > 0)
			n += step
		}
		got, gotErr := parseSignedDuration(sign + whole + "." + frac)
		if (gotErr == nil) != ok || ok && got != time.Duration(n) {
			t.Fatalf("%s%s.%s: got (%d, %v), want %d %v", sign, whole, frac, got, gotErr, n, ok)
		}
	}
}
