package routine

import (
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParseAndNext(t *testing.T) {
	cases := []struct {
		text     string
		from     string
		want     string
		describe string
	}{
		// The shape ChatGPT actually produced.
		{"every Monday 08:00", "2026-09-09 12:00", "2026-09-14 08:00", "Monday at 08:00"},
		{"every day at 08:00", "2026-09-09 12:00", "2026-09-10 08:00", "every day at 08:00"},
		{"every day at 08:00", "2026-09-09 06:00", "2026-09-09 08:00", "every day at 08:00"},
		{"daily 6pm", "2026-09-09 12:00", "2026-09-09 18:00", "every day at 18:00"},
		{"weekdays at 18:00", "2026-09-11 20:00", "2026-09-14 18:00", "weekdays at 18:00"},
		{"9:30am", "2026-09-09 12:00", "2026-09-10 09:30", "every day at 09:30"},
		{"12am", "2026-09-09 12:00", "2026-09-10 00:00", "every day at 00:00"},
	}
	for _, c := range cases {
		s, err := Parse(c.text)
		if err != nil {
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		if got := s.Next(at(c.from)); !got.Equal(at(c.want)) {
			t.Errorf("%q from %s: next = %s, want %s", c.text, c.from,
				got.Format("2006-01-02 15:04"), c.want)
		}
		if got := s.Describe(); got != c.describe {
			t.Errorf("%q describes as %q, want %q", c.text, got, c.describe)
		}
	}
}

func TestParseIntervals(t *testing.T) {
	s, err := Parse("every 30 minutes")
	if err != nil {
		t.Fatal(err)
	}
	from := at("2026-09-09 12:00")
	if got := s.Next(from); !got.Equal(at("2026-09-09 12:30")) {
		t.Errorf("next = %s", got)
	}
	if got := s.Describe(); got != "every 30 minutes" {
		t.Errorf("describe = %q", got)
	}
}

// A schedule nobody can read is worse than no schedule: it looks set up and
// never fires. Refuse it at the point it is written.
func TestUnparseableSchedulesAreRefused(t *testing.T) {
	for _, bad := range []string{"", "sometimes", "when I feel like it", "every day at 25:00"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestCustomSchedules(t *testing.T) {
	cases := []struct {
		text, from, want, describe string
	}{
		// several days, a 12-hour time
		{"every tuesday and thursday at 5pm", "2026-09-14 12:00", "2026-09-15 17:00", "Tuesday, Thursday at 17:00"},
		// the first Friday of the month: 2 October 2026 is a Friday
		{"every 1st friday of the month at 8am", "2026-09-14 12:00", "2026-10-02 08:00", "the 1st Friday of every month at 08:00"},
		// the last Friday: 25 September 2026
		{"the last friday of the month at 17:00", "2026-09-14 12:00", "2026-09-25 17:00", "the last Friday of every month at 17:00"},
		// a date, whose number must not be read as a time
		{"on the 15th of every month at 09:00", "2026-09-14 12:00", "2026-09-15 09:00", "the 15th of every month at 09:00"},
		// the 31st in a 30-day month runs on the 30th, rather than skipping it
		{"on the 31st of every month at 09:00", "2026-09-14 12:00", "2026-09-30 09:00", "the 31st of every month at 09:00"},
		// two times in a day, in whatever order they were written
		{"weekdays at 17:00 and 09:00", "2026-09-14 12:00", "2026-09-14 17:00", "weekdays at 09:00 and 17:00"},
		{"every hour", "2026-09-14 12:00", "2026-09-14 13:00", "every hour"},
	}
	for _, c := range cases {
		s, err := Parse(c.text)
		if err != nil {
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		if got := s.Next(at(c.from)); !got.Equal(at(c.want)) {
			t.Errorf("%q from %s: next = %s, want %s", c.text, c.from, got.Format("2006-01-02 15:04"), c.want)
		}
		if got := s.Describe(); got != c.describe {
			t.Errorf("%q describes as %q, want %q", c.text, got, c.describe)
		}
	}
}
