package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"eventer-map-backend/internal/repository"
	"github.com/google/uuid"
)

var (
	ErrInvalidReport    = errors.New("invalid report reason or note")
	ErrCannotReportOwn  = errors.New("cannot report your own post")
	ErrAlreadyReported  = errors.New("already reported")
	ErrReportNotFound   = errors.New("report not found or already handled")
	ErrReportsForbidden = errors.New("only admins can manage reports")
)

const (
	// BotReportDailyLimit caps bot reports per rolling 24h.
	BotReportDailyLimit = 5

	ReportTargetThread = "THREAD"
	ReportTargetReply  = "REPLY"

	ReportStatusOpen = "OPEN"

	maxReportNoteRunes = 500
)

var reportReasons = map[string]bool{"SPAM": true, "HARASSMENT": true, "PERSONAL_INFO": true, "INAPPROPRIATE": true, "OTHER": true}

var reportStatuses = map[string]bool{ReportStatusOpen: true, "RESOLVED": true, "DISMISSED": true}

type reportTarget struct {
	kind     string
	threadID uuid.UUID
	replyID  uuid.NullUUID
	authorID uuid.NullUUID
	content  string
}

// ReportThread files a report on a thread and notifies the admins.
func (s *ThreadService) ReportThread(ctx context.Context, threadID, reporterID uuid.UUID, reason, note string) error {
	thread, err := s.repo.GetEventThread(ctx, threadID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrThreadNotFound
		}
		return err
	}
	return s.report(ctx, reporterID, reason, note, reportTarget{
		kind: ReportTargetThread, threadID: thread.ID, authorID: thread.AuthorID, content: thread.Content,
	})
}

// ReportReply files a report on a reply and notifies the admins.
func (s *ThreadService) ReportReply(ctx context.Context, replyID, reporterID uuid.UUID, reason, note string) error {
	reply, err := s.repo.GetEventThreadReply(ctx, replyID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrReplyNotFound
		}
		return err
	}
	return s.report(ctx, reporterID, reason, note, reportTarget{
		kind: ReportTargetReply, threadID: reply.ThreadID, replyID: uuid.NullUUID{UUID: reply.ID, Valid: true},
		authorID: reply.AuthorID, content: reply.Content,
	})
}

