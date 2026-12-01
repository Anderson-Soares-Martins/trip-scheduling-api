package clock_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/clock"
)

func TestFixedAlwaysReturnsTheSameInstant(t *testing.T) {
	instant := time.Date(2026, 12, 1, 15, 30, 0, 0, time.UTC)
	var c clock.Clock = clock.Fixed{T: instant}

	require.Equal(t, instant, c.Now())
	require.Equal(t, instant, c.Now())
}

func TestRealReturnsTheCurrentInstant(t *testing.T) {
	var c clock.Clock = clock.Real{}

	require.WithinDuration(t, time.Now(), c.Now(), time.Second)
}
