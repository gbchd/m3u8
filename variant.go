package m3u8

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Variant is EXT-X-STREAM-INF and its URI line.
type Variant struct {
	StreamInfo
	FrameRate        float64
	Audio            string
	Subtitles        string
	ClosedCaptions   string
	NoClosedCaptions bool // CLOSED-CAPTIONS=NONE
}

// IFrameVariant is EXT-X-I-FRAME-STREAM-INF.
type IFrameVariant struct{ StreamInfo }

// StreamInfo holds the attributes Variant and IFrameVariant share.
type StreamInfo struct {
	URI                string
	Bandwidth          uint64
	AverageBandwidth   uint64
	Score              float64
	Codecs             []string
	SupplementalCodecs []string
	Resolution         Resolution
	HDCPLevel          HDCPLevel
	AllowedCPC         []string
	VideoRange         VideoRange
	ReqVideoLayout     []string
	StableVariantID    string
	Video              string
	PathwayID          string
}

// HDCPLevel is the HDCP-LEVEL of a StreamInfo.
type HDCPLevel string

// The HDCP levels of the spec.
const (
	HDCPLevelNone  HDCPLevel = "NONE"
	HDCPLevelType0 HDCPLevel = "TYPE-0"
	HDCPLevelType1 HDCPLevel = "TYPE-1"
)

// VideoRange is the VIDEO-RANGE of a StreamInfo. It can have a value that is not
// one of the constants.
type VideoRange string

// The video ranges of the spec.
const (
	VideoRangeSDR VideoRange = "SDR"
	VideoRangeHLG VideoRange = "HLG"
	VideoRangePQ  VideoRange = "PQ"
)

var (
	hdcpLevels   = []HDCPLevel{HDCPLevelNone, HDCPLevelType0, HDCPLevelType1}
	videoLayouts = []string{"CH-STEREO", "CH-MONO", "PROJ-RECT", "PROJ-EQUI", "PROJ-HEQU", "PROJ-PRIM"}
)

// isAllowedCPC applies Section 4.4.6.2. It is used with matches, so \x00 stands
// for a variable, which can hold any part of the entry, with the colon too.
func isAllowedCPC(s string) bool {
	isList := func(list string) bool {
		for label := range strings.SplitSeq(list, "/") {
			if label == "" || !allBytes(label, isLabelByte) {
				return false
			}
		}
		return true
	}
	// No list has a colon or \x00, so the last one ends the KEYFORMAT.
	if format, list, ok := cutLast(s, ':'); ok && format != "" && strings.IndexByte(format, '\n') < 0 && isList(list) {
		return true
	}
	format, list, ok := cutLast(s, 0)
	// The variable can hold the start of the first label.
	return ok && strings.IndexByte(format, '\n') < 0 && isList("A"+list)
}

// cutLast cuts s around the last c.
func cutLast(s string, c byte) (before, after string, found bool) {
	i := strings.LastIndexByte(s, c)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+1:], true
}

// isSupplementalCodec refuses empty parts.
func isSupplementalCodec(s string) bool {
	return s[0] != '/' && s[len(s)-1] != '/' && !strings.Contains(s, "//")
}

func parseVariant(a *attributeReader) (Variant, error) {
	v := Variant{
		StreamInfo: readStreamInfo(a),
		FrameRate:  a.float("FRAME-RATE"),
		Audio:      a.quoted("AUDIO"),
		Subtitles:  a.quoted("SUBTITLES"),
	}
	if attr := a.find("CLOSED-CAPTIONS"); attr != nil && attr.Quoted {
		v.ClosedCaptions = a.quoted("CLOSED-CAPTIONS")
	} else {
		v.NoClosedCaptions = a.enum("CLOSED-CAPTIONS", "NONE") == "NONE"
	}
	if err := a.finish(); err != nil {
		return Variant{}, err
	}
	return v, v.check()
}

