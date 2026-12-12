package m3u8

import "strings"

// playlistKind says which kind of playlist a tag belongs to.
type playlistKind int

const (
	kindAny          playlistKind = iota // both kinds, or an unknown tag
	kindMedia                            // Sections 4.4.3 to 4.4.5
	kindMultivariant                     // Section 4.4.6
)

type tagInfo struct {
	kind    playlistKind
	segment bool // belongs to a segment (Section 4.4.4)
	once    uint // a bit of its own if it must not appear twice in a playlist, or 0
	bare    bool // has no value
	// may have no value; only for tags outside the spec, whose vendors differ
	mayBeBare bool
}

// findTag knows every tag of the spec, and the ad break tags outside it of
// cue.go. Any other line starting with #EXT is an unknown tag.
func findTag(name string) (info tagInfo, known bool) {
	switch name {
	case "EXTM3U":
		return tagInfo{once: 1 << 0, bare: true}, true
	case "EXT-X-VERSION":
		return tagInfo{once: 1 << 1}, true
	case "EXT-X-INDEPENDENT-SEGMENTS":
		return tagInfo{once: 1 << 2, bare: true}, true
	case "EXT-X-START":
		return tagInfo{once: 1 << 3}, true
	case "EXT-X-DEFINE":
		return tagInfo{}, true

	case "EXT-X-TARGETDURATION":
		return tagInfo{kind: kindMedia, once: 1 << 4}, true
	case "EXT-X-MEDIA-SEQUENCE":
		return tagInfo{kind: kindMedia, once: 1 << 5}, true
	case "EXT-X-DISCONTINUITY-SEQUENCE":
		return tagInfo{kind: kindMedia, once: 1 << 6}, true
	case "EXT-X-ENDLIST":
		return tagInfo{kind: kindMedia, once: 1 << 7, bare: true}, true
	case "EXT-X-PLAYLIST-TYPE":
		return tagInfo{kind: kindMedia, once: 1 << 8}, true
	case "EXT-X-I-FRAMES-ONLY":
		return tagInfo{kind: kindMedia, once: 1 << 9, bare: true}, true
	case "EXT-X-PART-INF":
		return tagInfo{kind: kindMedia, once: 1 << 10}, true
	case "EXT-X-SERVER-CONTROL":
		return tagInfo{kind: kindMedia, once: 1 << 11}, true
	case "EXT-X-SKIP":
		return tagInfo{kind: kindMedia, once: 1 << 12}, true
	case "EXT-X-DATERANGE":
		return tagInfo{kind: kindMedia}, true
	case "EXT-X-PRELOAD-HINT":
		return tagInfo{kind: kindMedia}, true
	case "EXT-X-RENDITION-REPORT":
		return tagInfo{kind: kindMedia}, true

	case "EXTINF":
		return tagInfo{kind: kindMedia, segment: true}, true
	case "EXT-X-BYTERANGE":
		return tagInfo{kind: kindMedia, segment: true}, true
	case "EXT-X-DISCONTINUITY":
		return tagInfo{kind: kindMedia, segment: true, bare: true}, true
	case "EXT-X-KEY":
		return tagInfo{kind: kindMedia, segment: true}, true
	case "EXT-X-MAP":
		return tagInfo{kind: kindMedia, segment: true}, true
	case "EXT-X-PROGRAM-DATE-TIME":
		return tagInfo{kind: kindMedia, segment: true}, true
	case "EXT-X-GAP":
		return tagInfo{kind: kindMedia, segment: true, bare: true}, true
	case "EXT-X-BITRATE":
		return tagInfo{kind: kindMedia, segment: true}, true
	case "EXT-X-PART":
		return tagInfo{kind: kindMedia, segment: true}, true

	// Outside the spec (see cue.go).
	case "EXT-X-CUE-IN":
		return tagInfo{kind: kindMedia, segment: true, bare: true}, true
	case "EXT-X-CUE-OUT", "EXT-X-CUE-OUT-CONT":
		return tagInfo{kind: kindMedia, segment: true, mayBeBare: true}, true
	case "EXT-OATCLS-SCTE35", "EXT-X-SCTE35", "EXT-X-SPLICEPOINT-SCTE35":
		return tagInfo{kind: kindMedia, segment: true}, true

	case "EXT-X-MEDIA":
		return tagInfo{kind: kindMultivariant}, true
	case "EXT-X-STREAM-INF":
		return tagInfo{kind: kindMultivariant}, true
	case "EXT-X-I-FRAME-STREAM-INF":
		return tagInfo{kind: kindMultivariant}, true
	case "EXT-X-SESSION-DATA":
		return tagInfo{kind: kindMultivariant}, true
	case "EXT-X-SESSION-KEY":
		return tagInfo{kind: kindMultivariant}, true
	case "EXT-X-CONTENT-STEERING":
		return tagInfo{kind: kindMultivariant, once: 1 << 13}, true
	}
	return tagInfo{}, false
}

// findKind returns the kind of the first tag that belongs to only one kind of
// playlist, and its name. It returns kindAny if there is none.
func findKind(data string) (kind playlistKind, first string) {
	for data != "" {
		var text string
		text, data = cutLine(data)
		if !strings.HasPrefix(text, "#EXT") {
			continue
		}
		name, _ := splitTag(text)
		if info, _ := findTag(name); info.kind != kindAny {
			return info.kind, name
		}
	}
	return kindAny, ""
}
