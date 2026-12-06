// Package postgres exposes the production PostgreSQL storage adapter as a
// stable public construction surface. Hosts that embed accountant_engine can
// build the adapter through this package instead of importing the adapter's
// implementation package directly.
package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"
)

// Adapter is the production PostgreSQL storage adapter.
type Adapter = enginepostgres.Adapter

// New connects to PostgreSQL, runs migrations, seeds currencies, and returns
// an initialized adapter.
func New(ctx context.Context, connectionString string) (*Adapter, error) {
	return enginepostgres.New(ctx, connectionString)
}

// NewWithPool wraps an existing pgxpool.Pool in an adapter.
func NewWithPool(pool *pgxpool.Pool) *Adapter {
	return enginepostgres.NewWithPool(pool)
}

// EnsureSchema applies the engine schema migrations to an existing pool.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return enginepostgres.EnsureSchema(ctx, pool)
}
