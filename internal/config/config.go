package config

import (
	"fmt"
	"time"
)

type Config struct {
	DatabaseURL string
	HTTPAddr    string
	MinRest     time.Duration
}

func Load(getenv func(string) string) (Config, error) {
	rawMinRest := valueOr(getenv("MIN_REST"), "8h")
	minRest, err := time.ParseDuration(rawMinRest)
	if err != nil {
		return Config{}, fmt.Errorf("MIN_REST inválido %q: use uma duração como 8h ou 7h30m", rawMinRest)
	}
	if minRest < 0 {
		return Config{}, fmt.Errorf("MIN_REST inválido %q: não pode ser negativo", rawMinRest)
	}

	return Config{
		DatabaseURL: valueOr(getenv("DATABASE_URL"), "postgres://escala:escala@db:5432/escala?sslmode=disable"),
		HTTPAddr:    valueOr(getenv("HTTP_ADDR"), ":8080"),
		MinRest:     minRest,
	}, nil
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
