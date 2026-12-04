package m3u8

import (
	"cmp"
	"fmt"
	"iter"
	"math"
	"slices"
	"strings"
	"time"
)

// RuleError says which rule of the spec a playlist breaks. Section is a section
// or an appendix, such as 4.4.3.1 or D.2.
type RuleError struct {
	Section string
	Err     error
}

func (e *RuleError) Error() string { return fmt.Sprintf("m3u8: section %s: %v", e.Section, e.Err) }
func (e *RuleError) Unwrap() error { return e.Err }

// Validate lists the MUST, MUST NOT, REQUIRED and SHALL rules that the playlist
// breaks and that Parse does not check. Each error is a *RuleError. Values that
// use a variable are not known, so they break no rule.
//
// MarshalText makes the checks of Parse. [Playlist] says what Validate leaves out.
func (m *MediaPlaylist) Validate() []error {
	if m == nil {
		return nil
	}
	var v validator
	v.mediaVersion(m)
	v.mediaURIs(m)
	v.targetDuration(m)
	v.iFrames(m)
	v.partInf(m)
	v.serverControl(m)
	v.mapKeys(m)
	v.parts(m)
	v.partSums(m)
	v.dateRanges(m)
	v.preloadHints(m)
	v.renditionReports(m)
	v.dates(m)
	v.endList(m)
	v.deltaUpdate(m)
	return v.errs
}

// Validate lists the MUST, MUST NOT, REQUIRED and SHALL rules that the playlist
// breaks and that Parse does not check. Each error is a *RuleError. Values that
// use a variable are not known, so they break no rule.
//
// MarshalText makes the checks of Parse. [Playlist] says what Validate leaves out.
func (m *MultivariantPlaylist) Validate() []error {
	if m == nil {
		return nil
	}
	var v validator
	v.multivariantVersion(m)
	v.multivariantWhitespace(m)
	v.renditionGroups(m)
	for i := range m.Variants {
		v.supplementalCodecs(at("Variants", i), &m.Variants[i].StreamInfo)
	}
	for i := range m.IFrameVariants {
		v.supplementalCodecs(at("IFrameVariants", i), &m.IFrameVariants[i].StreamInfo)
	}
	v.groupReferences(m)
	v.noClosedCaptions(m)
	v.sessionData(m)
	v.sessionKeys(m)
	v.contentSteering(m)
	return v.errs
}

// validator collects errors. Each method checks one section.
//
// A message never repeats a value of another tag: one long value could then be
// in every error.
type validator struct{ errs []error }

func (v *validator) report(section, format string, args ...any) {
	v.errs = append(v.errs, &RuleError{section, fmt.Errorf(format, args...)})
}

// allSegments returns Segments and then Pending, if it is set.
func (m *MediaPlaylist) allSegments() iter.Seq2[int, *Segment] {
	return func(yield func(int, *Segment) bool) {
		for i := range m.Segments {
			if !yield(i, &m.Segments[i]) {
				return
			}
		}
		if m.Pending != nil {
			yield(len(m.Segments), m.Pending)
		}
	}
}

// segmentName names the segment that allSegments returns with i.
func (m *MediaPlaylist) segmentName(i int) string {
	if i == len(m.Segments) {
		return "Pending"
	}
	return fmt.Sprintf("Segments[%d]", i)
}

// firstSegment returns the name of the first segment that matches, or "".
func (m *MediaPlaylist) firstSegment(match func(*Segment) bool) string {
	for i, s := range m.allSegments() {
		if match(s) {
			return m.segmentName(i)
		}
	}
	return ""
}

// skipsSegments reports whether segments and their tags are missing.
func (m *MediaPlaylist) skipsSegments() bool { return m.Skip != nil && m.Skip.SkippedSegments > 0 }

// skipsDateRanges reports whether date ranges can be missing (Section 4.4.5.2).
func (m *MediaPlaylist) skipsDateRanges() bool {
	return m.Skip != nil && m.Skip.RecentlyRemovedDateRanges != nil
}

// allKeys returns the keys of s in the order of the text.
func (s *Segment) allKeys() iter.Seq[*Key] {
	return func(yield func(*Key) bool) {
		if s.Map != nil {
			for i := range s.KeysBeforeMap {
				if !yield(&s.KeysBeforeMap[i]) {
					return
				}
			}
		}
		for i := range s.Keys {
			if !yield(&s.Keys[i]) {
				return
			}
		}
	}
}

func (s *Segment) hasKey(match func(*Key) bool) bool {
	for k := range s.allKeys() {
		if match(k) {
			return true
		}
	}
	return false
}

// versionRules checks Section 8 and keeps the highest version that it asks for.
type versionRules struct {
	*validator
	version, minimum int
}

// need reports a feature that needs a higher version. If where is empty, the
// playlist does not use the feature.
func (r *versionRules) need(version int, where, feature string) {
	r.needIn("8", version, where, feature)
}

// needIn is need for a rule of another section.
func (r *versionRules) needIn(section string, version int, where, feature string) {
	if where == "" || r.version >= version {
		return
	}
	r.minimum = max(r.minimum, version)
	r.report(section, "%s: %s needs EXT-X-VERSION %d or higher", where, feature, version)
}

// finish applies Section 4.4.1.2.
func (r *versionRules) finish() {
	switch {
	case r.minimum == 0:
	case r.version == 0:
		r.report("4.4.1.2", "EXT-X-VERSION is missing, the playlist needs %d", r.minimum)
	default:
		r.report("4.4.1.2", "EXT-X-VERSION is %d, the playlist needs %d", r.version, r.minimum)
	}
}

// defines checks the variables. A reference without a definition cannot be read
// or written.
func (r *versionRules) defines(defines []Define) {
	if len(defines) > 0 {
		r.need(8, "Defines[0]", "EXT-X-DEFINE")
	}
	if i := slices.IndexFunc(defines, func(d Define) bool { return d.QueryParam != "" }); i >= 0 {
		r.need(11, fmt.Sprintf("Defines[%d]", i), "QUERYPARAM")
	}
}

