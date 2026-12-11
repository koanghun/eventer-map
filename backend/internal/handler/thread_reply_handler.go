package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

func threadAuthor(id *uuid.UUID, name string, level int32, isAdmin, isBot bool, profileImageURL string) *EventThreadAuthor {
	if id == nil {
		return nil
	}
	return &EventThreadAuthor{
		Id:              openapi_types.UUID(*id),
		DisplayName:     name,
		Level:           int(level),
		IsAdmin:         isAdmin,
		IsBot:           isBot,
		ProfileImageUrl: nullableStringPtr(profileImageURL),
	}
}

func mapReplyViewToResponse(v service.ReplyView) EventThreadReply {
	return EventThreadReply{
		Id:        openapi_types.UUID(v.ID),
		ThreadId:  openapi_types.UUID(v.ThreadID),
		Author:    threadAuthor(v.AuthorID, v.AuthorDisplayName, v.AuthorLevel, v.AuthorIsAdmin, v.AuthorIsBot, v.AuthorProfileImageURL),
		Content:   v.Content,
		IsMine:    v.IsMine,
		CreatedAt: v.CreatedAt,
	}
}

// ListEventThreadReplies implements GET /event-threads/{threadId}/replies
func (s *Server) ListEventThreadReplies(w http.ResponseWriter, r *http.Request, threadId openapi_types.UUID, params ListEventThreadRepliesParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultThreadLimit)

	var viewerID *uuid.UUID
	if id, ok := optionalUserID(r); ok {
		viewerID = &id
	}

	views, nextCursor, err := s.services.Thread.ListReplies(r.Context(), threadId, viewerID, cursor, limit)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidThreadCursor):
			RespondError(w, http.StatusBadRequest, "Invalid cursor")
		case errors.Is(err, service.ErrThreadNotFound):
			RespondError(w, http.StatusNotFound, "Thread not found")
		default:
			log.Printf("[ListEventThreadReplies] ListReplies error (threadID=%s): %v", threadId, err)
			RespondError(w, http.StatusInternalServerError, "Failed to retrieve replies")
		}
		return
	}

	replies := make([]EventThreadReply, 0, len(views))
	for _, v := range views {
		replies = append(replies, mapReplyViewToResponse(v))
	}
	RespondJSON(w, http.StatusOK, EventThreadReplyListResponse{Replies: replies, NextCursor: nextCursor})
}

// CreateEventThreadReply implements POST /event-threads/{threadId}/replies
func (s *Server) CreateEventThreadReply(w http.ResponseWriter, r *http.Request, threadId openapi_types.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxThreadRequestBodyBytes)
	var body CreateEventThreadReplyJSONRequestBody
	if err := ParseJSON(r, &body); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	view, err := s.services.Thread.CreateReply(r.Context(), threadId, userID, body.Content)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidThreadContent):
			RespondError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, service.ErrUserNotFound):
			RespondError(w, http.StatusUnauthorized, "user not authenticated")
		case errors.Is(err, service.ErrUserBanned):
			RespondError(w, http.StatusForbidden, "User is banned")
		case errors.Is(err, service.ErrThreadNotFound):
			RespondError(w, http.StatusNotFound, "Thread not found")
		case errors.Is(err, service.ErrBotRateLimited):
			RespondErrorCode(w, http.StatusTooManyRequests, "BOT_RATE_LIMITED", err.Error())
		default:
			log.Printf("[CreateEventThreadReply] CreateReply error (threadID=%s, userID=%s): %v", threadId, userID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to create reply")
		}
		return
	}

	RespondJSON(w, http.StatusCreated, mapReplyViewToResponse(*view))
}

// DeleteEventThreadReply implements DELETE /event-thread-replies/{replyId}
func (s *Server) DeleteEventThreadReply(w http.ResponseWriter, r *http.Request, replyId openapi_types.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	if err := s.services.Thread.DeleteReply(r.Context(), replyId, userID); err != nil {
		switch {
		case errors.Is(err, service.ErrReplyNotFound):
			RespondError(w, http.StatusNotFound, "Reply not found")
		case errors.Is(err, service.ErrReplyForbidden):
			RespondError(w, http.StatusForbidden, "Not allowed to delete this reply")
		default:
			log.Printf("[DeleteEventThreadReply] DeleteReply error (replyID=%s, userID=%s): %v", replyId, userID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to delete reply")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ListMyNotifications implements GET /users/me/notifications
func (s *Server) ListMyNotifications(w http.ResponseWriter, r *http.Request, params ListMyNotificationsParams) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultThreadLimit)
	unreadOnly := params.UnreadOnly != nil && *params.UnreadOnly

	page, err := s.services.Notification.List(r.Context(), userID, cursor, limit, unreadOnly)
	if err != nil {
		if errors.Is(err, service.ErrInvalidThreadCursor) {
			RespondError(w, http.StatusBadRequest, "Invalid cursor")
			return
		}
		log.Printf("[ListMyNotifications] List error (userID=%s): %v", userID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to retrieve notifications")
		return
	}

	items := make([]UserNotification, 0, len(page.Notifications))
	for _, n := range page.Notifications {
		item := UserNotification{
			Id:         openapi_types.UUID(n.ID),
			Kind:       UserNotificationKind(n.Kind),
			Actor:      threadAuthor(n.ActorID, n.ActorDisplayName, n.ActorLevel, n.ActorIsAdmin, n.ActorIsBot, n.ActorProfileImageURL),
			EventId:    openapi_types.UUID(n.EventID),
			EventTitle: n.EventTitle,
			ThreadId:   openapi_types.UUID(n.ThreadID),
			Content:    n.Content,
			IsRead:     n.IsRead,
			CreatedAt:  n.CreatedAt,
		}
		if n.ReplyID != nil {
			rid := openapi_types.UUID(*n.ReplyID)
			item.ReplyId = &rid
		}
		items = append(items, item)
	}
	RespondJSON(w, http.StatusOK, UserNotificationListResponse{
		Notifications: items,
		NextCursor:    page.NextCursor,
		UnreadCount:   int(page.UnreadCount),
		FetchedAt:     page.FetchedAt,
	})
}

// MarkMyNotificationsRead implements POST /users/me/notifications/read
func (s *Server) MarkMyNotificationsRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var readBefore *time.Time
	if r.Body != nil {
		var body MarkMyNotificationsReadJSONRequestBody
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		if err != nil && !errors.Is(err, io.EOF) {
			RespondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		readBefore = body.ReadBefore
	}

	if err := s.services.Notification.MarkRead(r.Context(), userID, readBefore); err != nil {
		log.Printf("[MarkMyNotificationsRead] MarkRead error (userID=%s): %v", userID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to mark notifications read")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
