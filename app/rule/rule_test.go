package rule

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func parse(t *testing.T, body string) (*Rule, error) {
	t.Helper()
	return New("trader", []byte(body), time.Unix(1_800_000_000, 0))
}

// wrap puts a condition in an otherwise correct rule.
func wrap(condition string) string {
	return `{"name": "test", "symbols": ["EUR/USD"], "condition": ` + condition + `}`
}

func TestInvalidRulesNameThePartToFix(t *testing.T) {
	const price = `{"price": {}}`
	cases := map[string]struct{ body, path, reason string }{
		"broken JSON":          {`{"name": `, "body", "not valid JSON"},
		"not an object":        {`[1, 2]`, "body", "must be an object"},
		"no symbols":           {`{"name": "a", "condition": {}}`, "symbols", "is required"},
		"empty symbols":        {`{"symbols": [], "condition": {}}`, "symbols", "at least one"},
		"symbols as text":      {`{"symbols": "AAPL", "condition": {}}`, "symbols", "must be a list"},
		"empty symbol":         {`{"symbols": ["AAPL", " "], "condition": {}}`, "symbols[1]", "is not a symbol"},
		"symbol with a comma":  {`{"symbols": ["AAPL,MSFT"], "condition": {}}`, "symbols[0]", "is not a symbol"},
		"symbol as number":     {`{"symbols": [5], "condition": {}}`, "symbols[0]", "must be a string"},
		"name as number":       {`{"name": 5, "symbols": ["A"], "condition": {"left": {"price": {}}, "op": "gt", "right": {"value": 1}}}`, "name", "must be a string"},
		"no condition":         {`{"symbols": ["AAPL"]}`, "condition", "is required"},
		"condition as text":    {wrap(`"price > 5"`), "condition", "must be an object"},
		"empty condition":      {wrap(`{}`), "condition.left", "is required"},
		"unknown group":        {wrap(`{"not": []}`), "condition.not", "is not known"},
		"group and comparison": {wrap(`{"all": [], "op": "gt"}`), "condition", "mixes"},
		"two groups":           {wrap(`{"all": [], "any": []}`), "condition", "mixes"},
		"empty group":          {wrap(`{"all": []}`), "condition.all", "at least one"},
		"group not a list":     {wrap(`{"any": {}}`), "condition.any", "must be a list"},
		"missing left":         {wrap(`{"op": "gt", "right": {"value": 1}}`), "condition.left", "is required"},
		"missing right":        {wrap(`{"left": ` + price + `, "op": "gt"}`), "condition.right", "is required"},
		"null right":           {wrap(`{"left": ` + price + `, "op": "gt", "right": null}`), "condition.right", "is required"},
		"missing op":           {wrap(`{"left": ` + price + `, "right": {"value": 1}}`), "condition.op", "is required"},
		"unknown op":           {wrap(`{"left": ` + price + `, "op": "between", "right": {"value": 1}}`), "condition.op", `"between" is not an operator; use one of gt`},
		"unknown operand":      {wrap(`{"left": {"vibes": {}}, "op": "gt", "right": {"value": 1}}`), "condition.left", `"vibes" is not an operand`},
		"two operands in one":  {wrap(`{"left": {"price": {}, "value": 1}, "op": "gt", "right": {"value": 1}}`), "condition.left", "exactly one"},
		"value as text":        {wrap(`{"left": ` + price + `, "op": "gt", "right": {"value": "1"}}`), "condition.right.value", "must be a number"},
		"value too big":        {wrap(`{"left": ` + price + `, "op": "gt", "right": {"value": 1e999}}`), "condition.right.value", "must be a number"},
		"price with settings":  {wrap(`{"left": {"price": {"field": "bid"}}, "op": "gt", "right": {"value": 1}}`), "condition.left.price.field", "is not known"},
		"deep in the tree": {wrap(`{"all": [{"any": [{"left": ` + price + `, "op": "gt", "right": {"value": 1}}, {"left": {"indicator": {"name": "rsi", "interval": "13min"}}, "op": "lt", "right": {"value": 1}}]}]}`),
			"condition.all[0].any[1].left.indicator.interval", `interval "13min" is not supported`},
		"no indicator name":      {wrap(`{"left": {"indicator": {"interval": "5min"}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator.name", "is required"},
		"unknown indicator":      {wrap(`{"left": {"indicator": {"name": "rsx", "interval": "5min"}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator.name", "is not an indicator"},
		"no interval":            {wrap(`{"left": {"indicator": {"name": "rsi"}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator.interval", "is required"},
		"bad period":             {wrap(`{"left": {"indicator": {"name": "rsi", "interval": "5min", "time_period": 0}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator", "time_period must be a whole number"},
		"unknown setting":        {wrap(`{"left": {"indicator": {"name": "rsi", "interval": "5min", "period": 14}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator", "time_period"},
		"unknown line":           {wrap(`{"left": {"indicator": {"name": "macd", "interval": "5min", "output": "sig"}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator.output", "macd_signal"},
		"not a live indicator":   {wrap(`{"left": {"indicator": {"name": "adx", "interval": "5min"}}, "op": "lt", "right": {"value": 1}}`), "condition.left.indicator", "rsi"},
		"field without a path":   {wrap(`{"left": {"field": "statistics"}, "op": "lt", "right": {"value": 1}}`), "condition.left.field", "joined by dots"},
		"field without endpoint": {wrap(`{"left": {"field": "vibes.pe"}, "op": "lt", "right": {"value": 1}}`), "condition.left.field", "is not an endpoint"},
		"live and daily": {wrap(`{"all": [{"left": {"indicator": {"name": "rsi", "interval": "5min"}}, "op": "lt", "right": {"value": 1}}, {"left": {"indicator": {"name": "rsi", "interval": "1day"}}, "op": "lt", "right": {"value": 1}}]}`),
			"condition", "make two rules"},
		"daily rule on an eval symbol": {`{"symbols": ["AAPL", "EVAL:A"], "condition": {"left": {"field": "earnings.earnings.0.eps_actual"}, "op": "lt", "right": {"value": 1}}}`, "symbols[1]", "has no daily data"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := parse(t, c.body)
			var invalid *InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("got %v, want an InvalidError", err)
			}
			if invalid.Path != c.path || !strings.Contains(invalid.Reason, c.reason) {
				t.Fatalf("got %q, want path %q and a reason with %q", err, c.path, c.reason)
			}
		})
	}
}

func TestValidRules(t *testing.T) {
	cases := map[string]struct {
		body string
		kind Kind
		keys string
		name string
	}{
		"price only": {`{"symbols": ["eur/usd", "EUR/USD", "EVAL:a"], "condition": {"left": {"price": {}}, "op": "crosses_above", "right": {"value": 1.085}}}`,
			Live, "price", "price crosses_above 1.085"},
		"the task's example": {`{"name": "EUR/USD above 1.085 with low RSI", "symbols": ["EUR/USD"], "condition": {"all": [
			{"left": {"price": {}}, "op": "crosses_above", "right": {"value": 1.085}},
			{"left": {"indicator": {"name": "rsi", "interval": "5min", "time_period": 14}}, "op": "lt", "right": {"value": 40}}]}}`,
			Live, "price rsi(5min,time_period=14)", "EUR/USD above 1.085 with low RSI"},
		"company numbers": {`{"symbols": ["AAPL"], "condition": {"any": [{"left": {"field": "earnings.earnings.0.eps_actual"}, "op": "gt", "right": {"field": "earnings.earnings.0.eps_estimate"}},
			{"all": [{"left": {"price": {}}, "op": "lt", "right": {"indicator": {"name": "sma", "interval": "1day", "time_period": 20}}}]}]}}`,
			Daily, "earnings.earnings.0.eps_actual earnings.earnings.0.eps_estimate price sma(1day,time_period=20)",
			"earnings.earnings.0.eps_actual gt earnings.earnings.0.eps_estimate or (price lt sma(1day,time_period=20))"},
		"default settings and a named line": {`{"symbols": ["BTC/USD"], "condition": {"left": {"indicator": {"name": "macd", "interval": "1h"}}, "op": "crosses_above", "right": {"indicator": {"name": "macd", "interval": "1h", "output": "macd_signal"}}}}`,
			Live, "macd(1h,fast_period=12,signal_period=9,slow_period=26) macd(1h,fast_period=12,signal_period=9,slow_period=26).macd_signal",
			"macd(1h,fast_period=12,signal_period=9,slow_period=26) crosses_above macd(1h,fast_period=12,signal_period=9,slow_period=26).macd_signal"},
		"any indicator of the API in daily rules": {`{"symbols": ["AAPL"], "condition": {"left": {"indicator": {"name": "adx", "interval": "1day"}}, "op": "gt", "right": {"value": 25}}}`,
			Daily, "adx(1day,time_period=14)", "adx(1day,time_period=14) gt 25"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r, err := parse(t, c.body)
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, o := range Operands(r.Tree) {
				keys = append(keys, o.Key())
			}
			if got := strings.Join(keys, " "); got != c.keys || r.Kind != c.kind || r.Name != c.name {
				t.Errorf("got %s rule %q reading %q\nwant %s rule %q reading %q", r.Kind, r.Name, got, c.kind, c.name, c.keys)
			}
		})
	}
	r, _ := parse(t, cases["price only"].body)
	if got := strings.Join(r.Symbols, " "); got != "EUR/USD EVAL:a" {
		t.Errorf("symbols are %q, want them in capitals, each once, eval symbols untouched", got)
	}
}

// TestOperators checks every operator on rising, equal and falling values, and that nothing is true without a value.
func TestOperators(t *testing.T) {
	const below, equal, over = 9.0, 10.0, 11.0 // the left side, compared with 10
	cases := []struct {
		op           string
		before, now  float64
		holds, first bool // with and without a step before
	}{
		{"gt", over, over, true, true}, {"gt", over, equal, false, false}, {"gt", over, below, false, false},
		{"gte", below, equal, true, true}, {"gte", below, over, true, true}, {"gte", over, below, false, false},
		{"lt", below, below, true, true}, {"lt", below, equal, false, false}, {"lt", below, over, false, false},
		{"lte", over, equal, true, true}, {"lte", over, below, true, true}, {"lte", below, over, false, false},
		{"crosses_above", below, over, true, false}, {"crosses_above", equal, over, true, false},
		{"crosses_above", below, equal, false, false}, {"crosses_above", over, over, false, false}, {"crosses_above", over, below, false, false},
		{"crosses_below", over, below, true, false}, {"crosses_below", equal, below, true, false},
		{"crosses_below", over, equal, false, false}, {"crosses_below", below, below, false, false}, {"crosses_below", below, over, false, false},
	}
	for _, c := range cases {
		r, err := parse(t, wrap(`{"left": {"price": {}}, "op": "`+c.op+`", "right": {"value": 10}}`))
		if err != nil {
			t.Fatal(err)
		}
		check := r.Tree.Bind(func(Operand) int { return 0 })
		if got := check(Frame{Known(c.before)}, Frame{Known(c.now)}); got != c.holds {
			t.Errorf("%v then %v %s 10 is %v, want %v", c.before, c.now, c.op, got, c.holds)
		}
		if got := check(nil, Frame{Known(c.now)}); got != c.first {
			t.Errorf("%v as the first price, %s 10 is %v, want %v", c.now, c.op, got, c.first)
		}
		if check(Frame{Known(c.before)}, Frame{{}}) {
			t.Errorf("%s is true although the value does not exist", c.op)
		}
	}
}

// TestNestedCrossing is the case where stopping early would lose a crossing if comparisons kept their own history.
func TestNestedCrossing(t *testing.T) {
	r, err := parse(t, wrap(`{"all": [{"left": {"price": {}}, "op": "gt", "right": {"value": 10}},
		{"any": [{"left": {"price": {}}, "op": "crosses_above", "right": {"value": 10}}, {"left": {"value": 3}, "op": "crosses_below", "right": {"price": {}}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	check := r.Tree.Bind(func(Operand) int { return 0 })
	prices := []float64{9, 11, 12, 10, 10.5}
	want := []bool{false, true, false, false, true}
	var before Frame
	for i, price := range prices {
		now := Frame{Known(price)}
		if got := check(before, now); got != want[i] {
			t.Errorf("step %d, price %v: %v, want %v", i, price, got, want[i])
		}
		before = now
	}
}

func TestSavedRuleMeansTheSame(t *testing.T) {
	r, err := parse(t, wrap(`{"left": {"price": {}}, "op": "gt", "right": {"value": 1}}`))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := r.encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != r.ID || again.User != r.User || again.Kind != r.Kind || again.Tree.String() != r.Tree.String() || !again.Created.Equal(r.Created) {
		t.Errorf("got %+v, want %+v", again, r)
	}
}

func TestIDsSortByTime(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	first, second, later := newID("r_", now), newID("r_", now), newID("r_", now.Add(time.Millisecond))
	if first == second || first >= later || second >= later {
		t.Errorf("ids %s, %s and %s must differ and the last must sort after the others", first, second, later)
	}
}
