package store

import (
	"database/sql"
	_ "github.com/mattn/go-sqlite3"
	"fmt"
)

// Store wraps a SQLite database connection and provides CRUD operations.
type Store struct {
	db *sql.DB
}

// New opens a SQLite database at dbPath, initializes the schema, and returns a Store.
func New(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Serialize writes for SQLite
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return s, nil
}

// Close shuts down the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// DB returns the underlying database connection (for use in tests).
func (s *Store) DB() *sql.DB {
	return s.db
}
