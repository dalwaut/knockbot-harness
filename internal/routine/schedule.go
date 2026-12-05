// Package routine is a standing instruction: run this job on a schedule.
//
// Routines are why KnockBot is a service and not an app you open. Without them
// an agent is only useful while someone is typing at it.
package routine

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Schedule is parsed from plain English, because that is how the request
// arrives - ChatGPT sends "every Monday 08:00" and a person types much the same.
type Schedule struct {
	Text string // what was written, kept verbatim for display

	every    time.Duration  // "every 30 minutes"
	weekdays []time.Weekday // empty means any day
	hour     int
	minute   int
	daily    bool
	// times holds every time of day when there is more than one - "at 09:00 and
	// 17:00". hour and minute stay the first of them, so a single time still
	// reads the way it always did.
	times [][2]int
	// Monthly schedules: nth is 1-4, or -1 for the last, with a weekday
	// ("the 1st Friday of the month"); dayOfMonth is a date ("on the 15th").
	nth        int
	dayOfMonth int
}

var (
	reEvery    = regexp.MustCompile(`(?i)^every\s+(\d+)\s*(minute|minutes|min|hour|hours|hr|hrs)$`)
	reEveryOne = regexp.MustCompile(`(?i)^every\s+(minute|hour)$`)
	reAt       = regexp.MustCompile(`(?i)(\d{1,2}):(\d{2})\s*(am|pm)?|(\d{1,2})\s*(am|pm)`)
	// "the 1st friday of the month", "last friday of every month"
	reNth = regexp.MustCompile(`(?i)\b(1st|first|2nd|second|3rd|third|4th|fourth|last)\s+(monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tue|tues|wed|thu|thurs|fri|sat|sun)\b[^0-9]*\bmonth\b`)
	// "on the 15th of every month", "monthly on the 1st", "day 15 of each month"
	reDOM = regexp.MustCompile(`(?i)(?:\bon\s+the\s+|\bday\s+|\bthe\s+)(\d{1,2})(?:st|nd|rd|th)?\b[^0-9]*\bmonth|\bmonthly\s+on\s+the\s+(\d{1,2})(?:st|nd|rd|th)?`)
)

var nthWords = map[string]int{"1st": 1, "first": 1, "2nd": 2, "second": 2, "3rd": 3,
	"third": 3, "4th": 4, "fourth": 4, "last": -1}

var dayNames = map[string]time.Weekday{
	"sunday": time.Sunday, "sun": time.Sunday,
	"monday": time.Monday, "mon": time.Monday,
	"tuesday": time.Tuesday, "tue": time.Tuesday, "tues": time.Tuesday,
	"wednesday": time.Wednesday, "wed": time.Wednesday,
	"thursday": time.Thursday, "thu": time.Thursday, "thurs": time.Thursday,
	"friday": time.Friday, "fri": time.Friday,
	"saturday": time.Saturday, "sat": time.Saturday,
}

// Parse turns plain English into a schedule, or says plainly that it cannot.
//
// Understood:
//
//	every 30 minutes / every 2 hours
//	every day at 08:00        (also "daily", "each day")
//	weekdays at 18:00
//	every Monday 08:00        (any day name, several allowed)
//	Monday and Thursday at 9am
func Parse(text string) (Schedule, error) {
	s := Schedule{Text: strings.TrimSpace(text)}
	low := strings.ToLower(s.Text)
	if low == "" {
		return s, fmt.Errorf("no schedule given")
	}

	if m := reEveryOne.FindStringSubmatch(low); m != nil {
		low = "every 1 " + m[1]
	}
	if m := reEvery.FindStringSubmatch(low); m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := time.Minute
		if strings.HasPrefix(m[2], "h") {
			unit = time.Hour
		}
		if n <= 0 {
			return s, fmt.Errorf("%q: interval must be more than zero", text)
		}
		s.every = time.Duration(n) * unit
		return s, nil
	}

	if m := reNth.FindStringSubmatch(low); m != nil {
		s.nth = nthWords[strings.ToLower(m[1])]
		s.weekdays = []time.Weekday{dayNames[strings.ToLower(m[2])]}
	} else if m := reDOM.FindStringSubmatch(low); m != nil {
		n, _ := strconv.Atoi(firstOf(m[1], m[2]))
		if n < 1 || n > 31 {
			return s, fmt.Errorf("%q: there is no day %d in a month", text, n)
		}
		s.dayOfMonth = n
	} else {
		for word, day := range dayNames {
			if regexp.MustCompile(`(?i)\b` + word + `\b`).MatchString(low) {
				s.weekdays = append(s.weekdays, day)
			}
		}
	}
	if strings.Contains(low, "weekday") {
		s.weekdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday,
			time.Thursday, time.Friday}
	}
	if strings.Contains(low, "weekend") {
		s.weekdays = []time.Weekday{time.Saturday, time.Sunday}
	}
	if strings.Contains(low, "every day") || strings.Contains(low, "daily") ||
		strings.Contains(low, "each day") {
		s.daily = true
	}

	// Times are read from after the dates, so "the 15th" is never read as 15:00.
	timeText := low
	if loc := reDOM.FindStringIndex(low); loc != nil {
		timeText = low[loc[1]:]
	}
	for _, m := range reAt.FindAllStringSubmatch(timeText, -1) {
		var h, mi int
		if m[1] != "" {
			h, _ = strconv.Atoi(m[1])
			mi, _ = strconv.Atoi(m[2])
			h = applyMeridiem(h, m[3])
		} else {
			h, _ = strconv.Atoi(m[4])
			h = applyMeridiem(h, m[5])
		}
		if h > 23 || mi > 59 {
			return s, fmt.Errorf("%q: %02d:%02d is not a time", text, h, mi)
		}
		s.times = append(s.times, [2]int{h, mi})
	}
	if len(s.times) == 0 {
		return s, fmt.Errorf("%q: no time of day in it - try \"every day at 08:00\"", text)
	}
	// Earliest first, so the next firing on a day is found by walking in order.
	for i := 1; i < len(s.times); i++ {
		for j := i; j > 0 && s.times[j][0]*60+s.times[j][1] < s.times[j-1][0]*60+s.times[j-1][1]; j-- {
			s.times[j], s.times[j-1] = s.times[j-1], s.times[j]
		}
	}
	s.hour, s.minute = s.times[0][0], s.times[0][1]
	if !s.daily && len(s.weekdays) == 0 && s.dayOfMonth == 0 {
		s.daily = true // a bare time means every day
	}
	return s, nil
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func applyMeridiem(h int, mer string) int {
	switch strings.ToLower(mer) {
	case "pm":
		if h < 12 {
			return h + 12
		}
	case "am":
		if h == 12 {
			return 0
		}
	}
	return h
}