// mediaVersion names the first segment that uses each feature.
func (v *validator) mediaVersion(m *MediaPlaylist) {
	r := versionRules{validator: v, version: m.Version}
	firstKey := func(match func(*Key) bool) string {
		return m.firstSegment(func(s *Segment) bool { return s.hasKey(match) })
	}
	r.need(2, firstKey(func(k *Key) bool { return k.IV != "" }), "IV")
	if i := slices.IndexFunc(m.Segments, func(s Segment) bool { return s.Duration%time.Second != 0 }); i >= 0 {
		r.need(3, m.segmentName(i), "EXTINF with a fraction")
	}
	r.need(4, m.firstSegment(func(s *Segment) bool { return s.ByteRange != nil }), "EXT-X-BYTERANGE")
	r.need(5, firstKey(func(k *Key) bool { return k.Method == KeyMethodSampleAES }), "METHOD=SAMPLE-AES")
	r.need(5, firstKey(func(k *Key) bool { return k.KeyFormat != "" }), "KEYFORMAT")
	r.need(5, firstKey(func(k *Key) bool { return k.KeyFormatVersions != "" }), "KEYFORMATVERSIONS")
	firstMap := m.firstSegment(func(s *Segment) bool { return s.Map != nil })
	if m.IFramesOnly {
		r.need(4, "IFramesOnly", "EXT-X-I-FRAMES-ONLY")
		r.need(5, firstMap, "EXT-X-MAP")
	} else {
		r.need(6, firstMap, "EXT-X-MAP without EXT-X-I-FRAMES-ONLY")
	}
	r.defines(m.Defines)
	if m.Skip != nil {
		r.need(9, "Skip", "EXT-X-SKIP")
	}
	if m.skipsDateRanges() {
		r.need(10, "Skip", "EXT-X-SKIP of date ranges")
	}
	r.finish()
}

func (v *validator) multivariantVersion(m *MultivariantPlaylist) {
	r := versionRules{validator: v, version: m.Version}
	first := func(match func(*Rendition) bool) string {
		for i := range m.Renditions {
			if match(&m.Renditions[i]) {
				return fmt.Sprintf("Renditions[%d]", i)
			}
		}
		return ""
	}
	r.need(7, first(func(t *Rendition) bool {
		return strings.HasPrefix(t.InstreamID, "SERVICE") && !hasVariable(t.InstreamID)
	}), "INSTREAM-ID with SERVICE")
	r.defines(m.Defines)
	for i := range m.Variants {
		if len(m.Variants[i].ReqVideoLayout) > 0 {
			r.need(12, fmt.Sprintf("Variants[%d]", i), "REQ-VIDEO-LAYOUT")
			break
		}
	}
	for i := range m.IFrameVariants {
		if len(m.IFrameVariants[i].ReqVideoLayout) > 0 {
			r.need(12, fmt.Sprintf("IFrameVariants[%d]", i), "REQ-VIDEO-LAYOUT")
			break
		}
	}
	r.need(13, first(func(t *Rendition) bool {
		return t.InstreamID != "" && t.Type != MediaTypeClosedCaptions
	}), "INSTREAM-ID of a type other than CLOSED-CAPTIONS")
	// Section 8 names only EXT-X-KEY, but Section 4.4.6.5 takes over the attributes
	// of Section 4.4.4.4, which asks for these versions too.
	firstKey := func(match func(Key) bool) string {
		if i := slices.IndexFunc(m.SessionKeys, match); i >= 0 {
			return fmt.Sprintf("SessionKeys[%d]", i)
		}
		return ""
	}
	r.needIn("4.4.4.4", 2, firstKey(func(k Key) bool { return k.IV != "" }), "IV")
	r.needIn("4.4.4.4", 5, firstKey(func(k Key) bool { return k.KeyFormat != "" }), "KEYFORMAT")
	r.needIn("4.4.4.4", 5, firstKey(func(k Key) bool { return k.KeyFormatVersions != "" }), "KEYFORMATVERSIONS")
	r.finish()
}

// at names an entry of a list. It returns a function so that the name is made only
// for an error.
func at(list string, i int) func() string {
	return func() string { return fmt.Sprintf("%s[%d]", list, i) }
}

// whitespace applies Section 4.1 to values whose format has no whitespace, such as a
// URI, although a quoted-string can hold it. It reports only the first value, because
// a list can have very many.
func (v *validator) whitespace(where func() string, name string, values ...string) {
	for _, value := range values {
		if strings.ContainsAny(value, " \t") && !hasVariable(value) {
			v.report("4.1", "%s: %s %q contains whitespace", where(), name, value)
			return
		}
	}
}

func (v *validator) mediaURIs(m *MediaPlaylist) {
	for i, s := range m.allSegments() {
		where := func() string { return m.segmentName(i) }
		for k := range s.allKeys() {
			v.whitespace(where, "key URI", k.URI)
		}
		if s.Map != nil {
			v.whitespace(where, "map URI", s.Map.URI)
		}
		for j := range s.Parts {
			v.whitespace(func() string { return fmt.Sprintf("%s.Parts[%d]", where(), j) }, "URI", s.Parts[j].URI)
		}
	}
	for i := range m.PreloadHints {
		v.whitespace(at("PreloadHints", i), "URI", m.PreloadHints[i].URI)
	}
	for i := range m.RenditionReports {
		v.whitespace(at("RenditionReports", i), "URI", m.RenditionReports[i].URI)
	}
}

func (v *validator) multivariantWhitespace(m *MultivariantPlaylist) {
	for i := range m.Renditions {
		r, where := &m.Renditions[i], at("Renditions", i)
		v.whitespace(where, "URI", r.URI)
		v.whitespace(where, "LANGUAGE", r.Language)
		v.whitespace(where, "ASSOC-LANGUAGE", r.AssocLanguage)
		// [MCT], which Section 4.4.6.1 names, allows no whitespace in a tag.
		v.whitespace(where, "CHARACTERISTICS", r.Characteristics...)
	}
	codecs := func(where func() string, s *StreamInfo) {
		v.whitespace(where, "CODECS", s.Codecs...)
		v.whitespace(where, "SUPPLEMENTAL-CODECS", s.SupplementalCodecs...)
	}
	for i := range m.Variants {
		codecs(at("Variants", i), &m.Variants[i].StreamInfo)
	}
	for i := range m.IFrameVariants {
		where := at("IFrameVariants", i)
		codecs(where, &m.IFrameVariants[i].StreamInfo)
		v.whitespace(where, "URI", m.IFrameVariants[i].URI)
	}
	for i := range m.SessionData {
		where := at("SessionData", i)
		v.whitespace(where, "URI", m.SessionData[i].URI)
		v.whitespace(where, "LANGUAGE", m.SessionData[i].Language)
	}
	for i := range m.SessionKeys {
		v.whitespace(at("SessionKeys", i), "URI", m.SessionKeys[i].URI)
	}
	if m.ContentSteering != nil {
		v.whitespace(func() string { return "ContentSteering" }, "SERVER-URI", m.ContentSteering.ServerURI)
	}
}

