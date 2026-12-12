package engine

import (
	"slices"
	"sync"
	"time"
)

// Speed measures how long ticks take from their arrival until their alerts are saved and can be read.
type Speed struct {
	mu     sync.Mutex
	counts [len(speedSteps) + 1]uint64
	total  uint64
	worst  time.Duration
}

var speedSteps = [...]time.Duration{
	1 * time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond,
	100 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second, 5 * time.Second,
}

// SpeedReport gives the measurements in milliseconds. A percentile is the upper end of the step it falls in.
type SpeedReport struct {
	Count   uint64  `json:"count"`
	Half    float64 `json:"p50_ms"`
	Slowest float64 `json:"p99_ms"`
	Worst   float64 `json:"max_ms"`
}

func (s *Speed) add(took time.Duration) {
	step, _ := slices.BinarySearch(speedSteps[:], took)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[step]++
	s.total++
	s.worst = max(s.worst, took)
}

func (s *Speed) report() SpeedReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return SpeedReport{Count: s.total, Half: s.percentile(50), Slowest: s.percentile(99), Worst: milliseconds(s.worst)}
}

func (s *Speed) percentile(p uint64) float64 {
	var sum uint64
	for step, count := range s.counts {
		if sum += count; sum*100 >= s.total*p && s.total > 0 {
			if step < len(speedSteps) {
				return milliseconds(min(speedSteps[step], s.worst))
			}
			break
		}
	}
	return milliseconds(s.worst)
}

func milliseconds(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
