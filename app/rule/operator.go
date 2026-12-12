package rule

import "strings"

// sides are the two values of a comparison at one moment.
type sides struct{ left, right Value }

func (s sides) known() bool { return s.left.OK && s.right.OK }

// operator compares two operands. before holds the values one step ago: the previous tick or the previous candle.
type operator struct {
	name string
	doc  string
	test func(before, now sides) bool
}

// operators is the only place an operator is defined. The parser and the API description read this list.
var operators = []operator{
	{"gt", "left is above right", holds(above)},
	{"gte", "left is above or equal to right", holds(not(below))},
	{"lt", "left is below right", holds(below)},
	{"lte", "left is below or equal to right", holds(not(above))},
	{"crosses_above", "left was at or below right one step ago and is above it now", starts(above)},
	{"crosses_below", "left was at or above right one step ago and is below it now", starts(below)},
}

func above(left, right float64) bool { return left > right }
func below(left, right float64) bool { return left < right }

func not(compare func(left, right float64) bool) func(left, right float64) bool {
	return func(left, right float64) bool { return !compare(left, right) }
}

// holds is true whenever the comparison is true now.
func holds(compare func(left, right float64) bool) func(before, now sides) bool {
	return func(_, now sides) bool {
		return now.known() && compare(now.left.V, now.right.V)
	}
}

// starts is true only at the step where the comparison turns true. Without a step before, nothing can cross.
func starts(compare func(left, right float64) bool) func(before, now sides) bool {
	return func(before, now sides) bool {
		return before.known() && now.known() &&
			!compare(before.left.V, before.right.V) && compare(now.left.V, now.right.V)
	}
}

func findOperator(name string) (operator, bool) {
	for _, op := range operators {
		if op.name == name {
			return op, true
		}
	}
	return operator{}, false
}

func operatorNames() string {
	names := make([]string, len(operators))
	for i, op := range operators {
		names[i] = op.name
	}
	return strings.Join(names, ", ")
}
