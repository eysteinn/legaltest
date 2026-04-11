package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // register pgx driver for database/sql
)

// Open returns a *sql.DB configured for the application.
func Open(databaseURL string) (*sql.DB, error) {
	return OpenWithRetry(context.Background(), databaseURL, 1, 0)
}

// OpenWithRetry connects and pings, retrying when the DB or Docker DNS is not ready yet (common in Compose).
func OpenWithRetry(ctx context.Context, databaseURL string, attempts int, delay time.Duration) (*sql.DB, error) {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
		db, err := sql.Open("pgx", databaseURL)
		if err != nil {
			lastErr = err
			log.Printf("database: open attempt %d/%d: %v", attempt, attempts, err)
			continue
		}
		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(30 * time.Minute)
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = db.PingContext(pingCtx)
		cancel()
		if err == nil {
			if attempt > 1 {
				log.Printf("database: ready after %d attempt(s)", attempt)
			}
			return db, nil
		}
		_ = db.Close()
		lastErr = err
		log.Printf("database: ping attempt %d/%d: %v", attempt, attempts, err)
	}
	return nil, fmt.Errorf("database: %w", lastErr)
}
