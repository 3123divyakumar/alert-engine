package indicator

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// Settings converts JSON parameters into canonical query values.
func (s Spec) Settings(given map[string]any) (Params, error) {
	p := make(Params, len(s.Params))
	for _, param := range s.Params {
		p[param.Name] = param.Default
	}
	for _, name := range slices.Sorted(maps.Keys(given)) {
		if _, ok := p[name]; !ok {
			if len(p) == 0 {
				return nil, fmt.Errorf("unknown parameter %q; %s takes no parameters", name, s.Name)
			}
			return nil, fmt.Errorf("unknown parameter %q; use %s", name, strings.Join(slices.Sorted(maps.Keys(p)), ", "))
		}
	}
	for _, param := range s.Params {
		if v, ok := given[param.Name]; ok {
			value, err := param.parse(v)
			if err != nil {
				return nil, err
			}
			p[param.Name] = value
		}
	}
	return p, nil
}

func (p Param) parse(v any) (string, error) {
	var want string
	switch p.Type {
	case "bool":
		if b, ok := v.(bool); ok {
			return strconv.FormatBool(b), nil
		}
		want = "true or false"
	case "string":
		if s, ok := v.(string); ok {
			for _, choice := range p.Choices {
				if strings.EqualFold(choice, s) {
					return choice, nil
				}
			}
		}
		want = "one of " + strings.Join(p.Choices, ", ")
	case "int", "float":
		want = "a finite number"
		if p.Type == "int" {
			want = "a whole number"
		}
		switch {
		case p.Min != nil && p.Max != nil:
			want += fmt.Sprintf(" from %g to %g", *p.Min, *p.Max)
		case p.Min != nil:
			want += fmt.Sprintf(" at least %g", *p.Min)
		case p.Max != nil:
			want += fmt.Sprintf(" at most %g", *p.Max)
		}
		n, ok := v.(json.Number)
		if f, isFloat := v.(float64); isFloat {
			n, ok = json.Number(strconv.FormatFloat(f, 'g', -1, 64)), true
		}
		if !ok {
			break
		}
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || (p.Min != nil && f < *p.Min) || (p.Max != nil && f > *p.Max) {
			break
		}
		if p.Type == "float" {
			return strconv.FormatFloat(f, 'f', -1, 64), nil
		}
		// Reject fractional JSON numbers even if rounding to float64 hid the fraction.
		if exact, ok := new(big.Rat).SetString(n.String()); ok && exact.IsInt() && exact.Num().IsInt64() {
			return exact.Num().String(), nil
		}
	}
	if s, ok := v.(string); ok {
		v = strconv.Quote(s)
	}
	return "", fmt.Errorf("%s must be %s, got %v", p.Name, want, v)
}