func parseIFrameVariant(a *attributeReader) (IFrameVariant, error) {
	a.require("URI")
	v := IFrameVariant{readStreamInfo(a)}
	v.URI = a.quoted("URI")
	if err := a.finish(); err != nil {
		return IFrameVariant{}, err
	}
	return v, v.check()
}

// readStreamInfo reads every field but URI.
func readStreamInfo(a *attributeReader) StreamInfo {
	a.require("BANDWIDTH")
	s := StreamInfo{
		Bandwidth:          a.integer("BANDWIDTH"),
		AverageBandwidth:   a.integer("AVERAGE-BANDWIDTH"),
		Score:              a.float("SCORE"),
		Codecs:             a.entries("CODECS"),
		SupplementalCodecs: a.entries("SUPPLEMENTAL-CODECS"),
		Resolution:         a.resolution("RESOLUTION"),
		HDCPLevel:          a.enum("HDCP-LEVEL", hdcpLevels...),
		AllowedCPC:         a.entries("ALLOWED-CPC"),
		ReqVideoLayout:     a.entries("REQ-VIDEO-LAYOUT"),
		StableVariantID:    a.quoted("STABLE-VARIANT-ID"),
		Video:              a.quoted("VIDEO"),
		PathwayID:          a.quoted("PATHWAY-ID"),
	}
	// An unknown VIDEO-RANGE is kept: Section 4.4.6.2 says not to select the
	// variant, which replaces the rule to ignore the tag (Section 6.3.1).
	videoRange, _ := a.lookup("VIDEO-RANGE", false)
	s.VideoRange = VideoRange(videoRange)
	if a.has("SCORE") && s.Score == 0 {
		a.fail("SCORE", errors.New("value is not positive"))
	}
	for _, entry := range s.ReqVideoLayout {
		if err := checkVideoLayout(entry); errors.Is(err, errIgnoreTag) {
			a.ignore = true
		} else {
			a.fail("REQ-VIDEO-LAYOUT", err)
		}
	}
	return s
}

// checkVideoLayout checks one entry of REQ-VIDEO-LAYOUT. It returns
// errIgnoreTag if a specifier is unknown.
func checkVideoLayout(entry string) error {
	// The error is built once, because the entry can be long.
	problem := ""
	kinds := map[string]bool{}
	for s := range strings.SplitSeq(entry, "/") {
		kind, _, _ := strings.Cut(s, "-")
		switch {
		case hasVariable(s):
			continue
		case s == "":
			problem = "has an empty specifier"
		case !slices.Contains(videoLayouts, s):
			return errIgnoreTag
		case kinds[kind]:
			problem = "sets " + kind + " twice"
		}
		kinds[kind] = true
	}
	if problem != "" {
		return fmt.Errorf("entry %q %s", entry, problem)
	}
	return nil
}

// check applies Section 4.4.6.2.
func (s *StreamInfo) check() error {
	if len(s.SupplementalCodecs) > 0 && len(s.Codecs) == 0 {
		return errors.New("SUPPLEMENTAL-CODECS needs CODECS")
	}
	if err := checkPattern("STABLE-VARIANT-ID", isStableID, s.StableVariantID); err != nil {
		return err
	}
	for _, codec := range s.SupplementalCodecs {
		if err := checkPattern("SUPPLEMENTAL-CODECS", isSupplementalCodec, codec); err != nil {
			return err
		}
	}
	for _, entry := range s.AllowedCPC {
		if err := checkPattern("ALLOWED-CPC", isAllowedCPC, entry); err != nil {
			return err
		}
	}
	return nil
}

func (v *Variant) minSize() int {
	return len("#EXT-X-STREAM-INF:BANDWIDTH=1\n\n") + v.StreamInfo.minSize() + attributeSize("AUDIO", v.Audio) +
		attributeSize("SUBTITLES", v.Subtitles) + attributeSize("CLOSED-CAPTIONS", v.ClosedCaptions)
}

