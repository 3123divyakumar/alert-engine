// Package twelvedata shares the provider's REST budget and streams live prices.
package twelvedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Key              string
	RESTURL          string
	WebSocketURL     string
	CreditsPerMinute int
	MaxSymbols       int
}

type Client struct {
	cfg    Config
	log    *slog.Logger
	http   *http.Client
	budget *budget
	line   *line

	mu          sync.Mutex
	collecting  map[queryKey]*batch
	outstanding map[seriesKey]*request
}

func NewClient(cfg Config, log *slog.Logger) *Client {
	if cfg.RESTURL == "" {
		cfg.RESTURL = "https://api.twelvedata.com"
	}
	if cfg.CreditsPerMinute <= 0 {
		cfg.CreditsPerMinute = 600
	}
	if log == nil {
		log = slog.Default()
	}
	credits := newBudget(cfg.CreditsPerMinute)
	return &Client{
		cfg: cfg, log: log,
		http: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		budget:      credits,
		line:        &credits.urgent,
		collecting:  make(map[queryKey]*batch),
		outstanding: make(map[seriesKey]*request),
	}
}

// Patient is a client for work that can wait. It shares the credits, but c always goes first.
func (c *Client) Patient() *Client {
	return &Client{
		cfg: c.cfg, log: c.log, http: c.http, budget: c.budget, line: &c.budget.patient,
		collecting:  make(map[queryKey]*batch),
		outstanding: make(map[seriesKey]*request),
	}
}

// Object preserves JSON numbers, including integers larger than 2^53.
func (c *Client) Object(ctx context.Context, endpoint string, query url.Values) (map[string]any, error) {
	return c.fetch(ctx, endpoint, query, false)
}

func (c *Client) fetch(ctx context.Context, endpoint string, query url.Values, multi bool) (map[string]any, error) {
	target := strings.TrimRight(c.cfg.RESTURL, "/") + "/" + strings.TrimLeft(endpoint, "/") + "?" + query.Encode()
	for failures := 0; ; {
		minute, err := c.budget.acquire(ctx, c.line)
		if err != nil {
			return nil, err
		}
		res := c.attempt(ctx, target, multi)
		c.budget.release(minute, res.used, res.exhausted || res.limited)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if res.limited {
			c.log.Warn("provider rate limit reached, waiting for the next minute")
			continue
		}
		if !res.retry || failures == 2 {
			return res.data, res.err
		}
		failures++
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(failures) * 100 * time.Millisecond):
		}
	}
}

type response struct {
	data                      map[string]any
	used                      int
	exhausted, limited, retry bool
	err                       error
}

func (c *Client) attempt(ctx context.Context, target string, multi bool) response {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return response{err: errors.New("invalid request URL; check RESTURL and endpoint")}
	}
	req.Header.Set("Authorization", "apikey "+c.cfg.Key)
	resp, err := c.http.Do(req)
	if err != nil {
		return response{retry: true, err: fmt.Errorf("market data request failed: %w", err)}
	}
	res := response{exhausted: resp.Header.Get("api-credits-left") == "0"}
	if used, err := strconv.Atoi(resp.Header.Get("api-credits-used")); err == nil {
		res.used = used
	}

	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	err = decoder.Decode(&res.data)
	if err == nil {
		if end := decoder.Decode(new(any)); end != io.EOF {
			err = errors.New("trailing data in response")
		}
	}
	if closeErr := resp.Body.Close(); err == nil {
		err = closeErr
	}

	code := resp.StatusCode
	if code >= 200 && code < 300 {
		if err != nil || res.data == nil {
			res.err = errors.New("expected a JSON object from the market data endpoint")
			res.retry = true
			return res
		}
		code = apiCode(res.data)
	}
	if code == 429 || apiCode(res.data) == 429 || (multi && hasRateLimit(res.data)) {
		res.limited = true
	} else if code >= 400 || resp.StatusCode >= 300 || res.data["status"] == "error" {
		res.retry = code >= 500
		res.err = c.apiError(code, res.data)
		res.data = nil
	}
	return res
}