// Next returns the first firing strictly after `after`.
func (s Schedule) Next(after time.Time) time.Time {
	if s.every > 0 {
		return after.Add(s.every)
	}
	times := s.times
	if len(times) == 0 {
		times = [][2]int{{s.hour, s.minute}}
	}
	start := time.Date(after.Year(), after.Month(), after.Day(), 0, 0, 0, 0, after.Location())
	// Monthly schedules can be five weeks apart; everything else is at most one.
	horizon := 8
	if s.nth != 0 || s.dayOfMonth != 0 {
		horizon = 400
	}
	for i := 0; i < horizon; i++ {
		day := start.AddDate(0, 0, i)
		if !s.matchesDate(day) {
			continue
		}
		for _, t := range times {
			at := time.Date(day.Year(), day.Month(), day.Day(), t[0], t[1], 0, 0, after.Location())
			if at.After(after) {
				return at
			}
		}
	}
	return after.Add(24 * time.Hour) // unreachable for any schedule we can parse
}

func (s Schedule) matchesDate(d time.Time) bool {
	if s.dayOfMonth != 0 {
		// The 31st in a 30-day month runs on its last day, rather than never.
		last := time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, d.Location()).Day()
		want := s.dayOfMonth
		if want > last {
			want = last
		}
		return d.Day() == want
	}
	if s.nth != 0 {
		if len(s.weekdays) == 0 || d.Weekday() != s.weekdays[0] {
			return false
		}
		if s.nth == -1 {
			return d.AddDate(0, 0, 7).Month() != d.Month()
		}
		return (d.Day()-1)/7+1 == s.nth
	}
	return s.matchesDay(d.Weekday())
}

func (s Schedule) matchesDay(d time.Weekday) bool {
	if len(s.weekdays) == 0 {
		return true
	}
	for _, w := range s.weekdays {
		if w == d {
			return true
		}
	}
	return false
}

// Describe says back what was understood, so a mistyped schedule is caught
// when it is written rather than when it fails to fire.
func (s Schedule) Describe() string {
	if s.every > 0 {
		// "every 1h0m0s" is Go's way of saying it, not a person's.
		switch {
		case s.every == time.Hour:
			return "every hour"
		case s.every%time.Hour == 0:
			return fmt.Sprintf("every %d hours", int(s.every/time.Hour))
		case s.every == time.Minute:
			return "every minute"
		default:
			return fmt.Sprintf("every %d minutes", int(s.every/time.Minute))
		}
	}
	when := fmt.Sprintf("%02d:%02d", s.hour, s.minute)
	if len(s.times) > 1 {
		var ts []string
		for _, t := range s.times {
			ts = append(ts, fmt.Sprintf("%02d:%02d", t[0], t[1]))
		}
		when = strings.Join(ts[:len(ts)-1], ", ") + " and " + ts[len(ts)-1]
	}
	if s.dayOfMonth != 0 {
		return fmt.Sprintf("the %s of every month at %s", ordinal(s.dayOfMonth), when)
	}
	if s.nth != 0 && len(s.weekdays) > 0 {
		which := "last"
		if s.nth > 0 {
			which = ordinal(s.nth)
		}
		return fmt.Sprintf("the %s %s of every month at %s", which, s.weekdays[0], when)
	}
	if len(s.weekdays) == 0 {
		return "every day at " + when
	}
	// In week order: the day names were found by walking a map, so without
	// sorting "Monday and Thursday" could read back as "Thursday, Monday".
	order := append([]time.Weekday(nil), s.weekdays...)
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && (order[j]+6)%7 < (order[j-1]+6)%7; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	if len(order) == 5 && order[0] == time.Monday && order[4] == time.Friday {
		return "weekdays at " + when
	}
	var days []string
	for _, d := range order {
		days = append(days, d.String())
	}
	return strings.Join(days, ", ") + " at " + when
}

func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}