// targetDuration applies Section 4.4.3.1. Half a second is rounded up.
func (v *validator) targetDuration(m *MediaPlaylist) {
	if m.TargetDuration <= 0 {
		return
	}
	for i := range m.Segments {
		if m.Segments[i].Duration-m.TargetDuration >= time.Second/2 {
			v.report("4.4.3.1", "%s: rounded EXTINF is above EXT-X-TARGETDURATION", m.segmentName(i))
		}
	}
	// The parts of Pending are of one segment, which can only get longer (Section
	// 6.2.1). The sum of their durations can be rounded up.
	if m.Pending != nil && m.Pending.partSum()-m.TargetDuration > time.Second/2 {
		v.report("6.2.1", "Pending: parts are longer than EXT-X-TARGETDURATION")
	}
}

// iFrames checks that a byte range does not overlap its Media Initialization
// Section (Section 4.4.3.6). Without a BYTERANGE, the size of that section is not
// known.
func (v *validator) iFrames(m *MediaPlaylist) {
	if !m.IFramesOnly {
		return
	}
	var initMap *Map
	var next uint64 // where the last byte range ended
	known := false  // next
	for i := range m.Segments {
		s := &m.Segments[i]
		if s.Map != nil {
			initMap = s.Map
		}
		r := s.ByteRange
		if r == nil || r.Text != "" {
			known = false
			continue
		}
		if r.Offset != nil {
			next, known = *r.Offset, true
		}
		start := next
		next = endOf(start, r.Length)
		if !known || initMap == nil || initMap.URI != s.URI || hasVariable(s.URI) {
			continue
		}
		b := initMap.ByteRange
		if b == nil || b.Text != "" || b.Offset == nil {
			continue
		}
		if max(start, *b.Offset) < min(next, endOf(*b.Offset, b.Length)) {
			v.report("4.4.3.6", "%s: byte range of an I-frame overlaps EXT-X-MAP", m.segmentName(i))
		}
	}
}

// endOf returns where a byte range ends, without wrapping.
func endOf(start, length uint64) uint64 {
	if end := start + length; end >= start {
		return end
	}
	return math.MaxUint64
}

func (v *validator) partInf(m *MediaPlaylist) {
	if m.PartTarget != nil {
		return
	}
	if where := m.firstSegment(func(s *Segment) bool { return len(s.Parts) > 0 }); where != "" {
		v.report("4.4.3.7", "%s: EXT-X-PART needs EXT-X-PART-INF", where)
	}
}

func (v *validator) serverControl(m *MediaPlaylist) {
	var s ServerControl
	if m.ServerControl != nil {
		s = *m.ServerControl
	}
	// The divisions round down, which changes no result and cannot overflow.
	if s.CanSkipUntil != nil && *s.CanSkipUntil/6 < m.TargetDuration {
		v.report("4.4.3.8", "CAN-SKIP-UNTIL is below six times EXT-X-TARGETDURATION")
	}
	if s.HoldBack != nil && *s.HoldBack/3 < m.TargetDuration {
		v.report("4.4.3.8", "HOLD-BACK is below three times EXT-X-TARGETDURATION")
	}
	if m.PartTarget == nil {
		return
	}
	if s.PartHoldBack == nil {
		v.report("4.4.3.8", "EXT-X-PART-INF needs PART-HOLD-BACK in EXT-X-SERVER-CONTROL")
	} else if *s.PartHoldBack/2 < *m.PartTarget {
		v.report("4.4.3.8", "PART-HOLD-BACK is below twice PART-TARGET")
	}
}

// mapKeys applies Section 4.4.4.5. The keys that were skipped are not known.
func (v *validator) mapKeys(m *MediaPlaylist) {
	noIV := map[string]bool{} // for each KEYFORMAT in force: AES-128 without IV
	count := 0                // of the true values
	variable := false         // a KEYFORMAT in force uses one
	apply := func(k *Key) {
		format := cmp.Or(k.KeyFormat, "identity")
		// A key ends those with the same KEYFORMAT, and NONE ends all (Section
		// 4.4.4.4). With a variable, it can be any KEYFORMAT.
		if k.Method == KeyMethodNone || variable || hasVariable(format) {
			noIV, count, variable = map[string]bool{}, 0, false
		}
		if k.Method == KeyMethodNone {
			return
		}
		variable = hasVariable(format)
		if noIV[format] {
			count--
		}
		noIV[format] = k.Method == KeyMethodAES128 && k.IV == ""
		if noIV[format] {
			count++
		}
	}
	for i, s := range m.allSegments() {
		if s.Map != nil {
			for j := range s.KeysBeforeMap {
				apply(&s.KeysBeforeMap[j])
			}
			if count > 0 {
				v.report("4.4.4.5", "%s: EXT-X-MAP is encrypted with AES-128, so its EXT-X-KEY needs an IV", m.segmentName(i))
			}
		}
		for j := range s.Keys {
			apply(&s.Keys[j])
		}
	}
}

// parts applies Sections 4.4.4.9 and 6.2.1.
func (v *validator) parts(m *MediaPlaylist) {
	for i, s := range m.allSegments() {
		for j := range s.Parts {
			p := &s.Parts[j]
			if s.Gap && !p.Gap {
				v.report("6.2.1", "%s.Parts[%d]: part of a gap segment needs GAP=YES", m.segmentName(i), j)
			}
			if m.PartTarget == nil {
				continue
			}
			target := *m.PartTarget
			if p.Duration > target {
				v.report("4.4.4.9", "%s.Parts[%d]: DURATION is above PART-TARGET", m.segmentName(i), j)
			}
			// The last part of Pending can be the final one.
			final := j == len(s.Parts)-1 || s.Parts[j+1].Gap
			least := target/20*17 + (target%20*17+19)/20 // 85 %, rounded up
			if p.Duration < least && !final && !p.Independent && !p.Gap {
				v.report("4.4.4.9", "%s.Parts[%d]: DURATION is below 85 %% of PART-TARGET", m.segmentName(i), j)
			}
		}
	}
}

