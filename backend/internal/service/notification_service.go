package service

import (
	"context"
	"database/sql"
	"time"

	"eventer-map-backend/internal/repository"
	"github.com/google/uuid"
)

type NotificationView struct {
	ID               uuid.UUID
	Kind             string
	ActorID          *uuid.UUID
	ActorDisplayName string
	ActorLevel       int32
	ActorIsAdmin     bool
	ActorIsBot       bool
	// ActorProfileImageURL is empty when the actor has no avatar.
	ActorProfileImageURL string
	EventID              uuid.UUID
	EventTitle           string
	ThreadID             uuid.UUID
	ReplyID              *uuid.UUID
	Content              string
	IsRead               bool
	CreatedAt            time.Time
}

type NotificationPage struct {
	Notifications []NotificationView
	NextCursor    *string
	UnreadCount   int32
	FetchedAt     time.Time
}

type NotificationService struct {
	repo Store
}

func NewNotificationService(repo Store) *NotificationService {
	return &NotificationService{repo: repo}
}

// List returns the user's reply and mention notifications, newest first.
func (s *NotificationService) List(ctx context.Context, userID uuid.UUID, cursor string, limit int32, unreadOnly bool) (*NotificationPage, error) {
	if limit <= 0 {
		limit = DefaultThreadLimit
	}
	if limit > MaxThreadLimit {
		limit = MaxThreadLimit
	}
	params := repository.ListUserNotificationsParams{
		RecipientID: userID,
		UnreadOnly:  unreadOnly,
		RowLimit:    limit + 1,
	}
	if cursor != "" {
		c, err := decodeReplyCursor(cursor)
		if err != nil {
			return nil, err
		}
		params.CursorID = uuid.NullUUID{UUID: c.ID, Valid: true}
		params.CursorCreatedAt = sql.NullTime{Time: c.CreatedAt, Valid: true}
	}

	fetchedAt := time.Now().UTC()
	rows, err := s.repo.ListUserNotifications(ctx, params)
	if err != nil {
		return nil, err
	}
	unread, err := s.repo.CountUnreadUserNotifications(ctx, userID)
	if err != nil {
		return nil, err
	}

	page := &NotificationPage{UnreadCount: unread, FetchedAt: fetchedAt}
	if int32(len(rows)) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		c := encodeReplyCursor(replyCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		page.NextCursor = &c
	}
	page.Notifications = make([]NotificationView, 0, len(rows))
	for _, r := range rows {
		v := NotificationView{
			ID:                   r.ID,
			Kind:                 r.Kind,
			ActorDisplayName:     r.ActorDisplayName,
			ActorLevel:           LevelForExperience(r.ActorExperience),
			ActorIsAdmin:         r.ActorIsAdmin,
			ActorIsBot:           r.ActorIsBot,
			ActorProfileImageURL: r.ActorProfileImageUrl,
			EventID:              r.EventID,
			EventTitle:           r.EventTitle,
			ThreadID:             r.ThreadID,
			Content:              r.Content,
			IsRead:               r.ReadAt.Valid,
			CreatedAt:            r.CreatedAt,
		}
		if r.ActorID.Valid {
			a := r.ActorID.UUID
			v.ActorID = &a
		}
		if r.ReplyID.Valid {
			rid := r.ReplyID.UUID
			v.ReplyID = &rid
		}
		page.Notifications = append(page.Notifications, v)
	}
	return page, nil
}

// MarkRead marks every unread notification created at or before readBefore (capped at now) as read.
func (s *NotificationService) MarkRead(ctx context.Context, userID uuid.UUID, readBefore *time.Time) error {
	now := time.Now().UTC()
	before := now
	if readBefore != nil && readBefore.Before(now) {
		before = *readBefore
	}
	_, err := s.repo.MarkUserNotificationsRead(ctx, repository.MarkUserNotificationsReadParams{
		RecipientID: userID,
		ReadBefore:  before,
	})
	return err
}
