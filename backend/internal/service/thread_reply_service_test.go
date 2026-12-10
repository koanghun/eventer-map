package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

func TestMentionCandidates(t *testing.T) {
	got := mentionCandidates("@イベマちゃん、こんにちは @ab mail@example.com ＠x y @")
	want := [][]string{
		{"イベマちゃん、こんにちは", "イベマちゃん、こんにち", "イベマちゃん、こんに", "イベマちゃん、こん", "イベマちゃん、こ", "イベマちゃん、", "イベマちゃん", "イベマちゃ", "イベマち", "イベマ", "イベ"},
		{"ab"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mentionCandidates = %q, want %q", got, want)
	}
}

func TestMentionCandidatesCapsMarkers(t *testing.T) {
	if n := len(mentionCandidates(strings.Repeat("@abc ", 50))); n != maxMentionMarkers {
		t.Fatalf("markers = %d, want %d", n, maxMentionMarkers)
	}
}

func TestBotConversationStreak(t *testing.T) {
	bot, alice, bob := uuid.New(), uuid.New(), uuid.New()
	id := func(u uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: u, Valid: true} }
	cases := []struct {
		name   string
		recent []uuid.NullUUID
		want   int
	}{
		{"empty", nil, 0},
		{"alternating with one user", []uuid.NullUUID{id(alice), id(bot), id(alice), id(bot), id(alice), id(bot)}, 3},
		{"third person resets", []uuid.NullUUID{id(alice), id(bot), id(bob), id(bot), id(bot)}, 1},
		{"withdrawn author resets", []uuid.NullUUID{id(bot), id(alice), {}, id(bot)}, 1},
		{"bot alone", []uuid.NullUUID{id(bot), id(bot)}, 2},
	}
	for _, c := range cases {
		if got := botConversationStreak(c.recent, bot); got != c.want {
			t.Errorf("%s: streak = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestReplyCursorRoundTrip(t *testing.T) {
	want := replyCursor{CreatedAt: time.Date(2026, 12, 10, 1, 2, 3, 456000, time.UTC), ID: uuid.New()}
	got, err := decodeReplyCursor(encodeReplyCursor(want))
	if err != nil || !got.CreatedAt.Equal(want.CreatedAt) || got.ID != want.ID {
		t.Fatalf("round trip = %+v, %v; want %+v", got, err, want)
	}
	if _, err := decodeReplyCursor("YWJj"); !errors.Is(err, ErrInvalidThreadCursor) {
		t.Fatalf("garbage cursor err = %v", err)
	}
}

type replyStub struct {
	user          repository.User
	threadAuthor  uuid.UUID
	threadMissing bool
	repliesLast24 int64
	recentAuthors []uuid.UUID
	mentionable   map[string]uuid.UUID
	notified      [][]driver.NamedValue
}

func (s *replyStub) db(state *stubTxState) *sql.DB {
	now := time.Now().UTC()
	return sql.OpenDB(&stubConnector{
		state: state,
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "display_name = ANY"):
				rows := &stubRows{cols: []string{"id", "display_name"}}
				for name, id := range s.mentionable {
					rows.data = append(rows.data, []driver.Value{id.String(), name})
				}
				return rows, nil
			case strings.Contains(query, "FROM users"):
				return userStubRows(s.user), nil
			case strings.Contains(query, "COUNT(*)::int FROM event_thread_replies"):
				return &stubRows{cols: []string{"count"}, data: [][]driver.Value{{s.repliesLast24}}}, nil
			case strings.Contains(query, "SELECT author_id FROM event_thread_replies"):
				rows := &stubRows{cols: []string{"author_id"}}
				for _, a := range s.recentAuthors {
					rows.data = append(rows.data, []driver.Value{a.String()})
				}
				return rows, nil
			case strings.Contains(query, "INSERT INTO event_thread_replies"):
				return &stubRows{
					cols: []string{"id", "thread_id", "author_id", "content", "created_at"},
					data: [][]driver.Value{{uuid.NewString(), args[0].Value, s.user.ID.String(), args[2].Value, now}},
				}, nil
			case strings.Contains(query, "FROM event_threads"):
				if s.threadMissing {
					return &stubRows{}, nil
				}
				return &stubRows{
					cols: []string{"id", "event_id", "author_id", "content", "recommend_count", "created_at", "updated_at"},
					data: [][]driver.Value{{uuid.NewString(), uuid.NewString(), s.threadAuthor.String(), "thread", int64(0), now, now}},
				}, nil
			}
			return &stubRows{}, nil
		},
		execFn: func(query string, args []driver.NamedValue) {
			if strings.Contains(query, "INSERT INTO user_notifications") {
				s.notified = append(s.notified, args)
			}
		},
	})
}

