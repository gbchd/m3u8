package m3u8

import (
	"fmt"
	"time"
)

// parseDate reads an ISO 8601 date, with or without a time. Without a time it is
// the start of the day, and without a time zone it is UTC (Section 4.4.4.6).
// time.Time has no leap seconds, so a leap second becomes the second after it.
//
// ponytail: no time without a date, no date without a day, and no years above 9999.
func parseDate(s string) (time.Time, error) {
	if t, ok := readDate(s); ok {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid date %q", s)
}

// readDate reads a calendar, week or ordinal date and an optional time. The separators are
// in all of the text or in none of it.
func readDate(s string) (t time.Time, ok bool) {
	r := dateReader{rest: s}
	year := r.number(4, 0, 9999)
	extended := r.skip('-')
	day, ok := r.day(year, extended)
	if !ok || r.failed {
		return time.Time{}, false
	}
	// The zero time means that there is no date, so it cannot be read. The end
	// of year 9999 can fall in year 10000, which cannot be written.
	if r.rest == "" {
		return day, !day.IsZero() && day.Year() <= 9999
	}
	if !r.skip('T') {
		return time.Time{}, false
	}
	clock := r.clock(extended)
	zone := r.zone()
	// 24:00 is the end of the day.
	end := 24 * time.Hour
	if r.leap {
		end += time.Second - 1
	}
	if r.failed || r.rest != "" || clock > end {
		return time.Time{}, false
	}
	t = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone).Add(clock)
	if r.leap {
		// A leap second is only at the end of a day in UTC.
		if hour, minute, sec := t.UTC().Clock(); hour != 0 || minute != 0 || sec != 0 {
			return time.Time{}, false
		}
	}
	return t, !t.IsZero() && t.Year() <= 9999
}

// dateReader reads the parts of a date from left to right.
type dateReader struct {
	rest   string
	failed bool
	leap   bool // the time is in a leap second
}

// skip skips c if it comes next.
func (r *dateReader) skip(c byte) bool {
	if r.rest == "" || r.rest[0] != c {
		return false
	}
	r.rest = r.rest[1:]
	return true
}

// digits returns the count of digits that come next.
func (r *dateReader) digits() int {
	n := 0
	for n < len(r.rest) && isDigit(r.rest[n]) {
		n++
	}
	return n
}

// number reads a number of exactly this many digits.
func (r *dateReader) number(digits, low, high int) int {
	if len(r.rest) < digits {
		r.failed = true
		return 0
	}
	n := 0
	for i := range digits {
		c := r.rest[i]
		if !isDigit(c) {
			r.failed = true
		}
		n = n*10 + int(c-'0')
	}
	if n < low || n > high {
		r.failed = true
	}
	r.rest = r.rest[digits:]
	return n
}

// day returns the day in UTC. ok is false if it does not exist.
func (r *dateReader) day(year int, extended bool) (day time.Time, ok bool) {
	switch {
	case r.skip('W'):
		week := r.number(2, 0, 99)
		r.separator('-', extended)
		weekday := r.number(1, 1, 7)
		// Week 1 is the week, from Monday to Sunday, that contains January 4.
		day = time.Date(year, 1, 4, 0, 0, 0, 0, time.UTC)
		day = day.AddDate(0, 0, (week-1)*7+weekday-1-(int(day.Weekday())+6)%7)
		y, w := day.ISOWeek()
		return day, y == year && w == week
	case r.digits() == 3:
		day = time.Date(year, 1, r.number(3, 0, 999), 0, 0, 0, 0, time.UTC)
		return day, day.Year() == year
	default:
		month := r.number(2, 0, 99)
		r.separator('-', extended)
		monthDay := r.number(2, 0, 99)
		day = time.Date(year, time.Month(month), monthDay, 0, 0, 0, 0, time.UTC)
		return day, int(day.Month()) == month && day.Day() == monthDay
	}
}

// separator reads c if the date is extended.
func (r *dateReader) separator(c byte, extended bool) {
	if extended && !r.skip(c) {
		r.failed = true
	}
}