// partSums checks that the parts of a segment are as long as the segment (Section
// 3.2). Half a second is allowed, because EXTINF can be rounded to a whole second.
// Parts are removed in order (Section 6.2.2), so only the first segment that has
// parts can have lost some. A gap segment has no samples to compare (Section
// 4.4.4.7).
func (v *validator) partSums(m *MediaPlaylist) {
	seen := false
	for i := range m.Segments {
		s := &m.Segments[i]
		if len(s.Parts) == 0 {
			continue
		}
		if s.Gap {
			seen = true
			continue
		}
		sum := s.partSum()
		if sum-s.Duration > time.Second/2 {
			v.report("3.2", "%s: parts are longer than EXTINF", m.segmentName(i))
		} else if seen && s.Duration-sum > time.Second/2 {
			v.report("3.2", "%s: parts are shorter than EXTINF", m.segmentName(i))
		}
		seen = true
	}
}

// partSum returns the length of all parts together.
func (s *Segment) partSum() time.Duration {
	sum := time.Duration(0)
	for i := range s.Parts {
		sum += min(max(s.Parts[i].Duration, 0), math.MaxInt64-sum) // does not wrap
	}
	return sum
}

// rangeAttribute is an attribute of a Date Range. Value is empty if it uses a
// variable.
type rangeAttribute struct {
	Attribute
	tag int // the last tag that has it, or the first tag of the range if that has it
}

// mergedRange is a Date Range, which can have several tags (Section 4.4.5.1).
type mergedRange struct {
	index      int // of the first tag
	tags       int // how many
	attributes map[string]rangeAttribute
	start, end time.Time
	duration   *time.Duration
}

func (r *mergedRange) has(name string) bool {
	_, ok := r.attributes[name]
	return ok
}

// tagHas reports whether tag i, the last one that was merged, or the first tag has
// the attribute. A tag can leave out what the first one has (Section 4.4.5.1).
func (r *mergedRange) tagHas(i int, name string) bool {
	x, ok := r.attributes[name]
	return ok && (x.tag == r.index || x.tag == i)
}

// tagAttributes returns the attributes of d except ID.
func (d *DateRange) tagAttributes() []Attribute {
	list := make([]Attribute, 0, 8+len(d.Extensions))
	add := func(name, value string) {
		if value != "" {
			list = append(list, Attribute{Name: name, Value: value})
		}
	}
	addDate := func(name string, date time.Time, text string) {
		if text == "" && !date.IsZero() {
			text = date.UTC().Format(time.RFC3339Nano)
		}
		add(name, text)
	}
	addDuration := func(name string, d *time.Duration) {
		if d != nil {
			add(name, d.String())
		}
	}
	add("CLASS", d.Class)
	addDate("START-DATE", d.StartDate, d.StartDateText)
	cues := make([]string, len(d.Cue))
	for i, c := range d.Cue {
		cues[i] = string(c)
	}
	add("CUE", strings.Join(cues, ","))
	addDate("END-DATE", d.EndDate, d.EndDateText)
	addDuration("DURATION", d.Duration)
	addDuration("PLANNED-DURATION", d.PlannedDuration)
	if d.EndOnNext {
		add("END-ON-NEXT", "YES")
	}
	add("SCTE35-CMD", d.SCTE35Cmd)
	add("SCTE35-OUT", d.SCTE35Out)
	add("SCTE35-IN", d.SCTE35In)
	return append(list, d.Extensions...)
}

// dateRanges applies Section 4.4.5.1 and the appendixes about classes.
func (v *validator) dateRanges(m *MediaPlaylist) {
	if len(m.DateRanges) == 0 {
		return
	}
	if !m.skipsSegments() && m.firstSegment(func(s *Segment) bool { return !s.ProgramDateTime.IsZero() }) == "" {
		v.report("4.4.5.1", "EXT-X-DATERANGE needs an EXT-X-PROGRAM-DATE-TIME")
	}
	// An ID that uses a variable can be that of any other tag, so what a range
	// does not have can be in such a tag. What a tag needs can only be in the tags
	// before it.
	known := !m.skipsDateRanges()
	complete := !m.skipsDateRanges() && !slices.ContainsFunc(m.DateRanges, func(d DateRange) bool { return hasVariable(d.ID) })
	merged := make([]*mergedRange, len(m.DateRanges)) // for each tag
	var ranges []*mergedRange
	byID := map[string]*mergedRange{}
	for i := range m.DateRanges {
		d := &m.DateRanges[i]
		r := byID[d.ID]
		if r == nil || d.ID == "" || hasVariable(d.ID) {
			r = &mergedRange{index: i, attributes: map[string]rangeAttribute{}}
			byID[d.ID] = r
			ranges = append(ranges, r)
		}
		merged[i] = r
		v.mergeTag(r, d, i)
		if known = known && !hasVariable(d.ID); known {
			v.requiredAttributes(r, &m.DateRanges[r.index], d, i)
		}
	}
	for i, r := range merged {
		v.dateRangeTag(&m.DateRanges[i], i)
		switch r.attributes["CLASS"].Value {
		case "com.apple.hls.interstitial":
			v.interstitialTag(&m.DateRanges[i], i)
		case "com.apple.hls.preload":
			v.preloadTag(&m.DateRanges[i], i)
		}
	}
	for _, r := range ranges {
		v.mergedDates(r)
		if complete {
			v.splice(m, r)
		}
		if r.attributes["CLASS"].Value == "com.apple.hls.interstitial" && r.has("X-ASSET-URI") && r.has("X-ASSET-LIST") {
			v.report("D.2", "DateRanges[%d]: interstitial has both X-ASSET-URI and X-ASSET-LIST", r.index)
		}
	}
	v.overlaps(m, ranges)
}

