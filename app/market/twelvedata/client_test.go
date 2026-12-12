package twelvedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition did not become true")
		}
		time.Sleep(time.Millisecond)
	}
}

func restServer(t *testing.T, limit int, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "apikey test-key" || strings.Contains(r.URL.String(), "test-key") {
			t.Error("incorrect authentication")
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return NewClient(Config{RESTURL: srv.URL, Key: "test-key", CreditsPerMinute: limit}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func reply(t *testing.T, w http.ResponseWriter, data any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(data); err != nil {
		t.Error(err)
	}
}

func seriesReply(t *testing.T, w http.ResponseWriter, symbols []string) {
	result := map[string]any{}
	for _, s := range symbols {
		if strings.HasPrefix(s, "BAD") {
			result[s] = map[string]any{"status": "error", "code": 404, "message": "missing " + s}
			if len(symbols) == 1 {
				w.WriteHeader(404)
			}
			continue
		}
		result[s] = map[string]any{
			"meta":   map[string]string{"type": "ETF", "exchange_timezone": "America/New_York"},
			"values": []any{map[string]any{"datetime": "2026-12-11", "close": "1.25", "volume": 12, "ignored": "bad"}, map[string]string{"datetime": "2026-12-10", "close": "0"}},
		}
	}
	if len(symbols) == 1 {
		reply(t, w, result[symbols[0]])
		return
	}
	reply(t, w, result)
}

func TestBatchAndShare(t *testing.T) {
	calls := make(chan string, 5)
	release := make(chan struct{})
	c := restServer(t, 0, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("interval") != "1day" {
			t.Error(q)
		}
		symbols := q.Get("symbol")
		calls <- symbols
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		seriesReply(t, w, strings.Split(symbols, ","))
	})
	query := url.Values{"interval": {"1day"}}
	ask := func(ctx context.Context, symbols ...string) <-chan map[string]Series {
		result := make(chan map[string]Series, 1)
		go func() { result <- c.Series(ctx, "time_series", query, symbols) }()
		return result
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := ask(ctx, "B", "A", "B")
	b := ask(t.Context(), "C", "B")
	select {
	case got := <-calls:
		if got != "A,B,C" {
			t.Errorf("symbols %s", got)
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("no batch")
	}
	late := ask(t.Context(), "B")
	eventually(t, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		for k, r := range c.outstanding {
			if k.symbol == "B" && r.callers == 3 {
				return true
			}
		}
		return false
	})
	cancel()
	if !errors.Is((<-a)["B"].Err, context.Canceled) {
		t.Error("caller should have left")
	}
	close(release)
	for _, res := range []map[string]Series{<-b, <-late} {
		if res["B"].Err != nil || len(res["B"].Rows) != 2 {
			t.Errorf("shared request failed: %+v", res)
		}
	}
	if len(calls) != 0 || c.Credits().Total != 1 || query.Has("symbol") {
		t.Fatal("duplicate request or mutated query")
	}
}

func TestSeries(t *testing.T) {
	c := restServer(t, 0, func(w http.ResponseWriter, r *http.Request) {
		symbols := strings.Split(r.URL.Query().Get("symbol"), ",")
		if len(symbols) > 120 || !slices.IsSorted(symbols) {
			t.Error("unexpected batch", symbols)
		}
		seriesReply(t, w, symbols)
	})
	for _, symbols := range [][]string{{"A"}, {"BAD"}, {"A", "BAD", "B"}, {"BAD", "BAD2"}} {
		result := c.Series(t.Context(), "rsi", nil, symbols)
		for _, symbol := range symbols {
			s := result[symbol]
			if strings.HasPrefix(symbol, "BAD") {
				if !errors.Is(s.Err, ErrNoData) || !strings.Contains(s.Err.Error(), symbol) {
					t.Error(s.Err)
				}
			} else if s.Err != nil || s.Type != "ETF" || s.Timezone != "America/New_York" || len(s.Rows) != 2 || s.Rows[0].Time != "2026-12-11" || s.Rows[0].Values["close"] != 1.25 || s.Rows[0].Values["volume"] != 12 || len(s.Rows[0].Values) != 2 {
				t.Errorf("%+v", s)
			}
		}
	}
	symbols := make([]string, 241)
	for i := range symbols {
		symbols[i] = fmt.Sprint(i)
	}
	result := c.Series(t.Context(), "time_series", nil, symbols)
	if len(result) != 241 || c.Credits().Total != 7 {
		t.Fatal(len(result), c.Credits())
	}
	for _, s := range result {
		if s.Err != nil {
			t.Fatal(s.Err)
		}
	}
}

func TestObjectRetries(t *testing.T) {
	var attempts atomic.Int32
	c := restServer(t, 0, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/retry":
			if attempts.Add(1) < 3 {
				w.WriteHeader(503)
				return
			}
			reply(t, w, map[string]int64{"large": 9007199254740993})
		case "/plain":
			http.NotFound(w, r)
		case "/fail":
			w.WriteHeader(500)
		default:
			w.WriteHeader(403)
			reply(t, w, map[string]string{"message": "test-key"})
		}
	})
	obj, err := c.Object(t.Context(), "retry", nil)
	if err != nil || obj["large"] != json.Number("9007199254740993") || c.Credits().Total != 3 {
		t.Fatal(obj, err, c.Credits())
	}
	for _, endpoint := range []string{"fail", "plain", "auth"} {
		_, err := c.Object(t.Context(), endpoint, nil)
		if err == nil || errors.Is(err, ErrNoData) || strings.Contains(err.Error(), "test-key") {
			t.Fatal(err)
		}
	}
	if c.Credits().Total != 8 {
		t.Fatal(c.Credits())
	}
}

func fakeMinute(c *Client) func() {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	c.budget.now = func() time.Time { return now }
	return func() {
		b := c.budget
		b.mu.Lock()
		now = now.Truncate(time.Minute).Add(61 * time.Second)
		b.wake()
		b.mu.Unlock()
	}
}

func TestRateLimit(t *testing.T) {
	for _, mode := range []string{"http", "body", "left"} {
		t.Run(mode, func(t *testing.T) {
			var count atomic.Int32
			c := restServer(t, 0, func(w http.ResponseWriter, r *http.Request) {
				if count.Add(1) == 1 {
					switch mode {
					case "http":
						w.WriteHeader(429)
						return
					case "body":
						reply(t, w, map[string]int{"code": 429})
						return
					case "left":
						w.Header().Set("api-credits-left", "0")
						w.Header().Set("api-credits-used", "610")
					}
				}
				reply(t, w, map[string]bool{"ok": true})
			})
			advance := fakeMinute(c)
			done := make(chan error, 2)
			ask := func() { _, err := c.Object(t.Context(), "earnings", nil); done <- err }
			go ask()
			eventually(t, func() bool { return !c.Credits().PausedUntil.IsZero() })
			go ask()
			want := 2
			if mode == "left" {
				want = 1
			}
			eventually(t, func() bool { return c.Credits().Waiting == want })
			if count.Load() != 1 {
				t.Fatal(count.Load())
			}
			advance()
			for range 2 {
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			if int(count.Load()) != want+1 || c.Credits().Used != want {
				t.Fatal(c.Credits())
			}
		})
	}
}

func TestBudgetOrderAndCancellation(t *testing.T) {
	order := make(chan string, 4)
	c := restServer(t, 1, func(w http.ResponseWriter, r *http.Request) {
		order <- r.URL.Path
		reply(t, w, map[string]bool{"ok": true})
	})
	advance := fakeMinute(c)
	if _, err := c.Object(t.Context(), "first", nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 3)
	for i, name := range []string{"second", "cancel", "third"} {
		callCtx := t.Context()
		if name == "cancel" {
			callCtx = ctx
		}
		go func() { _, err := c.Object(callCtx, name, nil); done <- err }()
		eventually(t, func() bool { return c.Credits().Waiting == i+1 })
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for range 2 {
		advance()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"/first", "/second", "/third"} {
		if got := <-order; got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
}

func TestConcurrencyLimit(t *testing.T) {
	hold := make(chan struct{})
	var active, peak atomic.Int32
	c := restServer(t, 0, func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		for prior := peak.Load(); n > prior; prior = peak.Load() {
			if peak.CompareAndSwap(prior, n) {
				break
			}
		}
		select {
		case <-hold:
			reply(t, w, map[string]bool{"ok": true})
		case <-r.Context().Done():
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 12)
	for range 12 {
		go func() {
			_, err := c.Object(ctx, "statistics", nil)
			done <- err
		}()
	}
	eventually(t, func() bool { return active.Load() == 8 && c.Credits().Waiting == 4 })
	close(hold)
	for range 12 {
		if err := receive(t, done); err != nil {
			t.Fatal(err)
		}
	}
	if peak.Load() != 8 {
		t.Fatal(peak.Load())
	}
}

func TestLastSeriesCallerLeaves(t *testing.T) {
	c := restServer(t, 1, func(w http.ResponseWriter, r *http.Request) {
		seriesReply(t, w, []string{"A"})
	})
	advance := fakeMinute(c)
	ask := func(ctx context.Context) error { return c.Series(ctx, "sma", nil, []string{"A"})["A"].Err }
	if err := ask(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- ask(ctx) }()
	eventually(t, func() bool { return c.Credits().Waiting == 1 })
	cancel()
	if err := receive(t, done); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	eventually(t, func() bool { return c.Credits().Waiting == 0 })
	advance()
	if err := ask(t.Context()); err != nil || c.Credits().Total != 2 {
		t.Fatal(err, c.Credits())
	}
}

func TestPatientWorkLeavesRoomForLiveHistory(t *testing.T) {
	c := restServer(t, 12, func(w http.ResponseWriter, r *http.Request) { reply(t, w, map[string]bool{"ok": true}) })
	advance := fakeMinute(c)
	patient := c.Patient()
	done := make(chan error, 20)
	for range 15 {
		go func() { _, err := patient.Object(t.Context(), "earnings", nil); done <- err }()
	}
	eventually(t, func() bool { return c.Credits().Used == 10 && c.Credits().Waiting == 5 }) // it leaves a sixth of the minute
	for range 2 {
		if _, err := c.Object(t.Context(), "time_series", nil); err != nil { // does not stand behind the five
			t.Fatal(err)
		}
	}
	if got := c.Credits(); got.Used != 12 || got.Waiting != 5 {
		t.Fatalf("%+v, want the whole minute used and the patient ones still waiting", got)
	}
	advance()
	for range 15 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestLongRepliesHoldFewerSymbols(t *testing.T) {
	var largest atomic.Int32
	c := restServer(t, 0, func(w http.ResponseWriter, r *http.Request) {
		symbols := strings.Split(r.URL.Query().Get("symbol"), ",")
		largest.Store(max(largest.Load(), int32(len(symbols))))
		seriesReply(t, w, symbols)
	})
	symbols := make([]string, 30)
	for i := range symbols {
		symbols[i] = fmt.Sprintf("S%d", i)
	}
	for rows, want := range map[string]int32{"5000": 7, "300": 30} {
		largest.Store(0)
		if got := c.Series(t.Context(), "time_series", url.Values{"outputsize": {rows}}, symbols); len(got) != len(symbols) {
			t.Fatalf("got %d series", len(got))
		}
		if largest.Load() != want {
			t.Errorf("%s rows: up to %d symbols in one call, want %d", rows, largest.Load(), want)
		}
	}
}
