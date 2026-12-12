package rule

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Field is a company number: an endpoint of the API and the path to the number in its reply.
type Field struct {
	Endpoint string   // "earnings"
	Path     []string // "earnings", "0", "surprise_prc"; a number is a place in a list
}

// Key is the field as the trader wrote it.
func (f Field) Key() string { return f.Endpoint + "." + strings.Join(f.Path, ".") }

// Load reads the number as it is today, which counts for every candle.
func (f Field) Load(ctx context.Context, data DailyData, symbols []string) map[string]Column {
	columns := make(map[string]Column, len(symbols))
	for symbol, facts := range data.Facts(ctx, f.Endpoint, symbols) {
		columns[symbol] = Column{Always: f.find(facts.Reply), Err: facts.Err}
	}
	return columns
}

// find follows the path in a reply. Most replies hold their numbers under the endpoint's own name, which a trader may leave out:
// "statistics.valuations_metrics.trailing_pe", but also "earnings.earnings.0.surprise_prc".
func (f Field) find(reply json.RawMessage) Value {
	own, _, _ := strings.Cut(f.Endpoint, "/")
	if v := number(descend(reply, append([]string{own}, f.Path...))); v.OK {
		return v
	}
	return number(descend(reply, f.Path))
}

// descend walks down a JSON value by keys and places in lists. It returns nothing when a step does not exist.
func descend(raw json.RawMessage, steps []string) json.RawMessage {
	for _, step := range steps {
		var parts map[string]json.RawMessage
		if json.Unmarshal(raw, &parts) == nil {
			raw = parts[step]
			continue
		}
		var list []json.RawMessage
		place, err := strconv.Atoi(step)
		if err != nil || json.Unmarshal(raw, &list) != nil || place < 0 || place >= len(list) {
			return nil
		}
		raw = list[place]
	}
	return raw
}

// number reads a JSON number, also one written as text, as the API sometimes does.
func number(raw json.RawMessage) Value {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		text = string(raw)
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return Value{}
	}
	return Known(v)
}

// fieldEndpoints are the API's endpoints that describe one symbol. A new one is added here and nowhere else.
var fieldEndpoints = []string{
	"statistics", "earnings", "income_statement", "balance_sheet", "cash_flow",
	"income_statement/consolidated", "balance_sheet/consolidated", "cash_flow/consolidated",
	"dividends", "splits", "profile", "key_executives", "market_cap", "quote", "price", "eod",
	"earnings_estimate", "revenue_estimate", "eps_trend", "eps_revisions", "growth_estimates",
	"recommendations", "price_target", "analyst_ratings/light", "analyst_ratings/us_equities",
	"insider_transactions", "institutional_holders", "fund_holders", "direct_holders",
	"etfs/world", "etfs/world/summary", "etfs/world/performance", "etfs/world/risk", "etfs/world/composition",
	"mutual_funds/world", "mutual_funds/world/summary", "mutual_funds/world/performance", "mutual_funds/world/risk",
	"mutual_funds/world/ratings", "mutual_funds/world/composition", "mutual_funds/world/purchase_info",
	"mutual_funds/world/sustainability",
}

var fieldOperand = operandKind{
	name: "field",
	doc: "a company number: the API's endpoint, then the path in its reply, joined by dots. A number in the path is a place in a list, " +
		"0 being the first (the latest report). When the path does not exist for a symbol, every comparison with it is false. Endpoints: " +
		strings.Join(fieldEndpoints, ", ") + ".",
	schema: map[string]any{
		"type":     "string",
		"examples": []any{"statistics.valuations_metrics.trailing_pe", "earnings.earnings.0.surprise_prc"},
	},
	parse: parseField,
}

func parseField(raw json.RawMessage, at path) (Operand, error) {
	text, err := at.text(raw)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(text, ".")
	if len(parts) < 2 || slices.Contains(parts, "") {
		return nil, at.errorf("%q must be an endpoint and a path joined by dots, such as \"statistics.valuations_metrics.trailing_pe\"", text)
	}
	if !slices.Contains(fieldEndpoints, parts[0]) {
		return nil, at.errorf("%q is not an endpoint with company numbers; use one of %s", parts[0], strings.Join(fieldEndpoints, ", "))
	}
	return Field{Endpoint: parts[0], Path: parts[1:]}, nil
}
