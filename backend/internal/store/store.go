// Package store adapts *sql.DB and the sqlc queries to the service.Store port.
package store

import (
	"context"
	"database/sql"

	"eventer-map-backend/internal/repository"
)

// SQLStore runs sqlc queries against a *sql.DB.
type SQLStore struct {
	*repository.Queries
	db *sql.DB
}

func New(db *sql.DB) *SQLStore {
	return &SQLStore{Queries: repository.New(db), db: db}
}

// InTx runs fn inside one transaction; with no database configured it runs fn directly.
func (s *SQLStore) InTx(ctx context.Context, fn func(q repository.Querier) error) error {
	if s.db == nil {
		return fn(s.Queries)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(s.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}
