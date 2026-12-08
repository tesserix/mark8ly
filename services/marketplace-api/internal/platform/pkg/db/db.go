// Package db opens a GORM connection to Postgres with retry.
package db

import (
	shared "github.com/mark8ly/marketplace-api/pkg/db"
	"gorm.io/gorm"
)

// Open dials Postgres with exponential-ish backoff (10 attempts).
// Returns the GORM DB or the last error.
func Open(dsn string) (*gorm.DB, error) {
	return shared.Open(dsn)
}