func (s *ThreadService) report(ctx context.Context, reporterID uuid.UUID, reason, note string, t reportTarget) error {
	note = strings.TrimSpace(note)
	if !reportReasons[reason] || utf8.RuneCountInString(note) > maxReportNoteRunes {
		return ErrInvalidReport
	}
	reporter, err := s.requireActiveUser(ctx, reporterID)
	if err != nil {
		return err
	}
	if t.authorID.Valid && t.authorID.UUID == reporterID {
		return ErrCannotReportOwn
	}
	if reporter.Role == RoleBot {
		n, err := s.repo.CountUserContentReportsSince(ctx, repository.CountUserContentReportsSinceParams{
			ReporterID: uuid.NullUUID{UUID: reporterID, Valid: true},
			Since:      time.Now().Add(-24 * time.Hour),
		})
		if err != nil {
			return err
		}
		if n >= BotReportDailyLimit {
			return ErrBotRateLimited
		}
	}

	err = s.repo.InTx(ctx, func(q repository.Querier) error {
		if _, err := q.CreateContentReport(ctx, repository.CreateContentReportParams{
			ReporterID:     uuid.NullUUID{UUID: reporterID, Valid: true},
			TargetKind:     t.kind,
			ThreadID:       uuid.NullUUID{UUID: t.threadID, Valid: true},
			ReplyID:        t.replyID,
			TargetAuthorID: t.authorID,
			TargetContent:  t.content,
			Reason:         reason,
			Note:           note,
		}); err != nil {
			return err
		}
		admins, err := q.ListActiveAdminIDs(ctx)
		if err != nil {
			return err
		}
		for _, admin := range admins {
			if _, err := q.UpsertReportNotification(ctx, repository.UpsertReportNotificationParams{
				RecipientID: admin,
				ActorID:     reporterID,
				ThreadID:    t.threadID,
				ReplyID:     t.replyID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if isUniqueConstraintViolation(err, "uq_content_reports_") {
		return ErrAlreadyReported
	}
	return err
}

type ReportView struct {
	ID            uuid.UUID
	TargetKind    string
	ThreadID      *uuid.UUID
	ReplyID       *uuid.UUID
	EventID       *uuid.UUID
	EventTitle    string
	TargetContent string
	TargetAuthor  *AuthorView
	Reporter      *AuthorView
	Reason        string
	Note          string
	Status        string
	CreatedAt     time.Time
	ResolvedAt    *time.Time
}

// AuthorView is a user as shown next to a post; nil when the user withdrew.
type AuthorView struct {
	ID          uuid.UUID
	DisplayName string
	Level       int32
	IsAdmin     bool
	IsBot       bool
	// ProfileImageURL is empty when the user has no avatar.
	ProfileImageURL string
}

func authorView(id uuid.NullUUID, name string, experience int32, isAdmin, isBot bool, profileImageURL string) *AuthorView {
	if !id.Valid {
		return nil
	}
	return &AuthorView{ID: id.UUID, DisplayName: name, Level: LevelForExperience(experience), IsAdmin: isAdmin, IsBot: isBot, ProfileImageURL: profileImageURL}
}

func ptrUUID(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := id.UUID
	return &v
}

// requireAdmin allows active (not banned) admins only; lookup failures other than a missing user surface as errors.
func (s *ThreadService) requireAdmin(ctx context.Context, userID uuid.UUID) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrReportsForbidden
	}
	if err != nil {
		return err
	}
	if user.Role != "ADMIN" || user.IsBanned {
		return ErrReportsForbidden
	}
	return nil
}

// ListReports returns reports with the given status, newest first. Admins only.
func (s *ThreadService) ListReports(ctx context.Context, adminID uuid.UUID, status, cursor string, limit int32) ([]ReportView, *string, error) {
	if err := s.requireAdmin(ctx, adminID); err != nil {
		return nil, nil, err
	}
	if status == "" {
		status = ReportStatusOpen
	}
	if !reportStatuses[status] {
		return nil, nil, ErrInvalidReport
	}
	if limit <= 0 {
		limit = DefaultThreadLimit
	}
	if limit > MaxThreadLimit {
		limit = MaxThreadLimit
	}
	params := repository.ListContentReportsParams{Status: status, RowLimit: limit + 1}
	if cursor != "" {
		c, err := decodeReplyCursor(cursor)
		if err != nil {
			return nil, nil, err
		}
		params.CursorID = uuid.NullUUID{UUID: c.ID, Valid: true}
		params.CursorCreatedAt = sql.NullTime{Time: c.CreatedAt, Valid: true}
	}
	rows, err := s.repo.ListContentReports(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	var next *string
	if int32(len(rows)) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		c := encodeReplyCursor(replyCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		next = &c
	}
	views := make([]ReportView, 0, len(rows))
	for _, r := range rows {
		v := ReportView{
			ID:            r.ID,
			TargetKind:    r.TargetKind,
			ThreadID:      ptrUUID(r.ThreadID),
			ReplyID:       ptrUUID(r.ReplyID),
			EventID:       ptrUUID(r.EventID),
			EventTitle:    r.EventTitle,
			TargetContent: r.TargetContent,
			TargetAuthor:  authorView(r.TargetAuthorID, r.TargetAuthorDisplayName, r.TargetAuthorExperience, r.TargetAuthorIsAdmin, r.TargetAuthorIsBot, r.TargetAuthorProfileImageUrl),
			Reporter:      authorView(r.ReporterID, r.ReporterDisplayName, r.ReporterExperience, r.ReporterIsAdmin, r.ReporterIsBot, r.ReporterProfileImageUrl),
			Reason:        r.Reason,
			Note:          r.Note,
			Status:        r.Status,
			CreatedAt:     r.CreatedAt,
		}
		if r.ResolvedAt.Valid {
			t := r.ResolvedAt.Time
			v.ResolvedAt = &t
		}
		views = append(views, v)
	}
	return views, next, nil
}

// DismissReport closes an open report without deleting the post. Admins only.
func (s *ThreadService) DismissReport(ctx context.Context, reportID, adminID uuid.UUID) error {
	if err := s.requireAdmin(ctx, adminID); err != nil {
		return err
	}
	n, err := s.repo.DismissContentReport(ctx, repository.DismissContentReportParams{
		ResolvedBy: uuid.NullUUID{UUID: adminID, Valid: true},
		ID:         reportID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrReportNotFound
	}
	return nil
}
