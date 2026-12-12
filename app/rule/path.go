package rule

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// InvalidError says which part of a rule is wrong and how to fix it.
type InvalidError struct {
	Path   string // such as "condition.all[1].left.indicator.interval"
	Reason string
}

func (e *InvalidError) Error() string { return e.Path + ": " + e.Reason }

// path is the place in the JSON that is being read, so an error can name it exactly.
type path string

func (p path) key(name string) path { return path(string(p) + "." + name) }
func (p path) index(i int) path     { return path(fmt.Sprintf("%s[%d]", p, i)) }

func (p path) errorf(format string, args ...any) error {
	return &InvalidError{Path: string(p), Reason: fmt.Sprintf(format, args...)}
}

// object reads a JSON object into its parts.
func (p path) object(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil || parts == nil {
		return nil, p.errorf("must be an object, got %s", short(raw))
	}
	return parts, nil
}

// text reads a JSON string.
func (p path) text(raw json.RawMessage) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || isNull(raw) {
		return "", p.errorf("must be a string, got %s", short(raw))
	}
	return s, nil
}

// required reads a text that must be there.
func (p path) required(parts map[string]json.RawMessage, name, example string) (string, error) {
	if isNull(parts[name]) {
		return "", p.key(name).errorf("is required, such as %s", example)
	}
	return p.key(name).text(parts[name])
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// short shows the start of a JSON value in an error.
func short(raw json.RawMessage) string {
	const limit = 60
	s := strings.Join(strings.Fields(string(raw)), " ")
	if s == "" {
		return "nothing"
	}
	if len(s) > limit {
		return s[:limit] + "..."
	}
	return s
}

// syntaxReason explains broken JSON in plain words.
func syntaxReason(err error) string {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		return fmt.Sprintf("is not valid JSON: %s (at byte %d)", syntax, syntax.Offset)
	}
	return "is not a JSON object: " + err.Error()
}