// mergeTag adds the attributes of d to r. One that r has already must not change.
func (v *validator) mergeTag(r *mergedRange, d *DateRange, i int) {
	r.tags++
	for _, x := range d.tagAttributes() {
		if hasVariable(x.Value) {
			x.Value = ""
		}
		// 0X is another way to write 0x (Section 4.2).
		if !x.Quoted && (strings.HasPrefix(x.Name, "X-") || strings.HasPrefix(x.Name, "SCTE35-")) && strings.HasPrefix(x.Value, "0X") {
			x.Value = "0x" + x.Value[2:]
		}
		// 0 and 0.0 are the same number (Section 4.2).
		if !x.Quoted && strings.HasPrefix(x.Name, "X-") && isSignedDecimal(x.Value) {
			x.Value = plainDecimal(x.Value)
		}
		old, ok := r.attributes[x.Name]
		first := rangeAttribute{x, i}
		if ok && old.tag == r.index {
			first.tag = r.index
		}
		if old.Value != "" {
			first.Attribute = old.Attribute
		}
		r.attributes[x.Name] = first
		if x.Value != "" && x != first.Attribute {
			v.report("4.4.5.1", "DateRanges[%d]: %s differs from an earlier tag with the same ID", i, x.Name)
			if x.Name == "START-DATE" {
				v.report("6.2.1", "DateRanges[%d]: ID is used again for a range with another START-DATE", i)
			}
		}
	}
	if r.start.IsZero() && d.StartDateText == "" {
		r.start = d.StartDate.Round(0) // drops the monotonic clock, which is not written
	}
	if r.end.IsZero() && d.EndDateText == "" {
		r.end = d.EndDate.Round(0)
	}
	if r.duration == nil {
		r.duration = d.Duration
	}
}

// plainDecimal returns the same text for equal numbers. A float64 cannot hold every
// digit. The result has a dot, so it is never empty.
func plainDecimal(s string) string {
	digits, negative := strings.CutPrefix(s, "-")
	whole, frac, _ := strings.Cut(digits, ".")
	digits = strings.TrimLeft(whole, "0") + "." + strings.TrimRight(frac, "0")
	if negative && digits != "." {
		return "-" + digits
	}
	return digits
}

// dateRangeTag checks one tag.
func (v *validator) dateRangeTag(d *DateRange, i int) {
	if slices.Contains(d.Cue, CuePre) && slices.Contains(d.Cue, CuePost) {
		v.report("4.4.5.1", "DateRanges[%d]: CUE has both PRE and POST", i)
	}
	if !d.EndOnNext {
		return
	}
	if d.Duration != nil {
		v.report("4.4.5.1", "DateRanges[%d]: END-ON-NEXT does not allow DURATION", i)
	}
	if !d.EndDate.IsZero() || d.EndDateText != "" {
		v.report("4.4.5.1", "DateRanges[%d]: END-ON-NEXT does not allow END-DATE", i)
	}
}

// mergedDates compares the dates of a range. Dates and durations can be rounded, to
// the millisecond or better.
func (v *validator) mergedDates(r *mergedRange) {
	if r.start.IsZero() || r.end.IsZero() {
		return
	}
	if r.end.Before(r.start) {
		v.report("4.4.5.1", "DateRanges[%d]: END-DATE is before START-DATE", r.index)
	}
	if r.duration != nil && r.end.Sub(r.start.Add(*r.duration)).Abs() >= time.Millisecond {
		v.report("4.4.5.1", "DateRanges[%d]: END-DATE is not START-DATE plus DURATION", r.index)
	}
}

// splice applies Section 4.4.5.1.1. Without EXT-X-ENDLIST, the tag with the duration
// can still be added.
func (v *validator) splice(m *MediaPlaylist, r *mergedRange) {
	if m.EndList && r.tags > 1 && r.has("SCTE35-OUT") && r.has("SCTE35-IN") && !r.has("DURATION") && !r.has("END-DATE") {
		v.report("4.4.5.1.1", "DateRanges[%d]: splice out/in pair needs DURATION or END-DATE", r.index)
	}
}

// requiredAttributes checks what Section 4.4.5.1 and Appendixes D.2 and F ask for in
// tag i, the last one that was merged.
func (v *validator) requiredAttributes(r *mergedRange, first, d *DateRange, i int) {
	if !r.has("START-DATE") {
		v.report("4.4.5.1", "DateRanges[%d]: START-DATE is missing", i)
	}
	if d.EndOnNext && !r.tagHas(i, "CLASS") {
		v.report("4.4.5.1", "DateRanges[%d]: END-ON-NEXT needs CLASS", i)
	}
	if d != first && (d.Class == "" || d.Class == first.Class) {
		return // what the class needs was checked in the first tag
	}
	switch d.Class {
	case "com.apple.hls.interstitial":
		if !r.tagHas(i, "X-ASSET-URI") && !r.tagHas(i, "X-ASSET-LIST") {
			v.report("D.2", "DateRanges[%d]: interstitial needs X-ASSET-URI or X-ASSET-LIST", i)
		}
	case "com.apple.hls.preload":
		for _, name := range []string{"X-URI", "X-TARGET-ID", "X-TARGET-CLASS"} {
			if !r.tagHas(i, name) {
				v.report("F", "DateRanges[%d]: preload needs %s", i, name)
			}
		}
		if !r.tagHas(i, "DURATION") && !r.tagHas(i, "END-DATE") {
			v.report("F", "DateRanges[%d]: preload needs DURATION or END-DATE", i)
		}
	}
}

// interstitialTag checks one tag of an interstitial. The MUST about the type of its
// attributes is in Section 4.4.5.1, and the types are in Appendixes D.2 and D.3.
//
// A variable cannot change whether a value is quoted.
func (v *validator) interstitialTag(d *DateRange, i int) {
	for _, x := range d.Extensions {
		variable := hasVariable(x.Value)
		want := ""
		valid := true
		switch x.Name {
		case "X-ASSET-URI":
			want, valid = "a quoted absolute URI", x.Quoted && (variable || isAbsoluteURI(x.Value))
			v.whitespace(at("DateRanges", i), x.Name, x.Value)
		case "X-ASSET-LIST":
			want, valid = "a quoted-string", x.Quoted
			v.whitespace(at("DateRanges", i), x.Name, x.Value)
		case "X-SNAP", "X-RESTRICT":
			// No entry of the list is empty or has whitespace (Section 4.2).
			want, valid = "an enumerated-string-list", x.Quoted && (variable ||
				!strings.ContainsAny(x.Value, " \t") && !slices.Contains(strings.Split(x.Value, ","), ""))
		case "X-CONTENT-MAY-VARY", "X-TIMELINE-OCCUPIES", "X-TIMELINE-STYLE":
			want, valid = "a quoted-string", x.Quoted
		case "X-RESUME-OFFSET":
			want, valid = "a signed-decimal-floating-point", !x.Quoted && (variable || isSignedDecimal(x.Value))
		case "X-PLAYOUT-LIMIT":
			want, valid = "a decimal-floating-point", !x.Quoted && (variable || isSignedDecimal(x.Value) && x.Value[0] != '-')
		case "X-SKIP-CONTROL-OFFSET", "X-SKIP-CONTROL-DURATION":
			_, err := parseInteger(x.Value)
			want, valid = "a decimal-integer", !x.Quoted && (variable || err == nil)
		case "X-SKIP-CONTROL-LABEL-ID":
			want, valid = "a quoted-string", x.Quoted
			if x.Quoted && !variable && !allBytes(x.Value, func(c byte) bool { return isLetter(c) || c == '-' || c == '_' }) {
				v.report("D.3", "DateRanges[%d]: invalid %s %q", i, x.Name, x.Value)
			}
		}
		if !valid {
			v.report("4.4.5.1", "DateRanges[%d]: %s of an interstitial is not %s", i, x.Name, want)
		}
	}
}

