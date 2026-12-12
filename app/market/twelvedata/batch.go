package twelvedata

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	batchSize  = 120    // symbols the provider takes in one call
	batchRows  = 36_000 // rows we take in one reply: a small host must be able to hold it
	collectFor = 40 * time.Millisecond
)

type queryKey struct{ endpoint, settings string }
type seriesKey struct {
	queryKey
	symbol string
}

// A request stays indexed from collection through delivery, including credit waits.
type request struct {
	batch   *batch
	done    chan struct{}
	callers int
	result  Series
}

type batch struct {
	key     queryKey
	query   url.Values
	entries map[string]*request
	size    int // symbols that fit
	waiters int
	ctx     context.Context
	cancel  context.CancelFunc
	timer   *time.Timer
}

// Series shares read-only rows with concurrent callers for the same series.
func (c *Client) Series(ctx context.Context, endpoint string, query url.Values, symbols []string) map[string]Series {
	params := make(url.Values, len(query)+1)
	maps.Copy(params, query)
	params.Del("symbol")
	key := queryKey{endpoint, params.Encode()}
	results := make(map[string]Series, len(symbols))
	pending := make(map[string]*request, len(symbols))
	c.mu.Lock()
	for _, symbol := range symbols {
		if _, exists := pending[symbol]; exists {
			continue
		}
		if err := ctx.Err(); err != nil {
			results[symbol] = Series{Err: err}
			continue
		}
		k := seriesKey{key, symbol}
		r := c.outstanding[k]
		if r == nil {
			b := c.collect(key, params)
			r = &request{batch: b, done: make(chan struct{})}
			b.entries[symbol] = r
			c.outstanding[k] = r
			if len(b.entries) == b.size {
				c.dispatch(b)
			}
		}
		r.callers++
		r.batch.waiters++
		pending[symbol] = r
	}
	c.mu.Unlock()
	for symbol, r := range pending {
		select {
		case <-r.done:
			results[symbol] = r.result
		case <-ctx.Done():
			c.withdraw(key, pending)
			for s := range pending {
				results[s] = Series{Err: ctx.Err()}
			}
			return results
		}
		delete(pending, symbol)
	}
	return results
}

func (c *Client) collect(key queryKey, params url.Values) *batch {
	if current := c.collecting[key]; current != nil {
		return current
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &batch{
		key: key, query: make(url.Values, len(params)+1),
		ctx: ctx, cancel: cancel, entries: make(map[string]*request), size: batchSize,
	}
	if rows, err := strconv.Atoi(params.Get("outputsize")); err == nil && rows > 0 {
		b.size = max(1, min(batchSize, batchRows/rows))
	}
	for k, values := range params {
		b.query[k] = slices.Clone(values)
	}
	c.collecting[key] = b
	b.timer = time.AfterFunc(collectFor, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.collecting[key] == b {
			c.dispatch(b)
		}
	})
	return b
}

// Cancel a shared call only after the last interested caller has left.
func (c *Client) withdraw(key queryKey, pending map[string]*request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for symbol, r := range pending {
		r.callers--
		b := r.batch
		if r.callers == 0 && c.collecting[key] == b {
			delete(b.entries, symbol)
			delete(c.outstanding, seriesKey{key, symbol})
		}
		b.waiters--
		if b.waiters > 0 {
			continue
		}
		b.cancel()
		if c.collecting[key] == b {
			b.timer.Stop()
			delete(c.collecting, key)
		}
		for s, item := range b.entries {
			k := seriesKey{key, s}
			if c.outstanding[k] == item {
				delete(c.outstanding, k)
			}
		}
	}
}

// dispatch freezes the batch while c.mu is held.
func (c *Client) dispatch(b *batch) {
	b.timer.Stop()
	delete(c.collecting, b.key)
	go func() {
		defer b.cancel()
		symbols := slices.Sorted(maps.Keys(b.entries))
		b.query.Set("symbol", strings.Join(symbols, ","))
		data, err := c.fetch(b.ctx, b.key.endpoint, b.query, len(symbols) > 1)
		for _, symbol := range symbols {
			r := b.entries[symbol]
			r.result = Series{Err: err}
			if err == nil {
				item := data
				if len(symbols) > 1 {
					item, _ = data[symbol].(map[string]any)
				}
				r.result = c.decodeSeries(item)
			}
			c.mu.Lock()
			k := seriesKey{b.key, symbol}
			if c.outstanding[k] == r {
				delete(c.outstanding, k)
			}
			close(r.done)
			c.mu.Unlock()
		}
	}()
}
