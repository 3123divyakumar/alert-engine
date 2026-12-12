package daily

import (
	"testing"
	"time"
)

func TestOnlyFinishedCandlesAreClosed(t *testing.T) {
	cases := []struct {
		zone, date, now string
		closed          bool
	}{
		{"", "2026-12-11", "2026-12-11T23:59:59Z", false},
		{"", "2026-12-11", "2026-12-12T00:00:00Z", true},
		{newYork, "2026-12-11", "2026-12-11T21:14:59Z", false}, // 16:14:59 in New York
		{newYork, "2026-12-11", "2026-12-11T21:15:00Z", true},
		{newYork, "2026-07-10", "2026-07-10T20:15:00Z", true},       // summer time
		{newYork, "2026-11-01", "2026-11-01T20:15:00Z", false},      // the day the clocks go back: 15:15 there
		{"Asia/Tokyo", "2026-12-11", "2026-12-11T14:59:59Z", false}, // others at their own midnight
		{"Asia/Tokyo", "2026-12-11", "2026-12-11T15:00:00Z", true},
		{"", "not a date", "2026-12-12T00:00:00Z", false},
	}
	for _, c := range cases {
		days, err := calendarOf(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		if got := days.closed(c.date, at(t, c.now)); got != c.closed {
			t.Errorf("candle %s in %q at %s: closed is %t, want %t", c.date, c.zone, c.now, got, c.closed)
		}
	}
	if _, err := calendarOf("Mars/Base"); err == nil {
		t.Error("an unknown time zone must be an error, not a guess")
	}
}

func TestCandlesAreFreshUntilTheNextClose(t *testing.T) {
	cases := []struct{ zone, now, until string }{
		{"", "2026-12-12T11:00:00Z", "2026-12-13T00:00:00Z"},
		{"", "2026-12-12T00:00:30Z", "2026-12-12T00:10:30Z"}, // the close may still be corrected
		{newYork, "2026-12-11T20:00:00Z", "2026-12-11T21:15:00Z"},
		{newYork, "2026-12-11T21:20:00Z", "2026-12-11T21:30:00Z"},
		{newYork, "2026-12-11T23:00:00Z", "2026-12-12T21:15:00Z"},
	}
	for _, c := range cases {
		days, _ := calendarOf(c.zone)
		if got := days.fresh(at(t, c.now)); !got.Equal(at(t, c.until)) {
			t.Errorf("read at %s in %q: fresh until %s, want %s", c.now, c.zone, got.UTC().Format(time.RFC3339), c.until)
		}
	}
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	moment, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return moment
}