// preloadTag applies Appendix F to one tag.
func (v *validator) preloadTag(d *DateRange, i int) {
	for _, x := range d.Extensions {
		switch x.Name {
		case "X-URI", "X-TARGET-ID", "X-TARGET-CLASS":
			if !x.Quoted {
				v.report("F", "DateRanges[%d]: %s of a preload is not a quoted-string", i, x.Name)
			}
		}
		if x.Name == "X-URI" {
			v.whitespace(at("DateRanges", i), x.Name, x.Value)
		}
	}
	if len(d.Cue) > 0 {
		v.report("F", "DateRanges[%d]: preload does not allow CUE", i)
	}
	if d.EndOnNext {
		v.report("F", "DateRanges[%d]: preload does not allow END-ON-NEXT", i)
	}
}

// overlaps checks the ranges of each class that uses END-ON-NEXT (Section 4.4.5.1).
func (v *validator) overlaps(m *MediaPlaylist, ranges []*mergedRange) {
	var classes []string
	byClass := map[string][]*mergedRange{}
	next := map[string]bool{}
	for _, r := range ranges {
		class := r.attributes["CLASS"].Value
		// Tags whose ID uses a variable can be of the same range.
		if class == "" || r.start.IsZero() || hasVariable(m.DateRanges[r.index].ID) {
			continue
		}
		if byClass[class] == nil {
			classes = append(classes, class)
		}
		byClass[class] = append(byClass[class], r)
		next[class] = next[class] || r.has("END-ON-NEXT")
	}
	for _, class := range classes {
		if next[class] {
			v.classOverlaps(byClass[class])
		}
	}
}

func (v *validator) classOverlaps(ranges []*mergedRange) {
	slices.SortStableFunc(ranges, func(a, b *mergedRange) int { return a.start.Compare(b.start) })
	ends := make(map[*mergedRange]time.Time, len(ranges))
	var following time.Time // the first start after that of r
	for i, r := range slices.Backward(ranges) {
		if i+1 < len(ranges) && ranges[i+1].start.After(r.start) {
			following = ranges[i+1].start
		}
		switch {
		case !r.end.IsZero():
			ends[r] = r.end
		case r.duration != nil:
			ends[r] = r.start.Add(*r.duration)
		case r.has("END-ON-NEXT") && !r.has("END-DATE") && !following.IsZero():
			ends[r] = following
		case r.has("END-ON-NEXT") && !r.has("END-DATE"):
			ends[r] = r.start.Add(time.Millisecond) // not known, but a Following Range starts after r
		default:
			ends[r] = r.start // not known
		}
	}
	slices.SortStableFunc(ranges, func(a, b *mergedRange) int {
		return cmp.Or(a.start.Compare(b.start), ends[a].Compare(ends[b]))
	})
	last := ranges[0] // the one that ends last
	for _, r := range ranges[1:] {
		// Dates and durations can be rounded, as in mergedDates.
		if ends[last].Sub(r.start) >= time.Millisecond {
			v.report("4.4.5.1", "DateRanges[%d]: overlaps DateRanges[%d] of the same CLASS, which uses END-ON-NEXT", r.index, last.index)
		}
		if ends[r].After(ends[last]) {
			last = r
		}
	}
}

func (v *validator) preloadHints(m *MediaPlaylist) {
	if m.EndList && len(m.PreloadHints) > 0 {
		v.report("4.4.5.3", "PreloadHints[0]: EXT-X-ENDLIST does not allow EXT-X-PRELOAD-HINT")
	}
}

// renditionReports does not ask for LAST-MSN and LAST-PART, because they can be left
// out if they are the same as those of this playlist (Section 4.4.5.4).
func (v *validator) renditionReports(m *MediaPlaylist) {
	for i := range m.RenditionReports {
		if m.RenditionReports[i].URI == "" {
			v.report("4.4.5.4", "RenditionReports[%d]: URI is missing", i)
		}
	}
}

// dateSpan is a segment with a date and those without one that follow it, which start
// where the one before ends (Section 6.3.3). An EXTINF that is a whole number can be
// rounded up by half a second (Section 4.4.4.1), so end is the earliest that it can be.
type dateSpan struct {
	index      int // of the first segment
	start, end time.Time
	latest     time.Time // the latest end
	firstEnd   time.Time // the latest end of the first segment
	lastStart  time.Time // the earliest start of the last segment
}

// dates checks that no date belongs to two segments (Section 6.2.1). Segments after
// a discontinuity can be an ad of any length, so without a date of their own they
// have none here.
func (v *validator) dates(m *MediaPlaylist) {
	var spans []dateSpan
	known := false // the date where the segment starts
	for i, s := range m.allSegments() {
		date := s.ProgramDateTime.Round(0) // drops the monotonic clock, which is not written
		known = known && s.Discontinuities == 0 || !date.IsZero()
		if !date.IsZero() {
			spans = append(spans, dateSpan{index: i, start: date, end: date, latest: date})
		}
		length, rounding := s.Duration, s.rounding()
		if s == m.Pending {
			// It is at least as long as its parts, and a longer one overlaps no less.
			// With 1 ns, one that has the date of another segment is reported.
			length, rounding = s.partSum(), 0
			if !date.IsZero() {
				length = max(length, 1)
			}
		}
		if !known || length == 0 {
			continue
		}
		d := &spans[len(spans)-1]
		d.lastStart = d.end
		d.end = d.end.Add(length - rounding)
		d.latest = d.latest.Add(length + rounding)
		if d.firstEnd.IsZero() {
			d.firstEnd = d.latest
		}
	}
	v.undated(m, spans)
	slices.SortStableFunc(spans, func(a, b dateSpan) int { return a.start.Compare(b.start) })
	var last dateSpan // the one that ends last
	for i, d := range spans {
		// A span without length, or after the others, shares no date with them.
		if i > 0 && d.start.Before(d.end) && d.start.Before(last.end) {
			small := min(last.end.Sub(d.start), d.end.Sub(d.start)) < time.Second
			// The later segment can cover only a part of the one before it.
			partial := last.lastStart.Before(d.start) || d.end.Before(last.latest)
			if last.index > d.index {
				partial = last.end.Before(d.firstEnd)
			}
			if !small || !partial || d.start.Equal(last.start) {
				first, later := min(last.index, d.index), max(last.index, d.index)
				v.report("6.2.1", "%s: its dates overlap those of Segments[%d]", m.segmentName(later), first)
			}
		}
		if i == 0 || d.end.After(last.end) {
			last = d
		}
	}
}

