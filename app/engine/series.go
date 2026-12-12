package engine

import (
	"fmt"
	"slices"
	"time"

	"github.com/3123divyakumar/alert-engine/app/indicator"
	"github.com/3123divyakumar/alert-engine/app/market"
	"github.com/3123divyakumar/alert-engine/app/rule"
)

// series builds the candles of one interval from ticks and gives each closed one to the indicators on it.
type series struct {
	interval market.Interval
	offset   time.Duration  // where candles start within the interval: 30 minutes for hourly candles of US stocks
	open     *market.Candle // the candle being built; nil before the first tick
	closed   market.Candle  // the latest one that a tick has closed
	studies  []*study
	keep     bool // closed candles are saved, because nobody else has them
	number   int  // of the latest history request
}

// study is one indicator with one set of parameters, shared by all of its lines and all the rules that read them.
type study struct {
	name   string
	params indicator.Params
	users  int            // how many sources read it
	calc   indicator.Calc // nil while it waits for history
}

func (s *study) value(output string) rule.Value {
	v, ok := s.calc.Value(output)
	return rule.Value{V: v, OK: ok}
}

// start makes a fresh calculator and gives it closed candles, oldest first.
func (s *study) start(closed []market.Candle) {
	calc, err := indicator.New(s.name, s.params)
	if err != nil {
		panic(fmt.Errorf("rule was accepted with an indicator that cannot be computed: %w", err))
	}
	for _, candle := range closed {
		calc.Add(candle)
	}
	s.calc = calc
}

// add puts a tick in its candle. The first tick of a later candle closes the one before it: indicators move then, before the
// tick itself is checked. An interval without ticks has no candle.
func (s *series) add(t market.Tick) (closed market.Candle, ok bool) {
	start := s.startOf(t.Time)
	switch {
	case s.open == nil:
		candle := market.NewCandle(start, t.Price)
		s.open = &candle
	case start.After(s.open.Start):
		closed, ok = *s.open, true
		s.closed = closed
		for _, study := range s.studies {
			if study.calc != nil {
				study.calc.Add(closed)
			}
		}
		candle := market.NewCandle(start, t.Price)
		s.open = &candle
	default:
		s.open.Add(t.Price)
	}
	return closed, ok
}

func (s *series) startOf(t time.Time) time.Time {
	return t.UTC().Add(-s.offset).Truncate(s.interval.Length()).Add(s.offset)
}

// study finds the indicator behind an operand or adds it, waiting.
func (s *series) study(o rule.Indicator) (found *study, isNew bool) {
	for _, known := range s.studies {
		if known.name == o.Name && sameParams(known.params, o.Params) {
			known.users++
			return known, false
		}
	}
	added := &study{name: o.Name, params: o.Params, users: 1}
	s.studies = append(s.studies, added)
	return added, true
}

func sameParams(a, b indicator.Params) bool {
	for name, value := range a {
		if b[name] != value {
			return false
		}
	}
	return len(a) == len(b)
}

// drop gives a study back and tells whether that was its last user.
func (s *series) drop(gone *study) bool {
	if gone.users--; gone.users > 0 {
		return false
	}
	s.studies = slices.DeleteFunc(s.studies, func(other *study) bool { return other == gone })
	return true
}

// request asks for enough candles for every indicator on the series.
func (s *series) request(symbol string) HistoryRequest {
	candles := 0
	for _, study := range s.studies {
		candles = max(candles, indicator.Warmup(study.name, study.params))
	}
	s.number++
	return HistoryRequest{Symbol: symbol, Interval: s.interval, Candles: candles + 1, Number: s.number} // and the open one
}

// restart forgets the candles and makes every indicator wait. It returns how many wait.
func (s *series) restart() int {
	s.open, s.closed = nil, market.Candle{}
	for _, study := range s.studies {
		study.calc = nil
	}
	return len(s.studies)
}

// warm starts the waiting indicators from history: candles, oldest first, of which the last may still be open. last is the time of
// the symbol's latest tick. It returns how many indicators were waiting.
func (s *series) warm(history []market.Candle, last time.Time) int {
	if n := len(history); n > 0 {
		newest := history[n-1]
		s.offset = newest.Start.Sub(newest.Start.Truncate(s.interval.Length()))
		if s.open == nil {
			s.open = &newest // the next tick continues it or closes it
		} else {
			s.open.Start = s.startOf(last) // the offset was not known when it began
		}
	}
	closed := make([]market.Candle, 0, len(history))
	for _, candle := range history {
		switch {
		case candle.Start.Before(s.open.Start):
			if candle.Start.Equal(s.closed.Start) {
				candle.Close = s.closed.Close // history read a moment before the end of this candle misses its last ticks
			}
			closed = append(closed, candle)
		case candle.Start.Equal(s.open.Start): // the part of the open candle from before our first tick
			s.open.Open = candle.Open
			s.open.High, s.open.Low = max(s.open.High, candle.High), min(s.open.Low, candle.Low)
		}
	}
	waiting := 0
	for _, study := range s.studies {
		if study.calc == nil {
			study.start(closed)
			waiting++
		}
	}
	return waiting
}
