package twelvedata

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
)

type Series struct {
	Type     string
	Timezone string
	Rows     []Row
	Err      error
}

type Row struct {
	Time   string
	Values map[string]float64
}

func (c *Client) decodeSeries(data map[string]any) Series {
	if code := apiCode(data); code >= 400 || data["status"] == "error" {
		return Series{Err: c.apiError(code, data)}
	}
	raw, ok := data["values"].([]any)
	if !ok {
		return Series{Err: errors.New("series response missing values")}
	}
	meta, _ := data["meta"].(map[string]any)
	var s Series
	s.Type, _ = meta["type"].(string)
	s.Timezone, _ = meta["exchange_timezone"].(string)
	s.Rows = make([]Row, 0, len(raw))
	for _, value := range raw {
		fields, _ := value.(map[string]any)
		date, _ := fields["datetime"].(string)
		if date == "" {
			return Series{Err: errors.New("series row missing datetime")}
		}
		row := Row{Time: date, Values: make(map[string]float64, len(fields)-1)}
		for key, v := range fields {
			if key == "datetime" {
				continue
			}
			var text string
			switch n := v.(type) {
			case string:
				text = n
			case json.Number:
				text = n.String()
			default:
				continue
			}
			x, err := strconv.ParseFloat(text, 64)
			if err == nil && !math.IsNaN(x) && !math.IsInf(x, 0) {
				row.Values[key] = x
			}
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}
