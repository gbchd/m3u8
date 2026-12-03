package m3u8

import (
	"math"
	"reflect"
	"testing"
	"time"
)

func TestDates(t *testing.T) {
	want := time.Date(2010, 2, 19, 14, 54, 23, 0, time.UTC)
	for _, s := range []string{"2010-02-19T14:54:23", "2010-02-19T14:54:23Z", "2010-02-19T14:54:23.000Z", "2010-02-19T22:54:23+08", "2010-02-19T22:54:23+0800", "2010-02-19T09:24:23-05:30",
		"20100219T145423Z", "20100219T225423+0800", "2010-W07-5T14:54:23Z", "2010W075T145423", "2010-050T14:54:23Z", "2010050T145423Z"} {
		got, err := parseDate(s)
		if err != nil || !got.Equal(want) {
			t.Errorf("%s: got (%v, %v), want %v", s, got, err, want)
			continue
		}
		out, err := string(appendDate(nil, got)), checkDate(got)
		if back, parseErr := parseDate(out); err != nil || parseErr != nil || !reflect.DeepEqual(back, got) {
			t.Errorf("%s: written as %q (%v), read as %v", s, out, err, back)
		}
	}
}

func TestDateForms(t *testing.T) {
	tests := map[string]time.Time{
		"2010-02-19T14:54":          time.Date(2010, 2, 19, 14, 54, 0, 0, time.UTC),
		"20100219T14Z":              time.Date(2010, 2, 19, 14, 0, 0, 0, time.UTC),
		"2010-02-19T14,5":           time.Date(2010, 2, 19, 14, 30, 0, 0, time.UTC),
		"2010-02-19T14:54.5Z":       time.Date(2010, 2, 19, 14, 54, 30, 0, time.UTC),
		"2010-02-19T24:00Z":         time.Date(2010, 2, 20, 0, 0, 0, 0, time.UTC),
		"2009-W01-1T00:00:00Z":      time.Date(2008, 12, 29, 0, 0, 0, 0, time.UTC),
		"2009-W53-7T00:00:00Z":      time.Date(2010, 1, 3, 0, 0, 0, 0, time.UTC),
		"2012-366T00:00:00Z":        time.Date(2012, 12, 31, 0, 0, 0, 0, time.UTC),
		"2010-02-19":                time.Date(2010, 2, 19, 0, 0, 0, 0, time.UTC),
		"20100219":                  time.Date(2010, 2, 19, 0, 0, 0, 0, time.UTC),
		"2010-W07-5":                time.Date(2010, 2, 19, 0, 0, 0, 0, time.UTC),
		"2010050":                   time.Date(2010, 2, 19, 0, 0, 0, 0, time.UTC),
		"2016-12-31T23:59:60Z":      time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC),
		"20161231T235960,5":         time.Date(2017, 1, 1, 0, 0, 0, 5e8, time.UTC),
		"2017-01-01T08:59:60+09:00": time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	for s, want := range tests {
		if got, err := parseDate(s); err != nil || !got.Equal(want) {
			t.Errorf("%s: got (%v, %v), want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"", "2010-02", "2010-02-30", "2010-02-19Z", "2010-02-19T", "T14:54Z", "0001-01-01", "2016-12-31T23:58:60Z", "2016-12-31T23:59:61Z", "2016-12-31T08:59:60Z", "2016-12-31T24:00:60Z", "2016-12-31T24:00:60+00:01", "9999-12-31T23:59:60Z", "2010-0219T14:54Z", "2010-02-19T1454Z", "20100219T14:54Z", "2010-02-30T00:00Z", "2010-00-01T00:00Z", "2010-366T00:00Z", "2010-000T00:00Z", "2010-W53-1T00:00Z", "2010-W00-1T00:00Z", "2010-W01-0T00:00Z", "2010-W01-8T00:00Z", "2010-02-19T24:01Z", "2010-02-19T24:00:00.1Z", "2010-02-19T24:00:00.000000001Z", "2010-02-19T25:00Z", "2010-02-19T00:60Z", "2010-02-19T00:00:00.Z", "2010-02-19T00:00+24:00", "2010-02-19T00:00+01:60", "0001-01-01T00:00Z", "9999-12-31T24:00Z", "9999-W52-6T00:00Z", "9999-W52-6", "9999W527"} {
		if got, err := parseDate(s); err == nil {
			t.Errorf("%q: got %v, want an error", s, got)
		}
	}
}

// TestWriteDates compares the text with the time package near each limit. A date
// is valid if reading its text gives the same date.
func TestWriteDates(t *testing.T) {
	years := []int64{-10000, -1, 0, 1, 999, 2010, 9999, 10000, 292277024626}
	nanoseconds := []int{0, 1, 120, 1e6 - 1, 1e6, 10e6, 120e6, 120e6 + 1, 999999999}
	offsets := []int{0, 1, 59, 60, 61, 5*3600 + 1800, 23*3600 + 59*60, 24*3600 - 1, 24 * 3600, 25 * 3600, 100 * 3600}
	check := func(d time.Time) {
		layout := "2006-01-02T15:04:05.000Z07:00"
		if d.Nanosecond()%1e6 != 0 {
			layout = time.RFC3339Nano
		}
		want := d.Format(layout)
		back, parseErr := parseDate(want)
		valid := parseErr == nil && back.Equal(d)
		if err := checkDate(d); (err == nil) != valid {
			t.Errorf("%v: got error %v, want valid %v", d, err, valid)
		}
		// Other dates must not panic.
		if got := string(appendDate(nil, d)); valid && got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	for _, year := range years {
		for _, ns := range nanoseconds {
			for _, offset := range offsets {
				for _, zone := range []*time.Location{time.FixedZone("", offset), time.FixedZone("", -offset)} {
					check(time.Date(int(year), 1, 1, 0, 0, 0, ns, zone))
					check(time.Date(int(year), 12, 31, 23, 59, 59, ns, zone))
					check(time.Date(int(year), 1, 1, 0, 0, 0, ns, time.UTC).In(zone))
					check(time.Date(int(year), 12, 31, 23, 59, 59, ns, time.UTC).In(zone))
				}
			}
		}
	}
	for _, sec := range []int64{math.MinInt64, math.MinInt64 + 1, math.MaxInt64 - 1, math.MaxInt64} {
		check(time.Unix(sec, 0).In(time.FixedZone("", 3600)))
	}
	if checkDate(time.Time{}) == nil {
		t.Error("the zero time has no error")
	}
}
