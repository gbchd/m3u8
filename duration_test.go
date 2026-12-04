package m3u8

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func TestDurations(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
		out  string
	}{
		{"0", 0, "0"},
		{"-0.0", 0, "0"},
		{"10", 10 * time.Second, "10"},
		{"4.", 4 * time.Second, "4"},
		{".5", 500 * time.Millisecond, "0.5"},
		{"0.0000000004", 0, "0"},
		{"0.0000000005", 1, "0.000000001"},
		{"-0.0000000005", -1, "-0.000000001"},
		{"0.9999999999", time.Second, "1"},
		{"9223372036.854775807", math.MaxInt64, "9223372036.854775807"},
		{"-9223372036.854775808", math.MinInt64, "-9223372036.854775808"},
	}
	for _, tt := range tests {
		got, err := parseSignedDuration(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("%s: got (%d, %v), want %d", tt.in, got, err, tt.want)
		}
		if out := string(appendDuration(nil, got)); out != tt.out {
			t.Errorf("%s: written as %s, want %s", tt.in, out, tt.out)
		}
	}
	for _, s := range []string{"", ".", "-", "+1", "--1", "1.2.3", "1e3", "Inf", "0x1", "1_0", "9223372036.8547758075", "-9223372036.8547758085", "99999999999999999999"} {
		if d, err := parseSignedDuration(s); err == nil {
			t.Errorf("%q: got %d, want an error", s, d)
		}
	}
}

// TestWriteDurations compares the text with fmt.
func TestWriteDurations(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 100_000 {
		unit := []int64{1, 1e3, 1e6, 1e8, 1e9}[r.IntN(5)]
		d := time.Duration(r.Int64() / unit * unit >> r.IntN(60))
		want := strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%d.%09d", d/time.Second, d%time.Second), "0"), ".")
		if got := string(appendDuration(nil, d)); got != want {
			t.Fatalf("%d: got %s, want %s", d, got, want)
		}
		if got := string(appendDuration(nil, -d)); d != 0 && got != "-"+want {
			t.Fatalf("%d: got %s, want -%s", -d, got, want)
		}
	}
}
