// Package demo keeps a public demo fresh. When DEMO_RESET_DAILY is on, the
// database is wiped once per local day and migrated and seeded again, so
// visitors always find the same believable data whatever the last visitor did.
//
// Never turn it on for a database with real data: Reset drops every table.
package demo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Setup migrates and seeds an empty database.
type Setup func(ctx context.Context) error

// Due reports whether the data was last reset before today in loc
// (or never, which is the case for a database that predates this package).
func Due(ctx context.Context, pool *pgxpool.Pool, loc *time.Location) (bool, error) {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.demo_reset') IS NOT NULL`).Scan(&exists); err != nil {
		return false, err
	}
	if !exists {
		return true, nil
	}
	var last string
	err := pool.QueryRow(ctx, `SELECT to_char(reset_on, 'YYYY-MM-DD') FROM demo_reset WHERE id = 1`).Scan(&last)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return last != Today(loc), nil
}

// Reset drops the public schema, runs setup on the empty database and
// records today's date.
func Reset(ctx context.Context, pool *pgxpool.Pool, loc *time.Location, setup Setup) error {
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		return fmt.Errorf("demo reset: %w", err)
	}
	// Prepared statements cached on open connections point at the dropped tables.
	pool.Reset()
	if err := setup(ctx); err != nil {
		return fmt.Errorf("demo reset: %w", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS demo_reset (id INT PRIMARY KEY, reset_on DATE NOT NULL)`); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `INSERT INTO demo_reset (id, reset_on) VALUES (1, $1::date)
		ON CONFLICT (id) DO UPDATE SET reset_on = EXCLUDED.reset_on`, Today(loc))
	return err
}

// Start runs setup, or a full reset when today's reset is still due, and then
// checks every 30 minutes so a server that stays awake past midnight resets too.
func Start(ctx context.Context, pool *pgxpool.Pool, loc *time.Location, setup Setup, log *slog.Logger) error {
	err := withLock(ctx, pool, func() error {
		due, err := Due(ctx, pool, loc)
		if err != nil {
			return err
		}
		if due {
			log.Info("resetting demo data", "date", Today(loc))
			return Reset(ctx, pool, loc, setup)
		}
		return setup(ctx)
	})
	if err != nil {
		return err
	}
	go func() {
		t := time.NewTicker(30 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := resetIfDue(ctx, pool, loc, setup, log); err != nil {
					log.Error("demo reset", "err", err)
				}
			}
		}
	}()
	return nil
}

func resetIfDue(ctx context.Context, pool *pgxpool.Pool, loc *time.Location, setup Setup, log *slog.Logger) error {
	return withLock(ctx, pool, func() error {
		due, err := Due(ctx, pool, loc)
		if err != nil {
			return err
		}
		if !due {
			return nil
		}
		log.Info("resetting demo data", "date", Today(loc))
		return Reset(ctx, pool, loc, setup)
	})
}

// lockKey identifies the demo reset lock in pg_advisory_lock.
const lockKey = 727_001

// withLock runs fn while holding a Postgres advisory lock, so several servers
// starting at once (a serverless host scales out) reset the database one at a
// time. A server that waits finds the reset already done. The lock sits on its
// own connection because Reset recycles the pool.
func withLock(ctx context.Context, pool *pgxpool.Pool, fn func() error) error {
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig)
	if err != nil {
		return fmt.Errorf("demo lock: %w", err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		return fmt.Errorf("demo lock: %w", err)
	}
	// The lock ends with the connection, so a crash cannot leave it behind.
	return fn()
}

// Today is the local date as YYYY-MM-DD.
func Today(loc *time.Location) string { return time.Now().In(loc).Format("2006-01-02") }
