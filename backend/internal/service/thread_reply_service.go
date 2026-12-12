package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"eventer-map-backend/internal/repository"
	"github.com/google/uuid"
)

var (
	ErrReplyNotFound  = errors.New("reply not found")
	ErrReplyForbidden = errors.New("not allowed to modify this reply")
)

const (
	// BotReplyDailyLimit caps bot replies per rolling 24h.
	BotReplyDailyLimit = 100
	// BotConversationStreakLimit caps the bot's replies in one thread while only it and one user are talking.
	BotConversationStreakLimit = 3

	NotificationKindThreadReply = "THREAD_REPLY"
	NotificationKindMention     = "MENTION"

	maxMentionsPerPost   = 5
	maxMentionMarkers    = 10
	maxDisplayNameRunes  = 30
	minDisplayNameRunes  = 2
	recentReplyAuthorCap = 20
)

type ReplyView struct {
	ID                uuid.UUID
	ThreadID          uuid.UUID
	AuthorID          *uuid.UUID
	AuthorDisplayName string
	AuthorLevel       int32
	AuthorIsAdmin     bool
	AuthorIsBot       bool
	// AuthorProfileImageURL is empty when the author has no avatar.
	AuthorProfileImageURL string
	Content               string
	IsMine                bool
	CreatedAt             time.Time
}

type replyCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func encodeReplyCursor(c replyCursor) string {
	raw := fmt.Sprintf("%d|%s", c.CreatedAt.UnixNano(), c.ID.String())
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeReplyCursor(s string) (replyCursor, error) {
	if len(s) > 256 {
		return replyCursor{}, ErrInvalidThreadCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return replyCursor{}, ErrInvalidThreadCursor
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 2 {
		return replyCursor{}, ErrInvalidThreadCursor
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return replyCursor{}, ErrInvalidThreadCursor
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return replyCursor{}, ErrInvalidThreadCursor
	}
	return replyCursor{CreatedAt: time.Unix(0, nanos).UTC(), ID: id}, nil
}

// mentionCandidates returns, per @ marker, every nickname the marker could name, longest first.
// Nicknames may hold any rune except whitespace and @, and Japanese text rarely puts a space after
// one, so a marker is resolved later by the longest prefix that is a real nickname.
func mentionCandidates(content string) [][]string {
	runes := []rune(content)
	var markers [][]string
	for i := 0; i < len(runes) && len(markers) < maxMentionMarkers; i++ {
		if !isMentionMark(runes[i]) {
			continue
		}
		if i > 0 && (unicode.IsLetter(runes[i-1]) || unicode.IsDigit(runes[i-1])) {
			continue // foo@bar.com
		}
		end := i + 1
		for end < len(runes) && end-(i+1) < maxDisplayNameRunes && !unicode.IsSpace(runes[end]) && !isMentionMark(runes[end]) {
			end++
		}
		var prefixes []string
		for j := end; j-(i+1) >= minDisplayNameRunes; j-- {
			prefixes = append(prefixes, string(runes[i+1:j]))
		}
		if len(prefixes) > 0 {
			markers = append(markers, prefixes)
		}
	}
	return markers
}

func isMentionMark(r rune) bool { return r == '@' || r == '＠' }

// resolveMentions maps the content's @ markers to at most maxMentionsPerPost distinct users.
func resolveMentions(ctx context.Context, q repository.Querier, content string) ([]uuid.UUID, error) {
	markers := mentionCandidates(content)
	if len(markers) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	var names []string
	for _, m := range markers {
		for _, n := range m {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	rows, err := q.FindUsersByDisplayNames(ctx, names)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]uuid.UUID, len(rows))
	for _, r := range rows {
		byName[r.DisplayName] = r.ID
	}
	var ids []uuid.UUID
	picked := map[uuid.UUID]bool{}
	for _, m := range markers {
		for _, n := range m {
			id, ok := byName[n]
			if !ok {
				continue
			}
			if !picked[id] {
				picked[id] = true
				ids = append(ids, id)
			}
			break
		}
		if len(ids) == maxMentionsPerPost {
			break
		}
	}
	return ids, nil
}

// notify inserts one notification per recipient; self, blocked and duplicate notifications are dropped in SQL.
func notify(ctx context.Context, q repository.Querier, kind string, recipients []uuid.UUID, actorID, threadID uuid.UUID, replyID uuid.NullUUID) error {
	for _, r := range recipients {
		if _, err := q.InsertUserNotification(ctx, repository.InsertUserNotificationParams{
			RecipientID: r,
			Kind:        kind,
			ActorID:     actorID,
			ThreadID:    threadID,
			ReplyID:     replyID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// botConversationStreak counts the bot's replies at the tail of a thread while only the bot and one other
// author have spoken. recent is newest first.
func botConversationStreak(recent []uuid.NullUUID, botID uuid.UUID) int {
	var partner uuid.NullUUID
	streak := 0
	for _, a := range recent {
		switch {
		case a.Valid && a.UUID == botID:
			streak++
		case !a.Valid:
			return streak
		case !partner.Valid:
			partner = a
		case a.UUID != partner.UUID:
			return streak
		}
	}
	return streak
}

func (s *ThreadService) checkBotReplyLimits(ctx context.Context, botID, threadID uuid.UUID) error {
	n, err := s.repo.CountUserThreadRepliesSince(ctx, repository.CountUserThreadRepliesSinceParams{
		AuthorID: uuid.NullUUID{UUID: botID, Valid: true},
		Since:    time.Now().Add(-24 * time.Hour),
	})
	if err != nil {
		return err
	}
	if n >= BotReplyDailyLimit {
		return ErrBotRateLimited
	}
	recent, err := s.repo.ListRecentThreadReplyAuthors(ctx, repository.ListRecentThreadReplyAuthorsParams{
		ThreadID: threadID,
		RowLimit: recentReplyAuthorCap,
	})
	if err != nil {
		return err
	}
	if botConversationStreak(recent, botID) >= BotConversationStreakLimit {
		return ErrBotRateLimited
	}
	return nil
}

func newReplyView(r repository.ListEventThreadRepliesRow, viewerID *uuid.UUID) ReplyView {
	v := ReplyView{
		ID:                    r.ID,
		ThreadID:              r.ThreadID,
		AuthorDisplayName:     r.AuthorDisplayName,
		AuthorLevel:           LevelForExperience(r.AuthorExperience),
		AuthorIsAdmin:         r.AuthorIsAdmin,
		AuthorIsBot:           r.AuthorIsBot,
		AuthorProfileImageURL: r.AuthorProfileImageUrl,
		Content:               r.Content,
		CreatedAt:             r.CreatedAt,
	}
	if r.AuthorID.Valid {
		a := r.AuthorID.UUID
		v.AuthorID = &a
		v.IsMine = viewerID != nil && *viewerID == a
	}
	return v
}

// ListReplies returns a thread's replies oldest first.
func (s *ThreadService) ListReplies(ctx context.Context, threadID uuid.UUID, viewerID *uuid.UUID, cursor string, limit int32) ([]ReplyView, *string, error) {
	if limit <= 0 {
		limit = DefaultThreadLimit
	}
	if limit > MaxThreadLimit {
		limit = MaxThreadLimit
	}
	params := repository.ListEventThreadRepliesParams{
		ThreadID: threadID,
		ViewerID: nullableViewer(viewerID),
		RowLimit: limit + 1,
	}
	if cursor != "" {
		c, err := decodeReplyCursor(cursor)
		if err != nil {
			return nil, nil, err
		}
		params.CursorID = uuid.NullUUID{UUID: c.ID, Valid: true}
		params.CursorCreatedAt = sql.NullTime{Time: c.CreatedAt, Valid: true}
	}
	if _, err := s.repo.GetEventThread(ctx, threadID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrThreadNotFound
		}
		return nil, nil, err
	}

	rows, err := s.repo.ListEventThreadReplies(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	var nextCursor *string
	if int32(len(rows)) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		c := encodeReplyCursor(replyCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		nextCursor = &c
	}
	views := make([]ReplyView, 0, len(rows))
	for _, r := range rows {
		views = append(views, newReplyView(r, viewerID))
	}
	return views, nextCursor, nil
}

// CreateReply adds a reply to a thread and notifies the thread author and mentioned users.
func (s *ThreadService) CreateReply(ctx context.Context, threadID, authorID uuid.UUID, content string) (*ReplyView, error) {
	normalized, err := normalizeThreadContent(content)
	if err != nil {
		return nil, err
	}
	author, err := s.requireActiveUser(ctx, authorID)
	if err != nil {
		return nil, err
	}
	if author.Role == RoleBot {
		if err := s.checkBotReplyLimits(ctx, authorID, threadID); err != nil {
			return nil, err
		}
	}
	thread, err := s.repo.GetEventThread(ctx, threadID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrThreadNotFound
		}
		return nil, err
	}

	var created repository.EventThreadReply
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		var err error
		created, err = q.CreateEventThreadReply(ctx, repository.CreateEventThreadReplyParams{
			ThreadID: threadID,
			AuthorID: uuid.NullUUID{UUID: authorID, Valid: true},
			Content:  normalized,
		})
		if err != nil {
			return err
		}
		replyID := uuid.NullUUID{UUID: created.ID, Valid: true}
		if thread.AuthorID.Valid {
			if err := notify(ctx, q, NotificationKindThreadReply, []uuid.UUID{thread.AuthorID.UUID}, authorID, threadID, replyID); err != nil {
				return err
			}
		}
		mentioned, err := resolveMentions(ctx, q, normalized)
		if err != nil {
			return err
		}
		return notify(ctx, q, NotificationKindMention, mentioned, authorID, threadID, replyID)
	}); err != nil {
		return nil, err
	}

	v := ReplyView{
		ID:                    created.ID,
		ThreadID:              created.ThreadID,
		AuthorID:              &authorID,
		AuthorDisplayName:     author.DisplayName,
		AuthorLevel:           LevelForExperience(author.Experience),
		AuthorIsAdmin:         author.Role == "ADMIN",
		AuthorIsBot:           author.Role == RoleBot,
		AuthorProfileImageURL: author.ProfileImageUrl.String,
		Content:               created.Content,
		IsMine:                true,
		CreatedAt:             created.CreatedAt,
	}
	return &v, nil
}

// DeleteReply lets only the reply's author or an admin delete it.
func (s *ThreadService) DeleteReply(ctx context.Context, replyID, userID uuid.UUID) error {
	reply, err := s.repo.GetEventThreadReply(ctx, replyID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrReplyNotFound
		}
		return err
	}
	if !reply.AuthorID.Valid || reply.AuthorID.UUID != userID {
		user, err := s.repo.GetUserByID(ctx, userID)
		if err != nil || user.Role != "ADMIN" {
			return ErrReplyForbidden
		}
	}
	return s.repo.InTx(ctx, func(q repository.Querier) error {
		// Open reports on the reply are settled by its deletion.
		if _, err := q.ResolveReplyContentReports(ctx, repository.ResolveReplyContentReportsParams{
			ResolvedBy: uuid.NullUUID{UUID: userID, Valid: true},
			ReplyID:    uuid.NullUUID{UUID: replyID, Valid: true},
		}); err != nil {
			return err
		}
		affected, err := q.DeleteEventThreadReply(ctx, replyID)
		if err != nil {
			return err
		}
		if affected == 0 {
			return ErrReplyNotFound
		}
		return nil
	})
}
