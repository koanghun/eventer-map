package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"eventer-map-backend/internal/repository"
)

type txCounts struct{ begun, committed, rolledBack int }

type countingConnector struct{ counts *txCounts }

func (c *countingConnector) Connect(context.Context) (driver.Conn, error) {
	return &countingConn{counts: c.counts}, nil
}
func (c *countingConnector) Driver() driver.Driver { return nil }

type countingConn struct{ counts *txCounts }

func (c *countingConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *countingConn) Close() error { return nil }
func (c *countingConn) Begin() (driver.Tx, error) {
	c.counts.begun++
	return &countingTx{c.counts}, nil
}

type countingTx struct{ counts *txCounts }

func (t *countingTx) Commit() error   { t.counts.committed++; return nil }
func (t *countingTx) Rollback() error { t.counts.rolledBack++; return nil }

func TestInTx(t *testing.T) {
	ctx := context.Background()

	t.Run("runs directly when db is nil", func(t *testing.T) {
		called := false
		if err := New(nil).InTx(ctx, func(repository.Querier) error {
			called = true
			return nil
		}); err != nil || !called {
			t.Fatalf("expected direct call without error, called=%v err=%v", called, err)
		}
	})

	t.Run("commits on success and rolls back on error", func(t *testing.T) {
		counts := &txCounts{}
		db := sql.OpenDB(&countingConnector{counts: counts})
		defer db.Close()
		s := New(db)

		if err := s.InTx(ctx, func(repository.Querier) error { return nil }); err != nil {
			t.Fatalf("unexpected commit error: %v", err)
		}
		if *counts != (txCounts{begun: 1, committed: 1}) {
			t.Fatalf("unexpected tx state after commit: %+v", *counts)
		}

		boom := errors.New("boom")
		if err := s.InTx(ctx, func(repository.Querier) error { return boom }); !errors.Is(err, boom) {
			t.Fatalf("expected boom error, got %v", err)
		}
		if *counts != (txCounts{begun: 2, committed: 1, rolledBack: 1}) {
			t.Fatalf("unexpected tx state after rollback: %+v", *counts)
		}
	})
}
