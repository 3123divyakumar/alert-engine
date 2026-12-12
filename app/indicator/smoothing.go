package indicator

type ema struct {
	period     int
	count      int
	sum, value float64
}

func (e *ema) add(x float64) {
	e.count++
	if e.count <= e.period {
		e.sum += x
		e.value = e.sum / float64(e.count)
		return
	}
	e.value += 2 / float64(e.period+1) * (x - e.value)
}

func exponentialAverage(p Params) (step, error) {
	e := ema{period: period(p)}
	return func(x float64, lines map[string]float64) bool {
		e.add(x)
		if e.count < e.period {
			return false
		}
		lines["ema"] = e.value
		return true
	}, nil
}

func convergence(p Params) (step, error) {
	fast := ema{period: p.integer("fast_period")}
	slow := ema{period: p.integer("slow_period")}
	signalPeriod := p.integer("signal_period")
	first := max(fast.period, slow.period) + max(signalPeriod-2, 0)
	var signal float64
	return func(x float64, lines map[string]float64) bool {
		fast.add(x)
		slow.add(x)
		if fast.count < first {
			return false
		}
		macd := fast.value - slow.value
		// The provider starts the signal at zero on the first visible candle.
		signal += 2 / float64(signalPeriod+1) * (macd - signal)
		lines["macd"] = macd
		lines["macd_signal"] = signal
		lines["macd_hist"] = macd - signal
		return true
	}, nil
}

func relativeStrength(p Params) (step, error) {
	n := period(p)
	count := 0
	var previous, gain, loss float64
	return func(x float64, lines map[string]float64) bool {
		change := x - previous
		previous = x
		count++
		if count == 1 {
			return false
		}
		up, down := max(change, 0), max(-change, 0)
		if count <= n+1 {
			gain += up
			loss += down
			if count <= n {
				return false
			}
			gain /= float64(n)
			loss /= float64(n)
		} else {
			gain = (gain*float64(n-1) + up) / float64(n)
			loss = (loss*float64(n-1) + down) / float64(n)
		}
		lines["rsi"] = 0
		if gain+loss != 0 {
			lines["rsi"] = 100 * gain / (gain + loss)
		}
		return true
	}, nil
}
