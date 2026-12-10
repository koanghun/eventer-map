// Package store keeps the bot's action log in a local SQLite file.
package store

import (
	"context"
	"database/sql"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS actions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	kind       TEXT    NOT NULL,          -- e.g. thread_post
	event_id   TEXT    NOT NULL,
	thread_id  TEXT,                      -- NULL for dry runs
	content    TEXT    NOT NULL,
	dry_run    INTEGER NOT NULL,
	created_at TEXT    NOT NULL           -- RFC3339 UTC
);
CREATE INDEX IF NOT EXISTS actions_event ON actions(event_id);
CREATE INDEX IF NOT EXISTS actions_created ON actions(created_at);`

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type Action struct {
	Kind     string
	EventID  string
	ThreadID string
	Content  string
	DryRun   bool
	At       time.Time
}

func (s *Store) Record(ctx context.Context, a Action) error {
	var threadID any
	if a.ThreadID != "" {
		threadID = a.ThreadID
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO actions (kind, event_id, thread_id, content, dry_run, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		a.Kind, a.EventID, threadID, a.Content, a.DryRun, a.At.UTC().Format(time.RFC3339))
	return err
}

// PostedEvent reports whether a real (non-dry-run) post of kind exists for the event.
func (s *Store) PostedEvent(ctx context.Context, kind, eventID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE kind = ? AND event_id = ? AND dry_run = 0`, kind, eventID).Scan(&n)
	return n > 0, err
}

// CountSince counts real actions of kind at or after t.
func (s *Store) CountSince(ctx context.Context, kind string, t time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE kind = ? AND dry_run = 0 AND created_at >= ?`,
		kind, t.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// OldestSince returns the time of the earliest real action of kind at or after t; ok is false if there is none.
func (s *Store) OldestSince(ctx context.Context, kind string, t time.Time) (oldest time.Time, ok bool, err error) {
	var at sql.NullString
	err = s.db.QueryRowContext(ctx,
		`SELECT MIN(created_at) FROM actions WHERE kind = ? AND dry_run = 0 AND created_at >= ?`,
		kind, t.UTC().Format(time.RFC3339)).Scan(&at)
	if err != nil || !at.Valid {
		return time.Time{}, false, err
	}
	oldest, err = time.Parse(time.RFC3339, at.String)
	return oldest, err == nil, err
}
