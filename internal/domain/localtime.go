package domain

import (
	"errors"
	"time"
)

const LocalLayout = "2006-01-02T15:04:05"

var (
	ErrLocalTimeHasOffset = errors.New("local time must not carry an offset")
	ErrLocalTimeFormat    = errors.New("local time must use the format " + LocalLayout)
)

func ParseLocal(value string, location *time.Location) (time.Time, error) {
	if len(value) == len(LocalLayout) {
		if parsed, err := time.ParseInLocation(LocalLayout, value, location); err == nil {
			return parsed, nil
		}
	}
	if _, err := time.Parse(time.RFC3339, value); err == nil {
		return time.Time{}, ErrLocalTimeHasOffset
	}
	return time.Time{}, ErrLocalTimeFormat
}
