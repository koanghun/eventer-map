package handler

import (
	"context"
	"errors"
	"log"
	"net/http"

	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const maxReportRequestBodyBytes = 8 << 10

type reportFunc func(ctx context.Context, targetID, reporterID uuid.UUID, reason, note string) error

// ReportEventThread implements POST /event-threads/{threadId}/reports
func (s *Server) ReportEventThread(w http.ResponseWriter, r *http.Request, threadId openapi_types.UUID) {
	s.fileReport(w, r, "ReportEventThread", threadId, s.services.Thread.ReportThread)
}

// ReportEventThreadReply implements POST /event-thread-replies/{replyId}/reports
func (s *Server) ReportEventThreadReply(w http.ResponseWriter, r *http.Request, replyId openapi_types.UUID) {
	s.fileReport(w, r, "ReportEventThreadReply", replyId, s.services.Thread.ReportReply)
}

func (s *Server) fileReport(w http.ResponseWriter, r *http.Request, op string, targetID uuid.UUID, report reportFunc) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxReportRequestBodyBytes)
	var body ContentReportInput
	if err := ParseJSON(r, &body); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	note := ""
	if body.Note != nil {
		note = *body.Note
	}

	err := report(r.Context(), targetID, userID, string(body.Reason), note)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, service.ErrInvalidReport):
		RespondError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrCannotReportOwn):
		RespondErrorCode(w, http.StatusBadRequest, "CANNOT_REPORT_OWN_POST", err.Error())
	case errors.Is(err, service.ErrUserNotFound):
		RespondError(w, http.StatusUnauthorized, "user not authenticated")
	case errors.Is(err, service.ErrUserBanned):
		RespondError(w, http.StatusForbidden, "User is banned")
	case errors.Is(err, service.ErrThreadNotFound):
		RespondError(w, http.StatusNotFound, "Thread not found")
	case errors.Is(err, service.ErrReplyNotFound):
		RespondError(w, http.StatusNotFound, "Reply not found")
	case errors.Is(err, service.ErrAlreadyReported):
		RespondErrorCode(w, http.StatusConflict, "ALREADY_REPORTED", err.Error())
	case errors.Is(err, service.ErrBotRateLimited):
		RespondErrorCode(w, http.StatusTooManyRequests, "BOT_RATE_LIMITED", err.Error())
	default:
		log.Printf("[%s] report error (targetID=%s, userID=%s): %v", op, targetID, userID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to file report")
	}
}

func authorResponse(a *service.AuthorView) *EventThreadAuthor {
	if a == nil {
		return nil
	}
	return &EventThreadAuthor{Id: a.ID, DisplayName: a.DisplayName, Level: int(a.Level), IsAdmin: a.IsAdmin, IsBot: a.IsBot, ProfileImageUrl: nullableStringPtr(a.ProfileImageURL)}
}

// ListContentReports implements GET /content-reports
func (s *Server) ListContentReports(w http.ResponseWriter, r *http.Request, params ListContentReportsParams) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	status, cursor := "", ""
	if params.Status != nil {
		status = string(*params.Status)
	}
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultThreadLimit)

	views, next, err := s.services.Thread.ListReports(r.Context(), userID, status, cursor, limit)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrReportsForbidden):
			RespondError(w, http.StatusForbidden, "Admin only")
		case errors.Is(err, service.ErrInvalidThreadCursor), errors.Is(err, service.ErrInvalidReport):
			RespondError(w, http.StatusBadRequest, "Invalid cursor or status")
		default:
			log.Printf("[ListContentReports] ListReports error (userID=%s): %v", userID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to retrieve reports")
		}
		return
	}

	reports := make([]ContentReport, 0, len(views))
	for _, v := range views {
		item := ContentReport{
			Id:            v.ID,
			TargetKind:    ContentReportTargetKind(v.TargetKind),
			ThreadId:      v.ThreadID,
			ReplyId:       v.ReplyID,
			EventId:       v.EventID,
			TargetContent: v.TargetContent,
			TargetAuthor:  authorResponse(v.TargetAuthor),
			Reporter:      authorResponse(v.Reporter),
			Reason:        ContentReportReason(v.Reason),
			Note:          v.Note,
			Status:        ContentReportStatus(v.Status),
			CreatedAt:     v.CreatedAt,
			ResolvedAt:    v.ResolvedAt,
		}
		if v.EventID != nil {
			title := v.EventTitle
			item.EventTitle = &title
		}
		reports = append(reports, item)
	}
	RespondJSON(w, http.StatusOK, ContentReportListResponse{Reports: reports, NextCursor: next})
}

// DismissContentReport implements POST /content-reports/{reportId}/dismiss
func (s *Server) DismissContentReport(w http.ResponseWriter, r *http.Request, reportId openapi_types.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Thread.DismissReport(r.Context(), reportId, userID); err != nil {
		switch {
		case errors.Is(err, service.ErrReportsForbidden):
			RespondError(w, http.StatusForbidden, "Admin only")
		case errors.Is(err, service.ErrReportNotFound):
			RespondError(w, http.StatusNotFound, "Report not found")
		default:
			log.Printf("[DismissContentReport] DismissReport error (reportID=%s, userID=%s): %v", reportId, userID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to dismiss report")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