func TestCreateReplyRejections(t *testing.T) {
	bot := uuid.New()
	alice := uuid.New()
	cases := []struct {
		name string
		stub replyStub
		want error
	}{
		{"banned user", replyStub{user: repository.User{ID: uuid.New(), IsBanned: true}}, ErrUserBanned},
		{"missing thread", replyStub{user: repository.User{ID: uuid.New()}, threadMissing: true}, ErrThreadNotFound},
		{"bot daily cap", replyStub{user: repository.User{ID: bot, Role: RoleBot}, repliesLast24: BotReplyDailyLimit}, ErrBotRateLimited},
		{"bot conversation streak", replyStub{
			user:          repository.User{ID: bot, Role: RoleBot},
			recentAuthors: []uuid.UUID{alice, bot, alice, bot, alice, bot},
		}, ErrBotRateLimited},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := &stubTxState{}
			db := c.stub.db(state)
			defer db.Close()
			_, err := NewThreadService(store.New(db)).CreateReply(context.Background(), uuid.New(), c.stub.user.ID, "hi")
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if state.committed != 0 {
				t.Fatalf("rejected reply committed %d transaction(s)", state.committed)
			}
		})
	}
}

func TestBotReplyUnderLimitsIsAllowed(t *testing.T) {
	bot, alice, bob := uuid.New(), uuid.New(), uuid.New()
	stub := replyStub{
		user:          repository.User{ID: bot, Role: RoleBot},
		threadAuthor:  alice,
		repliesLast24: BotReplyDailyLimit - 1,
		recentAuthors: []uuid.UUID{alice, bot, alice, bot, bob, bot},
	}
	state := &stubTxState{}
	db := stub.db(state)
	defer db.Close()
	if _, err := NewThreadService(store.New(db)).CreateReply(context.Background(), uuid.New(), bot, "hi"); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

func TestCreateReplyNotifiesThreadAuthorThenMentions(t *testing.T) {
	author, threadAuthor, bot := uuid.New(), uuid.New(), uuid.New()
	stub := replyStub{
		user:         repository.User{ID: author, DisplayName: "me"},
		threadAuthor: threadAuthor,
		mentionable:  map[string]uuid.UUID{"イベマちゃん": bot},
	}
	state := &stubTxState{}
	db := stub.db(state)
	defer db.Close()

	reply, err := NewThreadService(store.New(db)).CreateReply(context.Background(), uuid.New(), author, "@イベマちゃんこんにちは")
	if err != nil {
		t.Fatalf("CreateReply: %v", err)
	}
	if !reply.IsMine || reply.AuthorDisplayName != "me" {
		t.Fatalf("unexpected reply view %+v", reply)
	}
	if state.committed != 1 {
		t.Fatalf("committed = %d, want 1", state.committed)
	}
	if len(stub.notified) != 2 {
		t.Fatalf("notifications = %d, want 2", len(stub.notified))
	}
	wants := []struct {
		recipient uuid.UUID
		kind      string
	}{{threadAuthor, NotificationKindThreadReply}, {bot, NotificationKindMention}}
	for i, w := range wants {
		args := stub.notified[i]
		if args[0].Value != w.recipient.String() || args[1].Value != w.kind {
			t.Errorf("notification %d = (%v, %v), want (%s, %s)", i, args[0].Value, args[1].Value, w.recipient, w.kind)
		}
	}
}

func TestDeleteReplyByStrangerIsForbidden(t *testing.T) {
	now := time.Now().UTC()
	db := sql.OpenDB(&stubConnector{
		state: &stubTxState{},
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM event_thread_replies"):
				return &stubRows{
					cols: []string{"id", "thread_id", "author_id", "content", "created_at"},
					data: [][]driver.Value{{uuid.NewString(), uuid.NewString(), uuid.NewString(), "x", now}},
				}, nil
			case strings.Contains(query, "FROM users"):
				return userStubRows(repository.User{ID: uuid.New(), Role: "USER"}), nil
			}
			return &stubRows{}, nil
		},
	})
	defer db.Close()
	if err := NewThreadService(store.New(db)).DeleteReply(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, ErrReplyForbidden) {
		t.Fatalf("err = %v, want ErrReplyForbidden", err)
	}
}