// rounding returns how much EXTINF can be rounded up or down.
func (s *Segment) rounding() time.Duration {
	if s.Duration%time.Second == 0 {
		return time.Second / 2
	}
	return 0
}

// undated compares the segments before the first date, which end at that date
// (Section 6.3.3), with the spans after it. An overlap of less than a second can be
// allowed, because the dates of these segments are not written.
func (v *validator) undated(m *MediaPlaylist, spans []dateSpan) {
	// The first date can be in a segment that was skipped.
	if len(spans) == 0 || m.skipsSegments() {
		return
	}
	end := spans[0].start
	start := end // the latest that it can be
	first := spans[0].index
	for first > 0 && m.discontinuities(first) == 0 {
		first--
		s := &m.Segments[first]
		start = start.Add(-max(s.Duration-s.rounding(), 0))
	}
	for _, d := range spans[1:] {
		if min(end.Sub(start), end.Sub(d.start), d.end.Sub(start), d.end.Sub(d.start)) >= time.Second {
			v.report("6.2.1", "%s: its dates overlap those of Segments[%d]", m.segmentName(d.index), first)
		}
	}
}

// discontinuities returns the count of segment i, or of Pending after the last one.
func (m *MediaPlaylist) discontinuities(i int) uint64 {
	if i == len(m.Segments) {
		return m.Pending.Discontinuities
	}
	return m.Segments[i].Discontinuities
}

// endList checks that a playlist that cannot change has its final segment (Section
// 6.2.1).
func (v *validator) endList(m *MediaPlaylist) {
	if m.Type == PlaylistTypeVOD && !m.EndList {
		v.report("6.2.1", "EXT-X-PLAYLIST-TYPE is VOD, so EXT-X-ENDLIST is missing")
	}
}

// deltaUpdate applies Section 6.2.5.1.
func (v *validator) deltaUpdate(m *MediaPlaylist) {
	if m.Skip == nil {
		return
	}
	if m.EndList {
		v.report("6.2.5.1", "Skip: EXT-X-ENDLIST does not allow EXT-X-SKIP")
	}
	if m.ServerControl == nil || m.ServerControl.CanSkipUntil == nil {
		v.report("6.2.5.1", "Skip: EXT-X-SKIP needs CAN-SKIP-UNTIL")
	}
}

type groupKey struct {
	mediaType MediaType
	id        string
}

// renditionGroup is a Group of Section 4.4.6.1.1. It holds indexes in Renditions.
type renditionGroup struct {
	key     groupKey
	members []int // with different names
	names   map[string]int
	def     int // the first with DEFAULT=YES, or -1
}

// variableUse says which attributes of a rendition use a variable. One rendition is
// compared with many others, so this is found once.
type variableUse struct{ language, assocLanguage, characteristics bool }

// renditionGroups applies Section 4.4.6.1.1.
func (v *validator) renditionGroups(m *MultivariantPlaylist) {
	var groups []*renditionGroup
	byKey := map[groupKey]*renditionGroup{}
	unknown := map[MediaType]bool{} // the members of a group are not known
	uses := make([]variableUse, len(m.Renditions))
	for i := range m.Renditions {
		r := &m.Renditions[i]
		uses[i] = variableUse{hasVariable(r.Language), hasVariable(r.AssocLanguage), slices.ContainsFunc(r.Characteristics, hasVariable)}
		if hasVariable(r.GroupID) || hasVariable(r.Name) {
			unknown[r.Type] = true
		}
		if r.GroupID == "" || hasVariable(r.GroupID) {
			continue
		}
		key := groupKey{r.Type, r.GroupID}
		g := byKey[key]
		if g == nil {
			g = &renditionGroup{key: key, names: map[string]int{}, def: -1}
			byKey[key] = g
			groups = append(groups, g)
		}
		if first, ok := g.names[r.Name]; !ok {
			g.names[r.Name] = i
			g.members = append(g.members, i)
		} else if !hasVariable(r.Name) {
			v.report("4.4.6.1.1", "Renditions[%d]: has the NAME of Renditions[%d], which is in the same group", i, first)
		}
		if r.Default && g.def >= 0 {
			v.report("4.4.6.1.1", "Renditions[%d]: is a second DEFAULT in the group of Renditions[%d]", i, g.def)
		} else if r.Default {
			g.def = i
		}
	}
	bases := map[MediaType]*renditionGroup{} // the first group of each type
	for _, g := range groups {
		base := bases[g.key.mediaType]
		if base == nil {
			bases[g.key.mediaType] = g
		} else if !unknown[g.key.mediaType] {
			v.sameMembers(m, uses, base, g)
		}
	}
}

// sameMembers checks that g has the members of base.
func (v *validator) sameMembers(m *MultivariantPlaylist, uses []variableUse, base, g *renditionGroup) {
	for _, i := range g.members {
		j, ok := base.names[m.Renditions[i].Name]
		if !ok {
			v.report("4.4.6.1.1", "Renditions[%d]: no member of the group of Renditions[%d] has this NAME", i, base.members[0])
			continue
		}
		v.sameAttributes(m, uses, i, j)
	}
	// This stops after len(g.members)+1 steps, because base is the same for all groups.
	for _, j := range base.members {
		if _, ok := g.names[m.Renditions[j].Name]; !ok {
			v.report("4.4.6.1.1", "Renditions[%d]: its group has no member with the NAME of Renditions[%d]", g.members[0], j)
			break
		}
	}
}

