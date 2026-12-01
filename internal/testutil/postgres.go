package testutil

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"escala-viagens/migrations"
)

const postgresImage = "postgres:16-alpine"

var shared *pgxpool.Pool

func Main(m *testing.M) int {
	flag.Parse()
	if testing.Short() {
		return m.Run()
	}

	ctx := context.Background()
	container, err := postgres.Run(ctx, postgresImage,
		postgres.WithDatabase("escala"),
		postgres.WithUsername("escala"),
		postgres.WithPassword("escala"),
		postgres.BasicWaitStrategies(),
	)
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintln(os.Stderr, "encerrar postgres de teste:", err)
		}
	}()
	if err != nil {
		fmt.Fprintln(os.Stderr, "subir postgres de teste:", err)
		return 1
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, "ler endereço do postgres de teste:", err)
		return 1
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "conectar no postgres de teste:", err)
		return 1
	}
	defer pool.Close()

	if _, err := migrations.Up(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	shared = pool
	return m.Run()
}

func DB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("teste de integração: precisa de Docker e roda só sem -short")
	}
	if shared == nil {
		t.Fatal("o TestMain do pacote precisa chamar testutil.Main")
	}
	Truncate(t, shared)
	return shared
}

func Truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `TRUNCATE trips, drivers, vehicles, garages RESTART IDENTITY`)
	require.NoError(t, err)
}

func Reseed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	seed, err := fs.ReadFile(migrations.FS, "0002_seed.sql")
	require.NoError(t, err)

	_, err = pool.Exec(t.Context(), `TRUNCATE trips, drivers, vehicles, garages, terminals RESTART IDENTITY`)
	require.NoError(t, err)
	_, err = pool.Exec(t.Context(), string(seed))
	require.NoError(t, err)
}