func mentionStubStore(names map[string]uuid.UUID) Store {
	db := sql.OpenDB(&stubConnector{
		state: &stubTxState{},
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			rows := &stubRows{cols: []string{"id", "display_name"}}
			for name, id := range names {
				rows.data = append(rows.data, []driver.Value{id.String(), name})
			}
			return rows, nil
		},
	})
	return store.New(db)
}

func TestResolveMentionsPicksLongestNickname(t *testing.T) {
	short, long := uuid.New(), uuid.New()
	st := mentionStubStore(map[string]uuid.UUID{"イベ": short, "イベマちゃん": long})
	got, err := resolveMentions(context.Background(), st, "@イベマちゃんこんにちは")
	if err != nil || len(got) != 1 || got[0] != long {
		t.Fatalf("resolveMentions = %v, %v; want [%s]", got, err, long)
	}
}

func TestResolveMentionsDedupesAndCaps(t *testing.T) {
	names := map[string]uuid.UUID{}
	var content strings.Builder
	content.WriteString("@u0 @u0 ")
	for i := 0; i < 7; i++ {
		name := "u" + string(rune('0'+i))
		names[name] = uuid.New()
		content.WriteString("@" + name + " ")
	}
	got, err := resolveMentions(context.Background(), mentionStubStore(names), content.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != maxMentionsPerPost {
		t.Fatalf("mentions = %d, want %d", len(got), maxMentionsPerPost)
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("duplicate mention %s", id)
		}
		seen[id] = true
	}
	if got[0] != names["u0"] {
		t.Fatalf("first mention = %s, want u0", got[0])
	}
}

func TestCreateThreadNotifiesMentionedUser(t *testing.T) {
	author, bot := uuid.New(), uuid.New()
	now := time.Now().UTC()
	var notified [][]driver.NamedValue
	db := sql.OpenDB(&stubConnector{
		state: &stubTxState{},
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "display_name = ANY"):
				return &stubRows{cols: []string{"id", "display_name"}, data: [][]driver.Value{{bot.String(), "イベマちゃん"}}}, nil
			case strings.Contains(query, "FROM users"):
				return userStubRows(repository.User{ID: author}), nil
			case strings.Contains(query, "-- name: GetEvent :one"):
				return &stubRows{
					cols: make([]string, 21),
					data: [][]driver.Value{{uuid.NewString(), "Fes", nil, nil, now, now, "{}", 0.0, int64(0), "APPROVED", nil, now, now, int64(0), int64(0), nil, nil, int64(0), nil, "SINGLE", "OTHER"}},
				}, nil
			case strings.Contains(query, "INSERT INTO event_threads"):
				return &stubRows{
					cols: []string{"id", "event_id", "author_id", "content", "recommend_count", "created_at", "updated_at"},
					data: [][]driver.Value{{uuid.NewString(), args[0].Value, author.String(), args[2].Value, int64(0), now, now}},
				}, nil
			}
			return &stubRows{}, nil
		},
		execFn: func(query string, args []driver.NamedValue) {
			if strings.Contains(query, "INSERT INTO user_notifications") {
				notified = append(notified, args)
			}
		},
	})
	defer db.Close()

	// The view lookup after commit finds no row in this stub; only the notification matters here.
	_, _ = NewThreadService(store.New(db)).CreateThread(context.Background(), uuid.New(), author, "@イベマちゃん 行こう")
	if len(notified) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notified))
	}
	args := notified[0]
	if args[0].Value != bot.String() || args[1].Value != NotificationKindMention || args[4].Value != nil {
		t.Fatalf("notification = %v, want MENTION to bot with no reply id", args)
	}
}
