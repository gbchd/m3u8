// Package m3u8 parses HLS playlists into Go structs and writes those structs
// back to playlist text. Validate lists the rules that a playlist breaks.
//
// HLS playlists are defined by draft-pantos-hls-rfc8216bis, the second edition
// of RFC 8216. Comments that name a section mean that document. Parse also
// reads the SCTE-35 ad break tags that packagers write outside it, such as
// EXT-X-CUE-OUT (see CueOut); every other tag it does not know is kept as
// written in UnknownTags.
//
// Unless a comment says otherwise, a zero value means that the tag or
// attribute is absent. A required number or duration is always written, even
// if it is zero. Strings keep variable references such as {$name} as written.
package m3u8
