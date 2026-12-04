package m3u8

import "testing"

func TestSameResource(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"a.mp4", "./a.mp4", true},
		{"a.mp4", "b/../a.mp4", true},
		{"a.mp4", "%61.mp4", true},
		{"a.mp4", "a.mp4#t=1", true},
		{"a.mp4?b=1", "a.mp4?b=%31", true},
		{"a.mp4", "{$v}", true},
		// The same or not, depending on the URI of the playlist.
		{"a.mp4", "../a.mp4", true},
		{"a.mp4", "/p/a.mp4", true},
		{"a.mp4", "https://example.com/p/a.mp4", true},
		{"//example.com/a.mp4", "https://example.com/a.mp4", true},
		{"https://example.com/a.mp4", "HTTPS://EXAMPLE.com/b/../a.mp4", true},
		{"https://example.com", "https://example.com:443/", true},
		{"./", "../p/", true},
		{"?a=1", "p.m3u8?a=1", true},

		{"//example.com/a.mp4", "//example.com:8443/a.mp4", true},
		{"http://example.com:080/a.mp4", "http://example.com/a.mp4", true},
		{"100%.mp4", "./100%.mp4", true},
		{"100%.mp4", "100%25.mp4", true},
		{"http://[", "http://[/b", true}, // url.Parse refuses both

		{"a.mp4", "b.mp4", false},
		{"100%.mp4", "b.mp4", false},
		{"%%%4.mp4", "b.mp4", false},
		{"https://example.com:8001/a.mp4", "https://example.com:8002/a.mp4", false},
		{"https://example.com/a.mp4", "https://example.com:8443/a.mp4", false},
		{"a.mp4", "../b.mp4", false},
		{"a/x.mp4", "b/x.mp4", false},
		{"a.mp4", "https://example.com/b.mp4", false},
		{"a.mp4", "a.mp4?b=1", false},
		{"//example.com/a/x.mp4", "https://example.com/b/x.mp4", false},
		{"/a/x.mp4", "https://example.com/b/x.mp4", false},
		{"a:1", "a:2", false},
		{"a.mp4?b=1", "/a.mp4?b=2", false},
		{"http://example.com/a.mp4", "https://example.com/a.mp4", false},
		{"https://example.com/a.mp4", "https://example.org/a.mp4", false},
		{"http://example.com", "http://example.com/b", false},
	}
	for _, tt := range tests {
		if got := sameResource(tt.a, tt.b); got != tt.want {
			t.Errorf("%s and %s: got %v, want %v", tt.a, tt.b, got, tt.want)
		}
		if got := sameResource(tt.b, tt.a); got != tt.want {
			t.Errorf("%s and %s: got %v, want %v", tt.b, tt.a, got, tt.want)
		}
	}
}
