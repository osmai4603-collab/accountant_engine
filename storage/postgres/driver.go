package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	publicapplication "github.com/osmai4603-collab/accounting_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/storage"
)

var (
	ErrDriverNotInitialized = errors.New("postgres: driver is not initialized")
	ErrNotImplemented       = errors.New("postgres: operation not implemented")
)

// Driver manages the PostgreSQL connection pool and transaction lifecycle.
type Driver struct {
	pool     *pgxpool.Pool
	observer publicapplication.Observer
}

// DriverOption configures the pgxpool used by a Driver at construction time.
// Options are applied to a config produced by pgxpool.ParseConfig, so DSN
// settings remain the source of truth and explicit options override them.
type DriverOption func(*pgxpool.Config)

// WithMaxConns sets the maximum number of open connections in the pool.
func WithMaxConns(n int32) DriverOption {
	return func(config *pgxpool.Config) { config.MaxConns = n }
}

// WithMinConns sets the minimum number of idle connections kept in the pool.
func WithMinConns(n int32) DriverOption {
	return func(config *pgxpool.Config) { config.MinConns = n }
}

// NewDriver connects to PostgreSQL, verifies connectivity, applies pending migrations,
// seeds the currency registry, and returns a live Driver.
func NewDriver(ctx context.Context, connectionString string) (*Driver, error) {
	return NewDriverWithOptions(ctx, connectionString)
}

// NewDriverWithOptions is NewDriver with explicit pgxpool tuning. It is an
// additive constructor: NewDriver keeps its original signature for API
// compatibility with existing embedders.
func NewDriverWithOptions(ctx context.Context, connectionString string, opts ...DriverOption) (*Driver, error) {
	config, err := pgxpool.ParseConfig(connectionString)
	if err != nil {
		return nil, err
	}
	// pgx v5 already defaults to cached prepared statements; pinning the mode
	// keeps a DSN-level default_query_exec_mode override from silently
	// disabling round-trip reductions in production.
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement
	for _, opt := range opts {
		if opt != nil {
			opt(config)
		}
	}
	if config.MaxConns < 0 || config.MinConns < 0 ||
		(config.MaxConns > 0 && config.MinConns > config.MaxConns) {
		return nil, errors.New("postgres: invalid pool connection limits")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	if err := seedCurrencyRegistry(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return NewDriverWithPool(pool), nil
}

// NewDriverWithPool wraps an existing pgxpool.Pool.
func NewDriverWithPool(pool *pgxpool.Pool) *Driver {
	return &Driver{pool: pool, observer: publicapplication.NoopObserver{}}
}

// SetObserver installs an optional operational Observer. Passing nil restores
// the no-op default. The setter is additive and does not change existing
// constructor signatures.
func (d *Driver) SetObserver(observer publicapplication.Observer) {
	if d == nil {
		return
	}
	if observer == nil {
		d.observer = publicapplication.NoopObserver{}
		return
	}
	d.observer = observer
}

// Observer returns the currently installed Observer.
func (d *Driver) Observer() publicapplication.Observer {
	if d == nil || d.observer == nil {
		return publicapplication.NoopObserver{}
	}
	return d.observer
}

// EnsureSchema executes all pending migrations up to the latest version.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return MigrateUp(ctx, pool)
}

// Pool returns the underlying connection pool.
func (d *Driver) Pool() *pgxpool.Pool {
	if d == nil {
		return nil
	}
	return d.pool
}

// Ping verifies database connectivity.
func (d *Driver) Ping(ctx context.Context) error {
	if d == nil || d.pool == nil {
		return ErrDriverNotInitialized
	}
	return d.pool.Ping(ctx)
}

// Close releases the connection pool resources.
func (d *Driver) Close() {
	if d != nil && d.pool != nil {
		d.pool.Close()
	}
}

// seedCurrencyRegistry initializes ISO 4217 currencies from the engine's types package.
func seedCurrencyRegistry(ctx context.Context, pool *pgxpool.Pool) error {
	currencies := types.AllCurrencies()
	if len(currencies) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, c := range currencies {
		batch.Queue(`INSERT INTO currencies(code, numeric_code, name, minor_units)
			VALUES($1, $2, $3, $4)
			ON CONFLICT(code) DO UPDATE SET
				numeric_code=EXCLUDED.numeric_code,
				name=EXCLUDED.name,
				minor_units=EXCLUDED.minor_units`,
			c.Code, c.NumericCode, c.Name, c.MinorUnit)
	}
	results := pool.SendBatch(ctx, batch)
	defer results.Close()
	for range currencies {
		if _, err := results.Exec(); err != nil {
			return err
		}
	}
	return results.Close()
}

// Capabilities declares the production capabilities guaranteed by PostgreSQL.
func (d *Driver) Capabilities() storage.AdapterCapabilities {
	return storage.AdapterCapabilities{
		AdapterName:            "postgres",
		ContractVersion:        storage.StorageContractVersion,
		AdapterVersion:         "postgres/production",
		SupportsRepeatableRead: true,
		SupportsSerializable:   true,
		EnforcesForeignKeys:    true,
		GuaranteesDurability:   true,
		SupportsSavepoints:     false,
		DetectsDeadlocks:       true,
	}
}

func nullableString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func defaultTime(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value
}
