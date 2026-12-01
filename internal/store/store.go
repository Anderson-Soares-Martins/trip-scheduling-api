package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

type Tx struct {
	tx pgx.Tx
}

func (s *Store) InTx(ctx context.Context, fn func(Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(Tx{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func (s *Store) LoadReferences(ctx context.Context) (domain.References, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT 'garage', code, id, NULL, NULL FROM garages
		UNION ALL
		SELECT 'terminal', code, NULL, city, timezone FROM terminals`)
	if err != nil {
		return domain.References{}, fmt.Errorf("load garages and terminals: %w", err)
	}
	defer rows.Close()

	refs := domain.References{Garages: map[string]domain.Garage{}, Terminals: map[string]domain.Terminal{}}
	for rows.Next() {
		var (
			kind, code     string
			id             *int64
			city, timezone *string
		)
		if err := rows.Scan(&kind, &code, &id, &city, &timezone); err != nil {
			return domain.References{}, fmt.Errorf("scan garage or terminal: %w", err)
		}
		if kind == "garage" {
			refs.Garages[code] = domain.Garage{ID: *id, Code: code}
			continue
		}
		location, err := time.LoadLocation(*timezone)
		if err != nil {
			return domain.References{}, fmt.Errorf("load timezone %q of terminal %s: %w", *timezone, code, err)
		}
		refs.Terminals[code] = domain.Terminal{Code: code, City: *city, Location: location}
	}
	if err := rows.Err(); err != nil {
		return domain.References{}, fmt.Errorf("read garages and terminals: %w", err)
	}
	return refs, nil
}
