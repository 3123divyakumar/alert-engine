package twelvedata

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrNoData means the provider explicitly reported missing data for the symbol.
var ErrNoData = errors.New("no data")

func apiCode(data map[string]any) int {
	code, err := strconv.Atoi(fmt.Sprint(data["code"]))
	if err != nil {
		return 0
	}
	return code
}

func hasRateLimit(data map[string]any) bool {
	for _, value := range data {
		if item, ok := value.(map[string]any); ok && apiCode(item) == 429 {
			return true
		}
	}
	return false
}

func (c *Client) apiError(code int, data map[string]any) error {
	if code == 401 || code == 403 {
		return fmt.Errorf("market data access denied (%d); check the API key and plan", code)
	}
	message, _ := data["message"].(string)
	if c.cfg.Key != "" {
		message = strings.ReplaceAll(message, c.cfg.Key, "[redacted]")
	}
	if message == "" {
		message = "check the endpoint and request parameters"
	}
	if (code == 400 || code == 404) && data != nil {
		return fmt.Errorf("%w: %s", ErrNoData, message)
	}
	return fmt.Errorf("market data request failed (%d): %s", code, message)
}
