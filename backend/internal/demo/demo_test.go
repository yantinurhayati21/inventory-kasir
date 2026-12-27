package demo

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration tests")
	}
	if !strings.Contains(url, "test") {
		t.Fatal("refusing to wipe a database whose URL does not contain \"test\"")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func count(t *testing.T, pool *pgxpool.Pool, sql string) int {
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestResetWipesYesterdaysDataAndSeedsAgain(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	loc := time.FixedZone("WIB", 7*3600)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}

	seeds := 0
	setup := func(ctx context.Context) error {
		seeds++
		_, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS notes (body TEXT); INSERT INTO notes VALUES ('seeded')`)
		return err
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// A database that never had a reset is due.
	if due, err := Due(ctx, pool, loc); err != nil || !due {
		t.Fatalf("fresh database: due=%v err=%v, want due", due, err)
	}
	if err := Start(ctx, pool, loc, setup, log); err != nil {
		t.Fatal(err)
	}
	if got := count(t, pool, `SELECT count(*) FROM notes`); got != 1 {
		t.Fatalf("after first start: %d notes, want 1", got)
	}

	// A visitor adds data; a restart on the same day keeps it.
	if _, err := pool.Exec(ctx, `INSERT INTO notes VALUES ('visitor')`); err != nil {
		t.Fatal(err)
	}
	if due, _ := Due(ctx, pool, loc); due {
		t.Fatal("reset is due again on the same day")
	}

	// The next day the visitor's data is gone and the seed is back.
	if _, err := pool.Exec(ctx, `UPDATE demo_reset SET reset_on = reset_on - 1`); err != nil {
		t.Fatal(err)
	}
	if err := Start(ctx, pool, loc, setup, log); err != nil {
		t.Fatal(err)
	}
	if got := count(t, pool, `SELECT count(*) FROM notes`); got != 1 {
		t.Fatalf("after the next day's start: %d notes, want 1 (the seed only)", got)
	}
	if seeds != 2 {
		t.Fatalf("setup ran %d times, want 2", seeds)
	}
	if due, _ := Due(ctx, pool, loc); due {
		t.Fatal("still due after the reset")
	}
}

// Several servers starting at the same moment (a serverless host scales out)
// must not run the reset on top of each other.
func TestConcurrentStartsResetOneAtATime(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool := testPool(t)
	loc := time.FixedZone("WIB", 7*3600)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	// Not idempotent on purpose: a second setup running alongside the first fails.
	setup := func(ctx context.Context) error {
		if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS slow (id INT)`); err != nil {
			return err
		}
		time.Sleep(300 * time.Millisecond)
		_, err := pool.Exec(ctx, `CREATE TYPE mood AS ENUM ('ok')`)
		if err != nil && strings.Contains(err.Error(), "already exists") {
			return nil
		}
		return err
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	const n = 5
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() { errs <- Start(ctx, pool, loc, setup, log) }()
	}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent start: %v", err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM demo_reset`); got != 1 {
		t.Fatalf("demo_reset rows = %d, want 1", got)
	}
}