// clock returns the time since the start of the day. The time may leave out the
// seconds, and the minutes too.
func (r *dateReader) clock(extended bool) time.Duration {
	more := func() bool {
		if extended {
			return r.skip(':')
		}
		return r.digits() > 0
	}
	unit := time.Hour
	clock := time.Duration(r.number(2, 0, 24)) * time.Hour
	if more() {
		unit = time.Minute
		clock += time.Duration(r.number(2, 0, 59)) * time.Minute
		if more() {
			unit = time.Second
			sec := r.number(2, 0, 60)
			r.leap = sec == 60
			clock += time.Duration(sec) * time.Second
		}
	}
	if !r.skip('.') && !r.skip(',') {
		return clock
	}
	// A fraction is a part of the last unit that is written.
	n := r.digits()
	if n == 0 {
		r.failed = true
	}
	high, low := 0, 0
	for i := range 18 { // more digits are less than a nanosecond
		digit := 0
		if i < n {
			digit = int(r.rest[i] - '0')
		}
		if i < 9 {
			high = high*10 + digit
		} else {
			low = low*10 + digit
		}
	}
	r.rest = r.rest[n:]
	scale := unit / time.Second
	return clock + time.Duration(high)*scale + time.Duration(low)*scale/1e9
}

func (r *dateReader) zone() *time.Location {
	negative := r.skip('-')
	if !negative && !r.skip('+') {
		r.skip('Z')
		return time.UTC
	}
	offset := r.number(2, 0, 23) * 60 * 60
	if r.skip(':') || r.rest != "" {
		offset += r.number(2, 0, 59) * 60
	}
	if offset == 0 {
		return time.UTC
	}
	if negative {
		offset = -offset
	}
	return time.FixedZone("", offset)
}

// checkDate checks that the year and the time zone fit in the text.
func checkDate(t time.Time) error {
	_, offset := t.Zone()
	const day = 24 * 60 * 60
	if t.Year() < 0 || t.Year() > 9999 || offset%60 != 0 || offset <= -day || offset >= day || t.IsZero() {
		return fmt.Errorf("date %v cannot be written", t)
	}
	return nil
}

// appendDate writes at least milliseconds (Section 4.4.4.6). The date must pass
// checkDate, or else the text is wrong.
func appendDate(buf []byte, t time.Time) []byte {
	year, month, day := t.Date()
	hour, minute, sec := t.Clock()
	ns := t.Nanosecond()
	buf = appendDigits(buf, year, 4)
	buf = append(buf, '-')
	buf = appendDigits(buf, int(month), 2)
	buf = append(buf, '-')
	buf = appendDigits(buf, day, 2)
	buf = append(buf, 'T')
	buf = appendDigits(buf, hour, 2)
	buf = append(buf, ':')
	buf = appendDigits(buf, minute, 2)
	buf = append(buf, ':')
	buf = appendDigits(buf, sec, 2)
	buf = append(buf, '.')
	if ns%1e6 == 0 {
		buf = appendDigits(buf, ns/1e6, 3)
	} else {
		buf = appendDigits(buf, ns, 9)
		for buf[len(buf)-1] == '0' {
			buf = buf[:len(buf)-1]
		}
	}
	_, offset := t.Zone()
	if offset == 0 {
		return append(buf, 'Z')
	}
	sign := byte('+')
	if offset < 0 {
		sign, offset = '-', -offset
	}
	buf = append(buf, sign)
	buf = appendDigits(buf, offset/3600, 2)
	buf = append(buf, ':')
	return appendDigits(buf, offset/60%60, 2)
}

// appendDigits writes the last digits of n.
func appendDigits(buf []byte, n, digits int) []byte {
	buf = append(buf, "000000000"[:digits]...)
	for i := len(buf) - 1; i >= len(buf)-digits; i-- {
		buf[i] = '0' + byte(n%10) // #nosec G115 -- a digit
		n /= 10
	}
	return buf
}
