package m3u8

import "testing"

func TestIntegers(t *testing.T) {
	if n, err := parseInteger("00000000000000000042"); n != 42 || err != nil {
		t.Errorf("got (%d, %v), want 42", n, err)
	}
	for _, s := range []string{"", "-1", "+1", "1_0", "0x1", "18446744073709551616", "000000000000000000042"} {
		if n, err := parseInteger(s); err == nil {
			t.Errorf("%q: got %d, want an error", s, n)
		}
	}
}
