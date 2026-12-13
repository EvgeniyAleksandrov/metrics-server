package config

import (
	"fmt"
	"time"
)

func parseJSONDuration(value string) (int, error) {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse duration %q: %w", value, err)
	}
	if duration%time.Second != 0 {
		return 0, fmt.Errorf("duration %q must be a whole number of seconds", value)
	}

	return int(duration / time.Second), nil
}
