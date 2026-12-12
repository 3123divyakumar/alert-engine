package rule

// Latch remembers whether a rule's condition was true for a symbol, so that one stretch of "true" gives one alert,
// however many ticks or candles it lasts. Live rules, daily rules and backtests all use it.
type Latch struct {
	Seen  bool   `json:"seen"`  // the condition has been checked at least once
	Holds bool   `json:"holds"` // it was true the last time
	Fired uint64 `json:"fired"` // how often it has fired
}

// Step takes the condition's newest answer and tells whether the rule fires now: the condition is true and was not before.
func (l *Latch) Step(holds bool) (fires bool) {
	fires = holds && !l.Holds
	l.Seen, l.Holds = true, holds
	if fires {
		l.Fired++
	}
	return fires
}
