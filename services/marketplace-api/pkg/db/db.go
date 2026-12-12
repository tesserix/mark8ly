// Package db opens a GORM connection to Postgres with retry.
package db

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open dials Postgres with exponential-ish backoff (10 attempts).
// Returns the GORM DB or the last error.
func Open(dsn string) (*gorm.DB, error) {
	limit, configErr := parsePoolLimit(os.Getenv("DB_MAX_OPEN_CONNS"))
	if configErr != nil {
		return nil, configErr
	}
	var db *gorm.DB
	var err error
	for attempt := 1; attempt <= 10; attempt++ {
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
		if err == nil {
			if limit > 0 {
				pool, poolErr := db.DB()
				if poolErr != nil {
					return nil, fmt.Errorf("db: connection pool: %w", poolErr)
				}
				pool.SetMaxOpenConns(limit)
				pool.SetMaxIdleConns(min(2, limit))
				pool.SetConnMaxIdleTime(5 * time.Minute)
				pool.SetConnMaxLifetime(30 * time.Minute)
			}
			return db, nil
		}
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	return nil, fmt.Errorf("db: open after 10 attempts: %w", err)
}

func parsePoolLimit(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 || limit > 20 {
		return 0, fmt.Errorf("DB_MAX_OPEN_CONNS must be an integer between 1 and 20")
	}
	return limit, nil
}
