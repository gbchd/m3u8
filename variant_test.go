package m3u8

import (
	"strings"
	"testing"
	"time"
)

func TestVideoLayoutTime(t *testing.T) {
	parse := func(n int) time.Duration {
		data := []byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1,REQ-VIDEO-LAYOUT=\"CH-MONO" + strings.Repeat("/CH-MONO", n) + "\"\na\n")
		start := time.Now()
		if _, err := Parse(data); err == nil {
			t.Error("got no error")
		}
		return time.Since(start)
	}
	small, big := parse(1<<11), parse(1<<14)
	if big > time.Second && big > 24*small {
		t.Errorf("8 times the input took %v instead of %v", big, small)
	}
}
