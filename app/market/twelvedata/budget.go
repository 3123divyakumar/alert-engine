package twelvedata

import (
	"container/list"
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

const maxConcurrent = 8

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
	queue  list.List
}

func (c *Client) Credits() Credits {
	b := &c.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refresh()
	stats := b.stats
	stats.Waiting = b.queue.Len()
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

// Only the head of the queue waits on the clock. Others wake when they reach it.
func (b *budget) wake() {
	if head := b.queue.Front(); head != nil {
		select {
		case head.Value.(chan struct{}) <- struct{}{}:
		default:
		}
	}
}

func (b *budget) acquire(ctx context.Context) (time.Time, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := make(chan struct{}, 1)
	entry := b.queue.PushBack(turn)
	defer func() { b.queue.Remove(entry); b.wake() }()
	for {
		if err := ctx.Err(); err != nil {
			return time.Time{}, err
		}
		var tick <-chan time.Time
		if b.queue.Front() == entry && b.active < maxConcurrent {
			now := b.refresh()
			until := b.stats.PausedUntil
			if b.stats.Used >= b.stats.Limit && until.IsZero() {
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