func (v *IFrameVariant) minSize() int {
	return len("#EXT-X-I-FRAME-STREAM-INF:BANDWIDTH=1,URI=\"\"\n") + v.StreamInfo.minSize()
}

// minSize leaves out a few of the attributes that are numbers.
func (s *StreamInfo) minSize() int {
	n := len(s.URI) + entriesSize("CODECS", s.Codecs) + entriesSize("SUPPLEMENTAL-CODECS", s.SupplementalCodecs) +
		attributeSize("HDCP-LEVEL", string(s.HDCPLevel)) + entriesSize("ALLOWED-CPC", s.AllowedCPC) +
		attributeSize("VIDEO-RANGE", string(s.VideoRange)) + entriesSize("REQ-VIDEO-LAYOUT", s.ReqVideoLayout) +
		attributeSize("STABLE-VARIANT-ID", s.StableVariantID) + attributeSize("VIDEO", s.Video) + attributeSize("PATHWAY-ID", s.PathwayID)
	if s.AverageBandwidth != 0 {
		n += len(",AVERAGE-BANDWIDTH=1")
	}
	if s.Resolution != (Resolution{}) {
		n += len(",RESOLUTION=1x1")
	}
	return n
}

func (w *writer) variant(v *Variant) {
	if v.NoClosedCaptions && v.ClosedCaptions != "" {
		w.fail(errors.New("variant has both ClosedCaptions and NoClosedCaptions"))
	}
	a := w.attributes("EXT-X-STREAM-INF")
	writeStreamInfo(&a, &v.StreamInfo)
	a.float("FRAME-RATE", v.FrameRate)
	a.quoted("AUDIO", v.Audio)
	a.quoted("SUBTITLES", v.Subtitles)
	if v.NoClosedCaptions {
		a.add("CLOSED-CAPTIONS", "NONE")
	} else {
		a.quoted("CLOSED-CAPTIONS", v.ClosedCaptions)
	}
	a.finish()
	w.uri(v.URI)
}

func (w *writer) iFrameVariant(v *IFrameVariant) {
	a := w.attributes("EXT-X-I-FRAME-STREAM-INF")
	writeStreamInfo(&a, &v.StreamInfo)
	a.requiredQuoted("URI", v.URI)
	a.finish()
}

// writeStreamInfo adds every field but URI.
func writeStreamInfo(a *attributeWriter, s *StreamInfo) {
	a.w.fail(s.check())
	for _, entry := range s.ReqVideoLayout {
		if err := checkVideoLayout(entry); errors.Is(err, errIgnoreTag) {
			a.w.fail(fmt.Errorf("invalid video layout %q", entry))
		} else if err != nil {
			a.w.fail(fmt.Errorf("REQ-VIDEO-LAYOUT: %w", err))
		}
	}
	a.requiredInteger("BANDWIDTH", s.Bandwidth)
	a.integer("AVERAGE-BANDWIDTH", s.AverageBandwidth)
	a.float("SCORE", s.Score)
	a.entries("CODECS", s.Codecs)
	a.entries("SUPPLEMENTAL-CODECS", s.SupplementalCodecs)
	a.resolution("RESOLUTION", s.Resolution)
	a.enum("HDCP-LEVEL", s.HDCPLevel, hdcpLevels...)
	a.entries("ALLOWED-CPC", s.AllowedCPC)
	if s.VideoRange != "" {
		if strings.ContainsAny(string(s.VideoRange), "\", \t") {
			a.w.fail(fmt.Errorf("invalid video range %q", string(s.VideoRange)))
		}
		a.add("VIDEO-RANGE", string(s.VideoRange))
	}
	a.entries("REQ-VIDEO-LAYOUT", s.ReqVideoLayout)
	a.quoted("STABLE-VARIANT-ID", s.StableVariantID)
	a.quoted("VIDEO", s.Video)
	a.quoted("PATHWAY-ID", s.PathwayID)
}
