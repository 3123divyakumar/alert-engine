package engine

import (
	"fmt"
	"math"
	"testing"
	"time"
)

var indicatorLines = []string{
	"sma", "ema", "rsi", "roc", "lower_band", "middle_band", "upper_band", "macd", "macd_signal", "macd_hist",
}

func indicatorOperand(line, interval string) string {
	name, settings := line, `"time_period":3`
	switch line {
	case "lower_band", "middle_band", "upper_band":
		name, settings = "bbands", settings+`,"sd":2,"output":"`+line+`"`
	case "macd", "macd_signal", "macd_hist":
		name, settings = "macd", `"fast_period":3,"slow_period":5,"signal_period":4,"output":"`+line+`"`
	}
	return fmt.Sprintf(`{"indicator":{"name":%q,"interval":%q,%s}}`, name, interval, settings)
}

// Work out each line from scratch. Only closed prices enter these calculations.
func mean(prices []float64) float64 {
	var sum float64
	for _, p := range prices {
		sum += p
	}
	return sum / float64(len(prices))
}

func referenceEMA(prices []float64, period int) float64 {
	value := mean(prices[:period])
	for _, p := range prices[period:] {
		value += (p - value) * 2 / float64(period+1)
	}
	return value
}

func referenceRSI(prices []float64) float64 {
	var gain, loss float64
	for i := 1; i < len(prices); i++ {
		change := prices[i] - prices[i-1]
		if i <= 3 { // Average the first three changes, then apply Wilder smoothing.
			gain += max(change, 0) / 3
			loss += max(-change, 0) / 3
		} else {
			gain = (2*gain + max(change, 0)) / 3
			loss = (2*loss + max(-change, 0)) / 3
		}
	}
	if gain+loss == 0 {
		return 0
	}
	return 100 * gain / (gain + loss)
}

func referenceLines(closes []float64) map[string]float64 {
	values := make(map[string]float64)
	n := len(closes)
	if n >= 3 {
		window := closes[n-3:]
		m := mean(window)
		var sumSquares float64
		for _, p := range window {
			sumSquares += (p - m) * (p - m)
		}
		width := 2 * math.Sqrt(sumSquares/3)
		values["lower_band"], values["middle_band"], values["upper_band"] = m-width, m, m+width
		values["sma"], values["ema"] = m, referenceEMA(closes, 3)
	}
	if n >= 4 {
		values["rsi"] = referenceRSI(closes)
		values["roc"] = (closes[n-1]/closes[n-4] - 1) * 100
	}
	// Twelve Data starts the signal from zero at close slow + signal - 2.
	var signal float64
	for count := 5 + 4 - 2; count <= n; count++ {
		diff := referenceEMA(closes[:count], 3) - referenceEMA(closes[:count], 5)
		signal += (diff - signal) * 2 / 5
		values["macd"], values["macd_signal"], values["macd_hist"] = diff, signal, diff-signal
	}
	return values
}

func TestIndicatorsFromClosedCandles(t *testing.T) {
	for interval, step := range map[string]time.Duration{"1min": time.Minute, "5min": 5 * time.Minute, "1h": time.Hour} {
		t.Run(interval, func(t *testing.T) {
			b := newBench(t)
			lines := make(map[string]string)
			// The opening price arms a comparison on each ready line. The close resets it.
			for _, line := range indicatorLines {
				ready := compare(indicatorOperand(line, interval), "gt", `{"value":-1000}`)
				opening := compare(price, "gt", `{"value":150}`)
				r := b.add("EVAL:A", `{"all":[`+opening+","+ready+`]}`)
				lines[r.ID] = line
			}
			closes := []float64{100, 92, 107, 102, 104, 104, 85, 96, 119, 114, 99, 110, 91, 87, 105}
			want := make(map[time.Time]map[string]float64)
			for i := 0; i <= len(closes); i++ {
				at := start.Add(time.Duration(i) * step)
				want[at] = referenceLines(closes[:i])
				b.feed("EVAL:A", at, 200)
				if i < len(closes) {
					b.feed("EVAL:A", at.Add(step-time.Second), closes[i])
				}
			}
			for _, a := range b.all() {
				line := lines[a.RuleID]
				expected, ok := want[a.Triggered][line]
				if !ok || a.Symbol != "EVAL:A" || len(a.Values) != 2 || a.Values["price"] != 200 {
					t.Fatalf("unexpected %s alert at %s: %+v", line, a.Triggered, a)
				}
				for key, got := range a.Values {
					if key != "price" && math.Abs(got-expected) > 1e-8 {
						t.Errorf("%s at %s = %.12g, want %.12g", line, a.Triggered, got, expected)
					}
				}
				delete(want[a.Triggered], line)
			}
			for at, missing := range want {
				if len(missing) > 0 {
					t.Errorf("missing at %s: %v", at, missing)
				}
			}
		})
	}
}

func TestFirstValueAndCrossingAfterEmptyMinutes(t *testing.T) {
	b := newBench(t)
	sma := indicatorOperand("sma", "1min")
	low := b.add("EVAL:A", compare(sma, "lt", `{"value":1}`))
	high := b.add("EVAL:A", compare(sma, "gt", `{"value":95}`))
	cross := b.add("EVAL:A", compare(sma, "crosses_above", `{"value":95}`))
	overtake := b.add("EVAL:A", compare(price, "crosses_above", sma))
	b.feed("EVAL:A", start, 110)
	b.feed("EVAL:A", start.Add(time.Minute), 100)
	b.feed("EVAL:A", start.Add(4*time.Minute), 90)      // minutes 2 and 3 were empty
	b.feed("EVAL:A", start.Add(5*time.Minute), 101, 80) // first SMA = 100
	b.feed("EVAL:A", start.Add(6*time.Minute), 95, 130) // 95 beats the new SMA (90), below the old one
	b.feed("EVAL:A", start.Add(7*time.Minute), 120)     // SMA = 100 again
	if got := b.fired(low); got != "" {
		t.Errorf("missing SMA treated as zero at %q", got)
	}
	if got := b.fired(high); got != "EVAL:A@300 EVAL:A@420" {
		t.Errorf("SMA > 95 fired at %q, want minutes 5 and 7", got)
	}
	if got := b.fired(cross); got != "EVAL:A@420" {
		t.Errorf("SMA crossed 95 at %q, want only minute 7", got)
	}
	if got := b.fired(overtake); got != "EVAL:A@360" {
		t.Errorf("price crossed SMA at %q, want only minute 6", got)
	}
}

func TestLateRuleAndMidCandleRestart(t *testing.T) {
	b := newBench(t)
	for i, p := range []float64{10, 20, 30, 90} {
		b.feed("EVAL:A", start.Add(time.Duration(i)*time.Minute), p)
	}
	sma := indicatorOperand("sma", "1min")
	plain := b.add("EVAL:A", compare(sma, "gt", `{"value":0}`))
	cross := b.add("EVAL:A", compare(sma, "crosses_above", `{"value":30}`))
	b.feed("EVAL:A", start.Add(190*time.Second), 55)
	b.restart()
	b.feed("EVAL:A", start.Add(4*time.Minute), 99)
	// The first alert uses the three pre-rule closes. The next uses the last price before restart.
	checkOneIndicator(t, b, plain.ID, "EVAL:A", 190, 20)
	checkOneIndicator(t, b, cross.ID, "EVAL:A", 240, 35)
}
