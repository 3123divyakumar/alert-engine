package indicator

import (
	"fmt"
	"math"
	"strconv"
)

// Keep chronological order so a replay sums exactly the same terms in the same order.
type window []float64

func (w *window) push(x float64) bool {
	if len(*w) < cap(*w) {
		*w = append(*w, x)
	} else {
		copy(*w, (*w)[1:])
		(*w)[len(*w)-1] = x
	}
	return len(*w) == cap(*w)
}

func (w window) mean() float64 {
	var sum float64
	for _, x := range w {
		sum += x
	}
	return sum / float64(len(w))
}

func movingAverage(p Params) (step, error) {
	w := make(window, 0, period(p))
	return func(x float64, lines map[string]float64) bool {
		if !w.push(x) {
			return false
		}
		lines["sma"] = w.mean()
		return true
	}, nil
}

func bands(p Params) (step, error) {
	if p["ma_type"] != "SMA" {
		return nil, fmt.Errorf("ma_type %s is not available on live rules; use SMA", p["ma_type"])
	}
	sd, err := strconv.ParseFloat(p["sd"], 64)
	if err != nil {
		return nil, fmt.Errorf("invalid sd: %w", err)
	}
	w := make(window, 0, period(p))
	return func(x float64, lines map[string]float64) bool {
		if !w.push(x) {
			return false
		}
		mean := w.mean()
		var squares float64
		for _, price := range w {
			delta := price - mean
			squares += delta * delta
		}
		width := sd * math.Sqrt(squares/float64(len(w)))
		lines["middle_band"] = mean
		lines["upper_band"] = mean + width
		lines["lower_band"] = mean - width
		return true
	}, nil
}

func rateOfChange(p Params) (step, error) {
	history := make([]float64, period(p))
	next := 0
	return func(x float64, lines map[string]float64) bool {
		old := history[next]
		history[next] = x
		next = (next + 1) % len(history)
		if old == 0 {
			return false
		}
		lines["roc"] = (x/old - 1) * 100
		return true
	}, nil
}
