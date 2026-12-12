// Package store keeps the bot's action log in a local SQLite file.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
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
CREATE INDEX IF NOT EXISTS actions_created ON actions(created_at);
CREATE TABLE IF NOT EXISTS diary (
	day        TEXT PRIMARY KEY,          -- YYYY-MM-DD in the bot's time zone
	content    TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS source_checks (
	url          TEXT PRIMARY KEY,
	checked_day  TEXT NOT NULL,           -- YYYY-MM-DD in the bot's time zone
	content_hash TEXT NOT NULL            -- of the page text last processed
);
CREATE TABLE IF NOT EXISTS event_proposals (
	key        TEXT PRIMARY KEY,          -- date|venue_id|normalized title
	title      TEXT NOT NULL,
	date       TEXT NOT NULL,             -- YYYY-MM-DD
	venue      TEXT NOT NULL,
	venue_id   TEXT NOT NULL,
	artists    TEXT NOT NULL,             -- registered artist names, newline-separated
	open_time  TEXT NOT NULL,             -- HH:MM or ''
	start_time TEXT NOT NULL,
	category   TEXT NOT NULL,
	source_url TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS handled_notifications (
	id         TEXT PRIMARY KEY,          -- server notification id
	decision   TEXT NOT NULL,             -- replied, or why it was skipped
	dry_run    INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS user_notes (
	user_id    TEXT NOT NULL,
	period     TEXT NOT NULL,             -- YYYY-MM in the bot's time zone, or 'year' for the condensed note
	content    TEXT NOT NULL,
	created_at TEXT NOT NULL,
	PRIMARY KEY (user_id, period)
);
CREATE TABLE IF NOT EXISTS screenings (
	target_kind TEXT NOT NULL,            -- THREAD or REPLY
	target_id   TEXT NOT NULL,
	verdict     TEXT NOT NULL,            -- NONE, or the report reason the LLM chose
	why         TEXT NOT NULL,            -- the LLM's reason, for the log and the report note
	outcome     TEXT NOT NULL,            -- what the bot did: ok, reported, held: ..., refused: ...
	dry_run     INTEGER NOT NULL,         -- 1 when the bot did not report for real
	created_at  TEXT NOT NULL,
	PRIMARY KEY (target_kind, target_id)
);
CREATE TABLE IF NOT EXISTS visits (
	event_id   TEXT PRIMARY KEY,          -- an event the bot stayed at, with or without posting
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS reflections (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	content    TEXT NOT NULL,
	created_at TEXT NOT NULL
);`

// addedColumns upgrade an actions table created before the bot had memory.
var addedColumns = []struct{ name, def string }{
	{"event_title", "TEXT NOT NULL DEFAULT ''"},
	{"artist", "TEXT NOT NULL DEFAULT ''"},
	{"recommends", "INTEGER"},                     // NULL until checked on the server
	{"target_user", "TEXT NOT NULL DEFAULT ''"},   // user a reply answers
	{"user_said", "TEXT NOT NULL DEFAULT ''"},     // for replies: the post answered, kept as that user's words
	{"category", "TEXT NOT NULL DEFAULT ''"},      // the event's category, for taste
	{"repliers", "INTEGER"},                       // distinct users who replied to a post; NULL until checked
	{"chimed_thread", "TEXT NOT NULL DEFAULT ''"}, // for replies the bot chimed in with unasked: the thread
}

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
	if err := addMissingColumns(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func addMissingColumns(db *sql.DB) error {
	rows, err := db.Query(`SELECT name FROM pragma_table_info('actions')`)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		have[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range addedColumns {
		if !have[c.name] {
			if _, err := db.Exec(`ALTER TABLE actions ADD COLUMN ` + c.name + ` ` + c.def); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

type Action struct {
	Kind       string
	EventID    string
	EventTitle string
	Artist     string // the event's top artist, used to recall earlier posts about them
	Category   string // the event's category
	TargetUser string // for replies: the user answered
	UserSaid   string // for replies: what the user wrote, remembered only as their words
	Chimed     string // for replies nobody asked for: the thread the bot chimed in on
	ThreadID   string
	Content    string
	DryRun     bool
	At         time.Time
}

func (s *Store) Record(ctx context.Context, a Action) error {
	var threadID any
	if a.ThreadID != "" {
		threadID = a.ThreadID
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO actions (kind, event_id, event_title, artist, category, target_user, user_said, chimed_thread, thread_id, content, dry_run, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Kind, a.EventID, a.EventTitle, a.Artist, a.Category, a.TargetUser, a.UserSaid, a.Chimed, threadID, a.Content, a.DryRun, a.At.UTC().Format(time.RFC3339))
	return err
}

// PostedEvent reports whether a real (non-dry-run) post of kind exists for the event.
func (s *Store) PostedEvent(ctx context.Context, kind, eventID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE kind = ? AND event_id = ? AND dry_run = 0`, kind, eventID).Scan(&n)
	return n > 0, err
}

// Visited reports whether the bot has stayed at the event.
func (s *Store) Visited(ctx context.Context, eventID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM visits WHERE event_id = ?`, eventID).Scan(&n)
	return n > 0, err
}

// PutVisited remembers that the bot stayed at the event; later visits keep the first time.
func (s *Store) PutVisited(ctx context.Context, eventID string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO visits (event_id, created_at) VALUES (?, ?) ON CONFLICT DO NOTHING`,
		eventID, at.UTC().Format(time.RFC3339))
	return err
}

// CountAll counts every action of kind, dry runs included.
func (s *Store) CountAll(ctx context.Context, kind string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM actions WHERE kind = ?`, kind).Scan(&n)
	return n, err
}

// CountSince counts real actions of kind at or after t.
func (s *Store) CountSince(ctx context.Context, kind string, t time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE kind = ? AND dry_run = 0 AND created_at >= ?`,
		kind, t.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// Post is one of the bot's real (published) posts.
type Post struct {
	EventID    string
	EventTitle string
	Artist     string
	Category   string
	ThreadID   string
	Content    string
	Recommends *int // nil until checked on the server
	Repliers   *int // nil until checked on the server
	At         time.Time
}

const postCols = `event_id, event_title, artist, category, thread_id, content, recommends, repliers, created_at`

// PostsBetween returns real posts of kind created in [from, to), oldest first.
func (s *Store) PostsBetween(ctx context.Context, kind string, from, to time.Time) ([]Post, error) {
	return s.posts(ctx, `SELECT `+postCols+` FROM actions
		WHERE kind = ? AND dry_run = 0 AND created_at >= ? AND created_at < ? ORDER BY created_at, id`,
		kind, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
}

// RecentPosts returns the newest real posts of kind, newest first.
func (s *Store) RecentPosts(ctx context.Context, kind string, limit int) ([]Post, error) {
	return s.posts(ctx, `SELECT `+postCols+` FROM actions
		WHERE kind = ? AND dry_run = 0 ORDER BY created_at DESC, id DESC LIMIT ?`, kind, limit)
}

// PostsAbout returns the newest real posts of kind on events whose top artist is artist.
func (s *Store) PostsAbout(ctx context.Context, kind, artist string, limit int) ([]Post, error) {
	if artist == "" {
		return nil, nil
	}
	return s.posts(ctx, `SELECT `+postCols+` FROM actions
		WHERE kind = ? AND dry_run = 0 AND artist = ? ORDER BY created_at DESC, id DESC LIMIT ?`, kind, artist, limit)
}

func (s *Store) posts(ctx context.Context, query string, args ...any) ([]Post, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Post
	for rows.Next() {
		var (
			p          Post
			threadID   sql.NullString
			recommends sql.NullInt64
			repliers   sql.NullInt64
			at         string
		)
		if err := rows.Scan(&p.EventID, &p.EventTitle, &p.Artist, &p.Category, &threadID, &p.Content, &recommends, &repliers, &at); err != nil {
			return nil, err
		}
		p.ThreadID = threadID.String
		p.Recommends = nullInt(recommends)
		p.Repliers = nullInt(repliers)
		if p.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func nullInt(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

// SetRepliers stores how many distinct users have replied to one of the bot's threads.
func (s *Store) SetRepliers(ctx context.Context, threadID string, n int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE actions SET repliers = ? WHERE thread_id = ?`, n, threadID)
	return err
}

// SetRecommends stores the server's current recommend count for one of the bot's threads.
func (s *Store) SetRecommends(ctx context.Context, threadID string, n int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE actions SET recommends = ? WHERE thread_id = ?`, n, threadID)
	return err
}

type DiaryEntry struct {
	Day     string // YYYY-MM-DD
	Content string
}

func (s *Store) HasDiary(ctx context.Context, day string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM diary WHERE day = ?`, day).Scan(&n)
	return n > 0, err
}

func (s *Store) PutDiary(ctx context.Context, e DiaryEntry, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO diary (day, content, created_at) VALUES (?, ?, ?)`,
		e.Day, e.Content, at.UTC().Format(time.RFC3339))
	return err
}

// RecentDiary returns the newest entries, newest first.
func (s *Store) RecentDiary(ctx context.Context, limit int) ([]DiaryEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, content FROM diary ORDER BY day DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DiaryEntry
	for rows.Next() {
		var e DiaryEntry
		if err := rows.Scan(&e.Day, &e.Content); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type Reflection struct {
	Content string
	At      time.Time
}

func (s *Store) PutReflection(ctx context.Context, content string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO reflections (content, created_at) VALUES (?, ?)`,
		content, at.UTC().Format(time.RFC3339))
	return err
}

// LatestReflection returns the newest reflection; ok is false if there is none.
func (s *Store) LatestReflection(ctx context.Context) (r Reflection, ok bool, err error) {
	var at string
	err = s.db.QueryRowContext(ctx, `SELECT content, created_at FROM reflections ORDER BY created_at DESC, id DESC LIMIT 1`).
		Scan(&r.Content, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Reflection{}, false, nil
	}
	if err != nil {
		return Reflection{}, false, err
	}
	r.At, err = time.Parse(time.RFC3339, at)
	return r, err == nil, err
}

// Proposal is an event found on a source page for a person to register.
type Proposal struct {
	Key       string
	Title     string
	Date      string
	Venue     string
	VenueID   string
	Artists   []string
	Open      string
	Start     string
	Category  string
	SourceURL string
	At        time.Time
}

func (s *Store) HasProposal(ctx context.Context, key string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM event_proposals WHERE key = ?`, key).Scan(&n)
	return n > 0, err
}

func (s *Store) PutProposal(ctx context.Context, p Proposal) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO event_proposals
		(key, title, date, venue, venue_id, artists, open_time, start_time, category, source_url, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Key, p.Title, p.Date, p.Venue, p.VenueID, strings.Join(p.Artists, "\n"), p.Open, p.Start, p.Category, p.SourceURL,
		p.At.UTC().Format(time.RFC3339))
	return err
}

// Proposals returns proposals for events on or after from, soonest first.
func (s *Store) Proposals(ctx context.Context, from string) ([]Proposal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, title, date, venue, venue_id, artists, open_time, start_time,
		category, source_url, created_at FROM event_proposals WHERE date >= ? ORDER BY date, title`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Proposal
	for rows.Next() {
		var (
			p           Proposal
			artists, at string
		)
		if err := rows.Scan(&p.Key, &p.Title, &p.Date, &p.Venue, &p.VenueID, &artists, &p.Open, &p.Start,
			&p.Category, &p.SourceURL, &at); err != nil {
			return nil, err
		}
		if artists != "" {
			p.Artists = strings.Split(artists, "\n")
		}
		if p.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SourceCheck is when a source page was last read and what it said.
type SourceCheck struct {
	Day         string
	ContentHash string
}

// SourceState returns the last check of url; ok is false if it was never checked.
func (s *Store) SourceState(ctx context.Context, url string) (c SourceCheck, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT checked_day, content_hash FROM source_checks WHERE url = ?`, url).
		Scan(&c.Day, &c.ContentHash)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceCheck{}, false, nil
	}
	return c, err == nil, err
}

func (s *Store) PutSourceState(ctx context.Context, url string, c SourceCheck) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO source_checks (url, checked_day, content_hash) VALUES (?, ?, ?)
		ON CONFLICT(url) DO UPDATE SET checked_day = excluded.checked_day, content_hash = excluded.content_hash`,
		url, c.Day, c.ContentHash)
	return err
}

// Handled reports whether the notification was already dealt with. A dry-run decision only
// counts in dry-run mode, so switching to --post still answers what a dry run only drafted.
func (s *Store) Handled(ctx context.Context, id string, dryRun bool) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM handled_notifications WHERE id = ? AND (dry_run = 0 OR ?)`, id, dryRun).Scan(&n)
	return n > 0, err
}

