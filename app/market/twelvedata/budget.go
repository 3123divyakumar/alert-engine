package twelvedata

import (
	"container/list"
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

const maxConcurrent = 8

// line is a queue for credits. The urgent line goes first; the patient one also leaves it some credits of every minute and some
// calls side by side, so that a thousand daily rules never hold up the history that live rules wait for.
type line struct {
	waiting list.List
	credits int // it leaves to the other line
	calls   int // it leaves to the other line
}

type Credits struct {
	Used        int
	Limit       int
	Total       uint64
	Waiting     int
	PausedUntil time.Time
}

type budget struct {
	mu     sync.Mutex
	now    func() time.Time
	minute time.Time
	stats  Credits
	active int

	urgent, patient line
}

func newBudget(limit int) *budget {
	return &budget{now: time.Now, stats: Credits{Limit: limit}, patient: line{credits: limit / 6, calls: 2}}
}

func (c *Client) Credits() Credits {
	b := c.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refresh()
	stats := b.stats
	stats.Waiting = b.urgent.waiting.Len() + b.patient.waiting.Len()
	if stats.Used >= stats.Limit && stats.PausedUntil.IsZero() {
		stats.PausedUntil = b.minute.Add(time.Minute)
	}
	return stats
}

func (b *budget) refresh() time.Time {
	now := b.now()
	minute := now.Truncate(time.Minute)
	if !minute.Equal(b.minute) {
		b.minute = minute
		b.stats.Used = 0
	}
	if !now.Before(b.stats.PausedUntil) {
		b.stats.PausedUntil = time.Time{}
	}
	return now
}

// Only the head of each line waits on the clock. Others wake when they reach it.
func (b *budget) wake() {
	for _, l := range []*line{&b.urgent, &b.patient} {
		if head := l.waiting.Front(); head != nil {
			select {
			case head.Value.(chan struct{}) <- struct{}{}:
			default:
			}
		}
	}
}

func (b *budget) acquire(ctx context.Context, l *line) (time.Time, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := make(chan struct{}, 1)
	entry := l.waiting.PushBack(turn)
	defer func() { l.waiting.Remove(entry); b.wake() }()
	for {
		if err := ctx.Err(); err != nil {
			return time.Time{}, err
		}
		var tick <-chan time.Time
		if l.waiting.Front() == entry && b.active < maxConcurrent-l.calls {
			now := b.refresh()
			until := b.stats.PausedUntil
			if b.stats.Used >= b.stats.Limit-l.credits && until.IsZero() {
				until = b.minute.Add(time.Minute)
			}
			if until.IsZero() {
				b.active++
				b.stats.Used++
				b.stats.Total++
				return b.minute, nil
			}
			tick = time.After(until.Sub(now))
		}
		b.mu.Unlock()
		select {
		case <-turn:
		case <-tick:
		case <-ctx.Done():
		}
		b.mu.Lock()
	}
}

func (b *budget) release(startMinute time.Time, used int, pause bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active--
	b.refresh()
	// A late response cannot spend credits from the next minute.
	if startMinute.Equal(b.minute) {
		b.stats.Used = max(b.stats.Used, used)
		if pause && b.stats.PausedUntil.IsZero() {
			b.stats.PausedUntil = b.minute.Add(time.Minute + rand.N(500*time.Millisecond))
		}
	}
	b.wake()
}
