package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/config"
)

func environment(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadUsesDefaultsWhenVariablesAreUnset(t *testing.T) {
	cfg, err := config.Load(environment(nil))

	require.NoError(t, err)
	require.Equal(t, config.Config{
		DatabaseURL: "postgres://scheduling:scheduling@db:5432/scheduling?sslmode=disable",
		HTTPAddr:    ":8080",
		MinRest:     8 * time.Hour,
	}, cfg)
}

func TestLoadReadsEveryVariable(t *testing.T) {
	cfg, err := config.Load(environment(map[string]string{
		"DATABASE_URL": "postgres://u:p@localhost:5433/other?sslmode=disable",
		"HTTP_ADDR":    ":9090",
		"MIN_REST":     "2h30m",
	}))

	require.NoError(t, err)
	require.Equal(t, config.Config{
		DatabaseURL: "postgres://u:p@localhost:5433/other?sslmode=disable",
		HTTPAddr:    ":9090",
		MinRest:     150 * time.Minute,
	}, cfg)
}

func TestLoadAcceptsZeroMinRest(t *testing.T) {
	cfg, err := config.Load(environment(map[string]string{"MIN_REST": "0s"}))

	require.NoError(t, err)
	require.Zero(t, cfg.MinRest)
}

func TestLoadRejectsInvalidMinRest(t *testing.T) {
	for _, value := range []string{"8", "eight hours", "-1h"} {
		t.Run(value, func(t *testing.T) {
			_, err := config.Load(environment(map[string]string{"MIN_REST": value}))

			require.ErrorContains(t, err, "MIN_REST")
			require.ErrorContains(t, err, value)
		})
	}
}
