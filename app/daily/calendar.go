package daily

import (
	"fmt"
	"time"
	_ "time/tzdata" // a small container may have no time zones of its own
)

// calendar knows when a market's daily candles are finished.
type calendar struct {
	zone  *time.Location
	close time.Duration // after midnight
}

const newYork = "America/New_York"

// calendarOf takes the exchange's time zone as the provider names it. Crypto and forex have none: their day is the UTC day. For
// US stocks a candle is finished soon after the closing auction; elsewhere we wait for midnight.
func calendarOf(timezone string) (calendar, error) {
	zone, err := time.LoadLocation(timezone) // "" is UTC
	if err != nil {
		return calendar{}, fmt.Errorf("time zone of the exchange: %w", err)
	}
	if timezone == newYork {
		return calendar{zone: zone, close: 16*time.Hour + 15*time.Minute}, nil
	}
	return calendar{zone: zone, close: 24 * time.Hour}, nil
}

// end is the moment the candle of a date is finished.
func (c calendar) end(year int, month time.Month, day int) time.Time {
	// Not midnight plus a duration: on two days of the year that would be an hour off.
	return time.Date(year, month, day, int(c.close/time.Hour), int(c.close%time.Hour/time.Minute), 0, 0, c.zone)
}

// closed tells whether the candle of a date such as "2026-12-11" is finished.
func (c calendar) closed(date string, now time.Time) bool {
	day, err := time.Parse(time.DateOnly, date)
	return err == nil && !c.end(day.Date()).After(now)
}

// fresh tells until when candles read now stay the latest. That is the next close, but soon after a close the provider may
// still correct the candle or add it late, so for an hour it is only minutes.
func (c calendar) fresh(now time.Time) time.Time {
	const (
		unsettled = time.Hour
		again     = 10 * time.Minute
	)
	year, month, day := now.In(c.zone).Date()
	last, next := c.end(year, month, day-1), c.end(year, month, day)
	if !next.After(now) {
		last, next = next, c.end(year, month, day+1)
	}
	if soon := now.Add(again); now.Sub(last) < unsettled && soon.Before(next) {
		return soon
	}
	return next
}
