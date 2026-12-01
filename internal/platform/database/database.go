package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

func Connect(ctx context.Context, databaseURL string, maxConnections int) (*DB, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	poolConfig.MaxConns = int32(maxConnections)

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{Pool: pool}, nil
}

func (db *DB) Close() {
	db.Pool.Close()
}

func (db *DB) VerifyTenantRLS(ctx context.Context) error {
	var unsafeTables int
	err := db.Pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname IN ('catalog','inventory','sales','billing','tenants','audit')
		  AND c.relkind = 'r'
		  AND c.relname IN (
			'roles','members','invitations','subscriptions','invoices','payment_methods',
			'categories','products','product_variants','warehouses','stock_levels',
			'stock_movements','stock_adjustments','customers','orders','order_items',
			'order_payments','activity_logs','security_events'
		  )
		  AND NOT c.relrowsecurity`).Scan(&unsafeTables)
	if err != nil {
		return fmt.Errorf("verify RLS: %w", err)
	}
	if unsafeTables > 0 {
		return fmt.Errorf("tenant isolation is incomplete: %d tenant tables do not have RLS enabled", unsafeTables)
	}
	return nil
}
