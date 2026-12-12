package rule

import (
	"encoding/json"
	"testing"
)

func TestFieldPaths(t *testing.T) {
	statistics := `{"meta": {"symbol": "AAPL"}, "statistics": {"valuations_metrics": {"trailing_pe": 38.02, "as_text": "12.5", "none": null, "word": "high"}}}`
	earnings := `{"earnings": [{"surprise_prc": 6.06}, {"surprise_prc": -3}]}`
	cases := []struct {
		endpoint, path, reply string
		want                  Value
	}{
		{"statistics", "valuations_metrics.trailing_pe", statistics, Known(38.02)},
		{"statistics", "statistics.valuations_metrics.trailing_pe", statistics, Known(38.02)},
		{"statistics", "valuations_metrics.as_text", statistics, Known(12.5)},
		{"statistics", "valuations_metrics.none", statistics, Value{}},
		{"statistics", "valuations_metrics.word", statistics, Value{}},
		{"statistics", "valuations_metrics", statistics, Value{}},
		{"statistics", "valuations_metrics.trailing_pe.deeper", statistics, Value{}},
		{"earnings", "earnings.0.surprise_prc", earnings, Known(6.06)},
		{"earnings", "earnings.1.surprise_prc", earnings, Known(-3)},
		{"earnings", "0.surprise_prc", earnings, Known(6.06)},
		{"earnings", "earnings.2.surprise_prc", earnings, Value{}},
		{"earnings", "earnings.-1.surprise_prc", earnings, Value{}},
		{"income_statement/consolidated", "income_statement.0.sales", `{"income_statement": [{"sales": 478834000000}]}`, Known(478834000000)},
		{"statistics", "valuations_metrics.trailing_pe", ``, Value{}},
	}
	for _, c := range cases {
		body, _ := json.Marshal(c.endpoint + "." + c.path)
		operand, err := parseField(body, "field")
		if err != nil {
			t.Fatal(err)
		}
		if got := operand.(Field).find(json.RawMessage(c.reply)); got != c.want {
			t.Errorf("%s in %s is %+v, want %+v", operand.Key(), c.reply, got, c.want)
		}
	}
}