// PutHandled records what the bot decided about a notification.
func (s *Store) PutHandled(ctx context.Context, id, decision string, dryRun bool, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO handled_notifications (id, decision, dry_run, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET decision = excluded.decision, dry_run = excluded.dry_run, created_at = excluded.created_at`,
		id, decision, dryRun, at.UTC().Format(time.RFC3339))
	return err
}

// CountRepliesTo counts real replies of kind to user since t.
func (s *Store) CountRepliesTo(ctx context.Context, kind, user string, t time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE kind = ? AND target_user = ? AND dry_run = 0 AND created_at >= ?`,
		kind, user, t.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// Exchange is one real reply of the bot to a user: what they wrote and what the bot answered.
type Exchange struct {
	User       string
	EventTitle string
	UserSaid   string
	Replied    string
	At         time.Time
}

const exchangeCols = `target_user, event_title, user_said, content, created_at`

// ExchangesWith returns the newest real replies of kind to user whose words are still kept, oldest first.
func (s *Store) ExchangesWith(ctx context.Context, kind, user string, limit int) ([]Exchange, error) {
	return s.exchanges(ctx, `SELECT `+exchangeCols+` FROM (
		SELECT id, `+exchangeCols+` FROM actions
		WHERE kind = ? AND target_user = ? AND dry_run = 0 AND user_said != ''
		ORDER BY created_at DESC, id DESC LIMIT ?) ORDER BY created_at, id`, kind, user, limit)
}

// ExchangesBefore returns every real reply of kind before t whose user words are still kept, oldest first.
func (s *Store) ExchangesBefore(ctx context.Context, kind string, t time.Time) ([]Exchange, error) {
	return s.exchanges(ctx, `SELECT `+exchangeCols+` FROM actions
		WHERE kind = ? AND dry_run = 0 AND user_said != '' AND created_at < ? ORDER BY created_at, id`,
		kind, t.UTC().Format(time.RFC3339))
}

func (s *Store) exchanges(ctx context.Context, query string, args ...any) ([]Exchange, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Exchange
	for rows.Next() {
		var (
			e  Exchange
			at string
		)
		if err := rows.Scan(&e.User, &e.EventTitle, &e.UserSaid, &e.Replied, &at); err != nil {
			return nil, err
		}
		if e.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// YearNote is the period of the note that condenses a user's monthly notes.
const YearNote = "year"

// UserNote is the bot's summary of its conversations with one user: a month (YYYY-MM) or YearNote.
type UserNote struct {
	Period  string
	Content string
}

// PutMonthNote stores the summary of a month's replies of kind to user and erases the user words
// of those replies (created in [from, to)), in one transaction.
func (s *Store) PutMonthNote(ctx context.Context, kind, user, month, content string, from, to, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_notes (user_id, period, content, created_at) VALUES (?, ?, ?, ?)`,
		user, month, content, at.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE actions SET user_said = '' WHERE kind = ? AND target_user = ? AND created_at >= ? AND created_at < ?`,
		kind, user, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

// UserNotes returns the notes on user: the year note first, then months oldest first.
func (s *Store) UserNotes(ctx context.Context, user string) ([]UserNote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT period, content FROM user_notes WHERE user_id = ?
		ORDER BY period = ? DESC, period`, user, YearNote)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserNote
	for rows.Next() {
		var n UserNote
		if err := rows.Scan(&n.Period, &n.Content); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// UsersWithMonthNotes returns the users with at least n monthly notes.
func (s *Store) UsersWithMonthNotes(ctx context.Context, n int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM user_notes WHERE period != ?
		GROUP BY user_id HAVING COUNT(*) >= ? ORDER BY user_id`, YearNote, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CondenseNotes replaces user's monthly notes and any earlier year note with one year note.
func (s *Store) CondenseNotes(ctx context.Context, user, content string, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_notes WHERE user_id = ?`, user); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_notes (user_id, period, content, created_at) VALUES (?, ?, ?, ?)`,
		user, YearNote, content, at.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

// ForgetQuietUsers deletes the notes on users the bot has not replied to (kind, real) since t.
// Withdrawn users cannot be told apart from quiet ones, so both are forgotten this way.
func (s *Store) ForgetQuietUsers(ctx context.Context, kind string, t time.Time) (int64, error) {
	r, err := s.db.ExecContext(ctx, `DELETE FROM user_notes WHERE user_id NOT IN (
		SELECT target_user FROM actions WHERE kind = ? AND dry_run = 0 AND created_at >= ?)`,
		kind, t.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// Screening is the bot's judgment on one post another user wrote.
type Screening struct {
	TargetKind string // THREAD or REPLY
	TargetID   string
	Verdict    string // NONE or a report reason
	Why        string
	Outcome    string
	DryRun     bool
	At         time.Time
}

// VerdictNone means the post was judged fine.
const VerdictNone = "NONE"

// Screened returns the bot's earlier verdict on a post. A flagged post that was not reported for real
// counts only when live is false, so turning reports on reports what a dry run only flagged.
func (s *Store) Screened(ctx context.Context, kind, id string, live bool) (verdict string, ok bool, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT verdict FROM screenings WHERE target_kind = ? AND target_id = ? AND (dry_run = 0 OR verdict = ? OR NOT ?)`,
		kind, id, VerdictNone, live).Scan(&verdict)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return verdict, err == nil, err
}

// PutScreening records a verdict and what the bot did about it, replacing an earlier one on the post.
func (s *Store) PutScreening(ctx context.Context, sc Screening) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO screenings (target_kind, target_id, verdict, why, outcome, dry_run, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(target_kind, target_id) DO UPDATE SET verdict = excluded.verdict, why = excluded.why,
		   outcome = excluded.outcome, dry_run = excluded.dry_run, created_at = excluded.created_at`,
		sc.TargetKind, sc.TargetID, sc.Verdict, sc.Why, sc.Outcome, sc.DryRun, sc.At.UTC().Format(time.RFC3339))
	return err
}

// CountReportsSince counts real reports filed since t.
func (s *Store) CountReportsSince(ctx context.Context, t time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM screenings WHERE outcome LIKE 'reported%' AND dry_run = 0 AND created_at >= ?`,
		t.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// Chimed reports whether the bot already chimed in on a thread. A dry-run chime only counts in
// dry-run mode, so switching to --post still chimes in where a dry run only drafted.
func (s *Store) Chimed(ctx context.Context, threadID string, dryRun bool) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE chimed_thread = ? AND (dry_run = 0 OR ?)`, threadID, dryRun).Scan(&n)
	return n > 0, err
}

// CountChimesSince counts chime-ins since t; dry runs count only in dry-run mode.
func (s *Store) CountChimesSince(ctx context.Context, t time.Time, dryRun bool) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM actions WHERE chimed_thread <> '' AND (dry_run = 0 OR ?) AND created_at >= ?`,
		dryRun, t.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}