// sameAttributes compares the attributes that cannot be different between groups.
func (v *validator) sameAttributes(m *MultivariantPlaylist, uses []variableUse, i, j int) {
	a, b := &m.Renditions[i], &m.Renditions[j]
	differ := func(name string, different bool) {
		if different {
			v.report("4.4.6.1.1", "Renditions[%d]: %s differs from Renditions[%d], which has the same NAME and TYPE", i, name, j)
		}
	}
	differ("LANGUAGE", a.Language != b.Language && !uses[i].language && !uses[j].language)
	differ("ASSOC-LANGUAGE", a.AssocLanguage != b.AssocLanguage && !uses[i].assocLanguage && !uses[j].assocLanguage)
	differ("DEFAULT", a.Default != b.Default)
	differ("AUTOSELECT", a.AutoSelect != b.AutoSelect)
	differ("FORCED", a.Forced != b.Forced)
	differ("CHARACTERISTICS", !slices.Equal(a.Characteristics, b.Characteristics) &&
		!uses[i].characteristics && !uses[j].characteristics)
}

// supplementalCodecs checks that the fields after the first one are brands, which
// have four characters (Section 4.4.6.2).
func (v *validator) supplementalCodecs(where func() string, s *StreamInfo) {
	for _, codec := range s.SupplementalCodecs {
		if hasVariable(codec) {
			continue
		}
		_, brands, found := strings.Cut(codec, "/")
		if found && slices.ContainsFunc(strings.Split(brands, "/"), func(b string) bool { return len(b) != 4 }) {
			v.report("4.4.6.2", "%s: SUPPLEMENTAL-CODECS %q has a brand without four characters", where(), codec)
			return // a list can have very many
		}
	}
}

// groupReferences applies Section 4.4.6.2.
func (v *validator) groupReferences(m *MultivariantPlaylist) {
	groups := map[groupKey]bool{}
	unknown := map[MediaType]bool{} // a GROUP-ID uses a variable
	for i := range m.Renditions {
		r := &m.Renditions[i]
		groups[groupKey{r.Type, r.GroupID}] = true
		unknown[r.Type] = unknown[r.Type] || hasVariable(r.GroupID)
	}
	check := func(list string, i int, name, id string, t MediaType) {
		if id != "" && !groups[groupKey{t, id}] && !unknown[t] && !hasVariable(id) {
			v.report("4.4.6.2", "%s[%d]: %s %q is not the GROUP-ID of a rendition of type %s", list, i, name, id, t)
		}
	}
	for i := range m.Variants {
		s := &m.Variants[i]
		check("Variants", i, "AUDIO", s.Audio, MediaTypeAudio)
		check("Variants", i, "VIDEO", s.Video, MediaTypeVideo)
		check("Variants", i, "SUBTITLES", s.Subtitles, MediaTypeSubtitles)
		check("Variants", i, "CLOSED-CAPTIONS", s.ClosedCaptions, MediaTypeClosedCaptions)
	}
	for i := range m.IFrameVariants {
		check("IFrameVariants", i, "VIDEO", m.IFrameVariants[i].Video, MediaTypeVideo)
	}
}

// noClosedCaptions applies Section 4.4.6.2.
func (v *validator) noClosedCaptions(m *MultivariantPlaylist) {
	none := func(s Variant) bool { return s.NoClosedCaptions }
	first := slices.IndexFunc(m.Variants, none)
	if first < 0 {
		return
	}
	for i := range m.Variants {
		if !m.Variants[i].NoClosedCaptions {
			v.report("4.4.6.2", "Variants[%d]: needs CLOSED-CAPTIONS=NONE, because Variants[%d] has it", i, first)
		}
	}
}

func (v *validator) sessionData(m *MultivariantPlaylist) {
	type key struct{ id, language string }
	seen := map[key]int{}
	for i := range m.SessionData {
		d := &m.SessionData[i]
		if hasVariable(d.DataID) || hasVariable(d.Language) {
			continue
		}
		k := key{d.DataID, d.Language}
		if first, ok := seen[k]; ok {
			v.report("4.4.6.4", "SessionData[%d]: has the DATA-ID and LANGUAGE of SessionData[%d]", i, first)
			continue
		}
		seen[k] = i
	}
}

// sessionKeys applies Section 4.4.6.5, with the defaults of Section 4.4.4.4.
func (v *validator) sessionKeys(m *MultivariantPlaylist) {
	seen := map[Key]int{}
	for i, k := range m.SessionKeys {
		if hasVariable(k.URI) || hasVariable(k.IV) || hasVariable(k.KeyFormat) || hasVariable(k.KeyFormatVersions) {
			continue
		}
		k.KeyFormat = cmp.Or(k.KeyFormat, "identity")
		k.KeyFormatVersions = cmp.Or(k.KeyFormatVersions, "1")
		if len(k.IV) > 2 {
			k.IV = "0x" + strings.TrimLeft(k.IV[2:], "0")
		}
		if first, ok := seen[k]; ok {
			v.report("4.4.6.5", "SessionKeys[%d]: is the same as SessionKeys[%d]", i, first)
			continue
		}
		seen[k] = i
	}
}

// contentSteering applies Section 4.4.6.6. The characters of a Pathway ID are in the
// Content Steering specification, which Section 7.2 names.
func (v *validator) contentSteering(m *MultivariantPlaylist) {
	if m.ContentSteering == nil || m.ContentSteering.PathwayID == "" || hasVariable(m.ContentSteering.PathwayID) {
		return
	}
	id := m.ContentSteering.PathwayID
	if !allBytes(id, func(c byte) bool { return isLetter(c) || isDigit(c) || c == '.' || c == '-' || c == '_' }) {
		v.report("4.4.6.6", "ContentSteering: invalid PATHWAY-ID %q", id)
	}
	// Without PATHWAY-ID, a variant has the pathway "." (Section 4.4.6.2).
	match := func(s *StreamInfo) bool { return cmp.Or(s.PathwayID, ".") == id || hasVariable(s.PathwayID) }
	for i := range m.Variants {
		if match(&m.Variants[i].StreamInfo) {
			return
		}
	}
	for i := range m.IFrameVariants {
		if match(&m.IFrameVariants[i].StreamInfo) {
			return
		}
	}
	v.report("4.4.6.6", "ContentSteering: no variant has the PATHWAY-ID %q", id)
}
