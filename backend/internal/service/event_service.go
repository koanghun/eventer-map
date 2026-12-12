package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

var (
	ErrUserBanned                   = errors.New("user is banned")
	ErrNotAttendee                  = errors.New("only attendees can rate the event")
	ErrInvalidScore                 = errors.New("score must be between 1 and 5")
	ErrMyActionAuthRequired         = errors.New("authenticated user is required for myAction filter")
	ErrFollowingArtistsAuthRequired = errors.New("authenticated user is required for followingArtists filter")
	ErrConflictingEventFilters      = errors.New("conflicting event filters")
	ErrInvalidActionStatus          = errors.New("action status must be 1 or 2")
	ErrInvalidUltraOrangeAmount     = errors.New("ultra orange amount must be between 1 and 100")
	ErrInsufficientUltraOrange      = errors.New("not enough ultra oranges")
	ErrEventAlreadyEnded            = errors.New("event has already ended")
	ErrEventNotApproved             = errors.New("ultra oranges can only be used on approved events")
)

const (
	// MaxUltraOrangePerUse 는 한 번에 꺾을 수 있는 UO 최대 개수입니다.
	MaxUltraOrangePerUse int32 = 100
	// MaxBotUltraOrangePerUse 는 봇이 한 번 머무는 동안 꺾을 수 있는 최대 개수입니다. 스레드 하나로 얻는 양과 같습니다.
	MaxBotUltraOrangePerUse int32 = 5
	// UltraOrangeMinutesPerUnit 은 UO 1개당 효과가 연장되는 시간(분)입니다.
	UltraOrangeMinutesPerUnit int32 = 10
)

const (
	DefaultEventLimit int32 = 50
	MaxEventLimit     int32 = 100
	// 출연자/공연장 검색은 기간 제한이 없으므로 시작 시각순으로 더 많이 반환한다
	MaxEntityEventLimit int32   = 200
	MaxViewportLatSpan  float64 = 28.0
	MaxViewportLngSpan  float64 = 36.0
)

type ListEventsFilter struct {
	MinLat           *float64
	MaxLat           *float64
	MinLng           *float64
	MaxLng           *float64
	StartTimeFrom    *time.Time
	StartTimeTo      *time.Time
	VenueID          *uuid.UUID
	ArtistID         *uuid.UUID
	Status           *string
	Categories       []string
	UserID           *uuid.UUID
	ActionStatus     *int32
	FollowingArtists bool
	CreatedAfter     *time.Time
	Limit            int32
}

type eventListRepository interface {
	ListEvents(ctx context.Context, arg repository.ListEventsParams) ([]repository.ListEventsRow, error)
	ListEventsByArtist(ctx context.Context, arg repository.ListEventsByArtistParams) ([]repository.ListEventsByArtistRow, error)
	ListEventsByVenue(ctx context.Context, arg repository.ListEventsByVenueParams) ([]repository.ListEventsByVenueRow, error)
	ListMyActionEvents(ctx context.Context, arg repository.ListMyActionEventsParams) ([]repository.ListMyActionEventsRow, error)
	ListFollowingArtistsEventsForMap(ctx context.Context, arg repository.ListFollowingArtistsEventsForMapParams) ([]repository.ListFollowingArtistsEventsForMapRow, error)
}

type CreateEventInput struct {
	Title        string
	VenueID      uuid.UUID
	ArtistIDs    []uuid.UUID
	OpeningTime  *time.Time
	StartTime    time.Time
	EndTime      time.Time
	RelatedLinks []string
	AuthorID     uuid.UUID
	EventType    string
	// Category 가 비어 있으면 등록 시 OTHER, 수정 시 기존 값을 유지합니다.
	Category string
}

const (
	EventTypeSingle = "SINGLE"
	EventTypePeriod = "PERIOD"
)

var ErrEventTypeImmutable = errors.New("eventType cannot be changed after creation")

const EventCategoryOther = "OTHER"

var eventCategories = map[string]struct{}{
	"LIVE": {}, "EXHIBITION": {}, "POPUP_STORE": {}, "FAN_MEETING": {}, "TALK_SHOW": {},
	"FESTIVAL": {}, "READING": {}, "MUSICAL": {}, "PLAY": {}, EventCategoryOther: {},
}

func IsValidEventCategory(c string) bool {
	_, ok := eventCategories[c]
	return ok
}

func normalizeEventType(t string) string {
	if t == EventTypePeriod {
		return EventTypePeriod
	}
	return EventTypeSingle
}

type EventDetail struct {
	Event         repository.Event
	Venue         *repository.Venue
	Artists       []repository.Artist
	AttendeeCount int32
	MyRating      *int32
}

type EventService struct {
	repo     Store
	listRepo eventListRepository
}

func NewEventService(repo Store) *EventService {
	return &EventService{repo: repo, listRepo: repo}
}

func newEventServiceWithListRepo(listRepo eventListRepository) *EventService {
	return &EventService{listRepo: listRepo}
}

type commonEventListFilter struct {
	MinLat        sql.NullFloat64
	MaxLat        sql.NullFloat64
	MinLng        sql.NullFloat64
	MaxLng        sql.NullFloat64
	StartTimeFrom sql.NullTime
	StartTimeTo   sql.NullTime
	VenueID       uuid.NullUUID
	ArtistID      uuid.NullUUID
	Status        sql.NullString
	Categories    []string
	QueryLimit    int32
}

func clampAxisValue(v, domainMin, domainMax float64) float64 {
	if v < domainMin {
		return domainMin
	}
	if v > domainMax {
		return domainMax
	}
	return v
}

func clampAxisBounds(minPtr, maxPtr *float64, domainMin, domainMax, maxSpan float64) (sql.NullFloat64, sql.NullFloat64) {
	var minOut, maxOut sql.NullFloat64
	hasMin := minPtr != nil && !math.IsNaN(*minPtr) && !math.IsInf(*minPtr, 0)
	hasMax := maxPtr != nil && !math.IsNaN(*maxPtr) && !math.IsInf(*maxPtr, 0)

	if hasMin && hasMax {
		minV := clampAxisValue(*minPtr, domainMin, domainMax)
		maxV := clampAxisValue(*maxPtr, domainMin, domainMax)
		if minV > maxV {
			minV, maxV = maxV, minV
		}
		if maxV-minV > maxSpan {
			mid := (minV + maxV) / 2
			half := maxSpan / 2
			minV = mid - half
			maxV = mid + half
		}
		minOut = sql.NullFloat64{Float64: minV, Valid: true}
		maxOut = sql.NullFloat64{Float64: maxV, Valid: true}
		return minOut, maxOut
	}

	if hasMin {
		minOut = sql.NullFloat64{Float64: clampAxisValue(*minPtr, domainMin, domainMax), Valid: true}
	}
	if hasMax {
		maxOut = sql.NullFloat64{Float64: clampAxisValue(*maxPtr, domainMin, domainMax), Valid: true}
	}
	return minOut, maxOut
}

func buildCommonEventListFilter(filter ListEventsFilter, queryLimit int32) commonEventListFilter {
	minLat, maxLat := clampAxisBounds(filter.MinLat, filter.MaxLat, -90.0, 90.0, MaxViewportLatSpan)
	minLng, maxLng := clampAxisBounds(filter.MinLng, filter.MaxLng, -180.0, 180.0, MaxViewportLngSpan)

	out := commonEventListFilter{
		MinLat:     minLat,
		MaxLat:     maxLat,
		MinLng:     minLng,
		MaxLng:     maxLng,
		Categories: filter.Categories,
		QueryLimit: queryLimit,
	}
	if filter.StartTimeFrom != nil {
		out.StartTimeFrom = sql.NullTime{Time: *filter.StartTimeFrom, Valid: true}
	}
	if filter.StartTimeTo != nil {
		out.StartTimeTo = sql.NullTime{Time: *filter.StartTimeTo, Valid: true}
	}
	if filter.VenueID != nil && *filter.VenueID != uuid.Nil {
		out.VenueID = uuid.NullUUID{UUID: *filter.VenueID, Valid: true}
	}
	if filter.ArtistID != nil && *filter.ArtistID != uuid.Nil {
		out.ArtistID = uuid.NullUUID{UUID: *filter.ArtistID, Valid: true}
	}
	if filter.Status != nil && *filter.Status != "" {
		out.Status = sql.NullString{String: *filter.Status, Valid: true}
	}
	return out
}

func (s *EventService) ListEvents(ctx context.Context, filter ListEventsFilter) ([]repository.ListEventsRow, bool, error) {
	isPersonalFilter := filter.FollowingArtists || filter.ActionStatus != nil || filter.UserID != nil
	hasArtist := filter.ArtistID != nil && *filter.ArtistID != uuid.Nil
	hasVenue := filter.VenueID != nil && *filter.VenueID != uuid.Nil
	isEntitySearch := !isPersonalFilter && (hasArtist || hasVenue)

	maxLimit := MaxEventLimit
	if isEntitySearch {
		maxLimit = MaxEntityEventLimit
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultEventLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}

	// Fetch 1 extra row to determine hasMore without COUNT(*) query
	common := buildCommonEventListFilter(filter, limit+1)

	var rows []repository.ListEventsRow
	if filter.FollowingArtists && (filter.ActionStatus != nil || (filter.ArtistID != nil && *filter.ArtistID != uuid.Nil)) {
		return nil, false, ErrConflictingEventFilters
	}
	if !filter.FollowingArtists && filter.CreatedAfter != nil {
		return nil, false, ErrConflictingEventFilters
	}

	if filter.FollowingArtists {
		if filter.UserID == nil || *filter.UserID == uuid.Nil {
			return nil, false, ErrFollowingArtistsAuthRequired
		}

		var createdAfter sql.NullTime
		if filter.CreatedAfter != nil {
			createdAfter = sql.NullTime{Time: filter.CreatedAfter.UTC(), Valid: true}
		}

		followedRows, err := s.listRepo.ListFollowingArtistsEventsForMap(ctx, repository.ListFollowingArtistsEventsForMapParams{
			UserID:        *filter.UserID,
			CreatedAfter:  createdAfter,
			MinLat:        common.MinLat,
			MaxLat:        common.MaxLat,
			MinLng:        common.MinLng,
			MaxLng:        common.MaxLng,
			StartTimeFrom: common.StartTimeFrom,
			StartTimeTo:   common.StartTimeTo,
			VenueID:       common.VenueID,
			Status:        common.Status,
			Categories:    common.Categories,
			Limit:         common.QueryLimit,
		})
		if err != nil {
			return nil, false, err
		}

		rows = make([]repository.ListEventsRow, len(followedRows))
		for i, r := range followedRows {
			rows[i] = repository.ListEventsRow(r)
		}
	} else if filter.ActionStatus != nil || filter.UserID != nil {
		if filter.UserID == nil || *filter.UserID == uuid.Nil {
			return nil, false, ErrMyActionAuthRequired
		}
		if filter.ActionStatus == nil || (*filter.ActionStatus != 1 && *filter.ActionStatus != 2) {
			return nil, false, ErrInvalidActionStatus
		}

		actionRows, err := s.listRepo.ListMyActionEvents(ctx, repository.ListMyActionEventsParams{
			UserID:        *filter.UserID,
			ActionStatus:  *filter.ActionStatus,
			MinLat:        common.MinLat,
			MaxLat:        common.MaxLat,
			MinLng:        common.MinLng,
			MaxLng:        common.MaxLng,
			StartTimeFrom: common.StartTimeFrom,
			StartTimeTo:   common.StartTimeTo,
			VenueID:       common.VenueID,
			ArtistID:      common.ArtistID,
			Status:        common.Status,
			Categories:    common.Categories,
			Limit:         common.QueryLimit,
		})
		if err != nil {
			return nil, false, err
		}

		rows = make([]repository.ListEventsRow, len(actionRows))
		for i, r := range actionRows {
			rows[i] = repository.ListEventsRow(r)
		}
	} else if common.ArtistID.Valid {
		// event_artists에서 출발해야 출연자 인덱스를 사용한다 (ListEvents의 OR EXISTS 필터는 기간 내 전체 이벤트를 스캔)
		artistRows, err := s.listRepo.ListEventsByArtist(ctx, repository.ListEventsByArtistParams{
			ArtistID:      common.ArtistID.UUID,
			MinLat:        common.MinLat,
			MaxLat:        common.MaxLat,
			MinLng:        common.MinLng,
			MaxLng:        common.MaxLng,
			StartTimeFrom: common.StartTimeFrom,
			StartTimeTo:   common.StartTimeTo,
			VenueID:       common.VenueID,
			Status:        common.Status,
			Categories:    common.Categories,
			Limit:         common.QueryLimit,
		})
		if err != nil {
			return nil, false, err
		}

		rows = make([]repository.ListEventsRow, len(artistRows))
		for i, r := range artistRows {
			rows[i] = repository.ListEventsRow(r)
		}
	} else if common.VenueID.Valid {
		// 지도 조회(ListEvents)는 참가자순을 유지하고, 공연장 검색만 시작 시각순으로 자른다
		venueRows, err := s.listRepo.ListEventsByVenue(ctx, repository.ListEventsByVenueParams{
			VenueID:       common.VenueID,
			MinLat:        common.MinLat,
			MaxLat:        common.MaxLat,
			MinLng:        common.MinLng,
			MaxLng:        common.MaxLng,
			StartTimeFrom: common.StartTimeFrom,
			StartTimeTo:   common.StartTimeTo,
			Status:        common.Status,
			Categories:    common.Categories,
			Limit:         common.QueryLimit,
		})
		if err != nil {
			return nil, false, err
		}

		rows = make([]repository.ListEventsRow, len(venueRows))
		for i, r := range venueRows {
			rows[i] = repository.ListEventsRow(r)
		}
	} else {
		var err error
		rows, err = s.listRepo.ListEvents(ctx, repository.ListEventsParams{
			MinLat:        common.MinLat,
			MaxLat:        common.MaxLat,
			MinLng:        common.MinLng,
			MaxLng:        common.MaxLng,
			StartTimeFrom: common.StartTimeFrom,
			StartTimeTo:   common.StartTimeTo,
			VenueID:       common.VenueID,
			ArtistID:      common.ArtistID,
			Status:        common.Status,
			Categories:    common.Categories,
			Limit:         common.QueryLimit,
		})
		if err != nil {
			return nil, false, err
		}
	}

	hasMore := false
	if int32(len(rows)) > limit {
		hasMore = true
		rows = rows[:limit]
	}

	return rows, hasMore, nil
}

// UltraOrangeResult 는 울트라 오렌지 사용 후 이벤트 효과와 유저 잔액입니다.
type UltraOrangeResult struct {
	Count     int32
	ExpiresAt time.Time
	Remaining int32
}

// UseUltraOrange 는 유저의 울트라 오렌지(tokens)를 소모해 이벤트 효과를 누적·연장합니다.
// 봇은 도착한 이벤트에서만, 한 번 머무는 동안 한 번만 쓸 수 있습니다.
func (s *EventService) UseUltraOrange(ctx context.Context, userID, eventID uuid.UUID, amount int32) (_ *UltraOrangeResult, retErr error) {
	defer translateNotFound(&retErr)
	if amount < 1 || amount > MaxUltraOrangePerUse {
		return nil, ErrInvalidUltraOrangeAmount
	}
	actor, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return nil, err
	}
	isBot := actor.Role == RoleBot
	if isBot && amount > MaxBotUltraOrangePerUse {
		return nil, fmt.Errorf("%w (bot accounts: at most %d)", ErrInvalidUltraOrangeAmount, MaxBotUltraOrangePerUse)
	}
	// 관리자는 UO 무제한: 잔액을 차감하지 않는다
	unlimited := actor.Role == "ADMIN"

	var result UltraOrangeResult
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		// 봇의 스레드 작성·출발, 이벤트 삭제와 같은 순서(위치 → 이벤트)로 잠가 교착을 피한다
		if isBot {
			if err := claimMascotUltraOrange(ctx, q, userID, eventID); err != nil {
				return err
			}
		}
		event, err := q.GetEventForUpdate(ctx, eventID)
		if err != nil {
			return err
		}
		// 승인 전 이벤트를 UO로 지도에 상시 노출시키는 것을 막는다
		if event.Status != "APPROVED" {
			return ErrEventNotApproved
		}
		if !event.EndTime.After(time.Now()) {
			return ErrEventAlreadyEnded
		}
		if !unlimited {
			spent, err := q.SpendUserTokens(ctx, repository.SpendUserTokensParams{Amount: amount, UserID: userID})
			if err != nil {
				return err
			}
			if spent == 0 {
				return ErrInsufficientUltraOrange
			}
		}
		boost, err := q.AddEventUltraOrange(ctx, repository.AddEventUltraOrangeParams{
			Amount:          amount,
			DurationMinutes: amount * UltraOrangeMinutesPerUnit,
			ID:              eventID,
		})
		if err != nil {
			return err
		}
		user, err := q.GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		result = UltraOrangeResult{
			Count:     boost.UltraOrangeCount,
			ExpiresAt: boost.UltraOrangeExpiresAt.Time,
			Remaining: user.Tokens,
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *EventService) GetEventDetail(ctx context.Context, id uuid.UUID) (_ *EventDetail, retErr error) {
	defer translateNotFound(&retErr)
	event, err := s.repo.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := &EventDetail{
		Event: event,
	}

	if event.VenueID.Valid {
		if venue, err := s.repo.GetVenue(ctx, event.VenueID.UUID); err == nil {
			detail.Venue = &venue
		}
	}

	if artists, err := s.repo.GetArtistsForEvent(ctx, id); err == nil {
		detail.Artists = artists
	}

	if attendeeCount, err := s.repo.CountEventAttendees(ctx, id); err == nil {
		detail.AttendeeCount = attendeeCount
	}

	return detail, nil
}

func (s *EventService) CreateEvent(ctx context.Context, input CreateEventInput) (*EventDetail, error) {
	user, err := getActiveHumanUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}
	status := initialEntityStatus(user)

	relatedLinks := input.RelatedLinks
	if relatedLinks == nil {
		relatedLinks = []string{}
	}

	params := repository.CreateEventParams{
		Title:        strings.TrimSpace(input.Title),
		VenueID:      uuid.NullUUID{UUID: input.VenueID, Valid: input.VenueID != uuid.Nil},
		StartTime:    input.StartTime,
		EndTime:      input.EndTime,
		RelatedLinks: relatedLinks,
		Status:       status,
		AuthorID:     uuid.NullUUID{UUID: input.AuthorID, Valid: input.AuthorID != uuid.Nil},
		EventType:    normalizeEventType(input.EventType),
		Category:     EventCategoryOther,
	}
	if IsValidEventCategory(input.Category) {
		params.Category = input.Category
	}

	if input.OpeningTime != nil {
		params.OpeningTime = sql.NullTime{Time: *input.OpeningTime, Valid: true}
	}

	var createdEvent repository.Event
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		var err error
		createdEvent, err = q.CreateEvent(ctx, params)
		if err != nil {
			return err
		}

		for _, artistID := range input.ArtistIDs {
			if artistID == uuid.Nil {
				continue
			}
			if err := q.AddArtistToEvent(ctx, repository.AddArtistToEventParams{
				EventID:  createdEvent.ID,
				ArtistID: artistID,
			}); err != nil {
				return err
			}
		}
		return awardPoints(ctx, q, input.AuthorID, PointCreateEvent)
	}); err != nil {
		return nil, err
	}

	return s.GetEventDetail(ctx, createdEvent.ID)
}

func (s *EventService) UpdateEvent(ctx context.Context, eventID uuid.UUID, input CreateEventInput) (_ *EventDetail, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}

	oldEvent, err := s.repo.GetEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}

	if err := canMutateEntity(user, oldEvent.Status, oldEvent.AuthorID); err != nil {
		return nil, err
	}
	if normalizeEventType(input.EventType) != oldEvent.EventType {
		return nil, ErrEventTypeImmutable
	}

	relatedLinks := input.RelatedLinks
	if relatedLinks == nil {
		relatedLinks = []string{}
	}

	params := repository.UpdateEventParams{
		ID:               eventID,
		Title:            sql.NullString{String: strings.TrimSpace(input.Title), Valid: true},
		VenueID:          uuid.NullUUID{UUID: input.VenueID, Valid: input.VenueID != uuid.Nil},
		ClearOpeningTime: input.OpeningTime == nil,
		StartTime:        sql.NullTime{Time: input.StartTime, Valid: true},
		EndTime:          sql.NullTime{Time: input.EndTime, Valid: true},
		RelatedLinks:     relatedLinks,
		Category:         sql.NullString{String: input.Category, Valid: IsValidEventCategory(input.Category)},
	}

	if input.OpeningTime != nil {
		params.OpeningTime = sql.NullTime{Time: *input.OpeningTime, Valid: true}
	}

	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		// 투표·자동 승격과 겹치지 않도록 행을 잠그고, 그 사이 승인됐는지 다시 확인합니다.
		before, err := q.GetEventForUpdate(ctx, eventID)
		if err != nil {
			return err
		}
		if err := canMutateEntity(user, before.Status, before.AuthorID); err != nil {
			return err
		}
		oldArtists, err := q.GetArtistsForEvent(ctx, eventID)
		if err != nil {
			return err
		}

		after, err := q.UpdateEvent(ctx, params)
		if err != nil {
			return err
		}

		if err := q.ClearArtistsFromEvent(ctx, eventID); err != nil {
			return err
		}

		for _, artistID := range input.ArtistIDs {
			if artistID == uuid.Nil {
				continue
			}
			if err := q.AddArtistToEvent(ctx, repository.AddArtistToEventParams{
				EventID:  eventID,
				ArtistID: artistID,
			}); err != nil {
				return err
			}
		}

		// 공연장 및 출연자들의 평점을 이벤트 평균 평점 기준으로 재계산하여 동기화
		if before.VenueID.Valid && before.VenueID.UUID != input.VenueID {
			_ = q.RecalculateVenueRatingFromEvents(ctx, before.VenueID.UUID)
		}
		if input.VenueID != uuid.Nil {
			_ = q.RecalculateVenueRatingFromEvents(ctx, input.VenueID)
		}
		for _, oa := range oldArtists {
			_ = q.RecalculateArtistRatingFromEvents(ctx, oa.ID)
		}
		_ = q.RecalculateEventArtistsRatingFromEvents(ctx, eventID)

		if authorEditInvalidatesVotes(user, before.CreditScore, eventContentChanged(before, after, oldArtists, input.ArtistIDs)) {
			return resetCreditVotes(ctx, q, q.ResetEventCreditVotes, eventID)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return s.GetEventDetail(ctx, eventID)
}

func (s *EventService) GetUserRating(ctx context.Context, eventID, userID uuid.UUID) (*int32, error) {
	r, err := s.repo.GetUserRatingForEvent(ctx, repository.GetUserRatingForEventParams{
		UserID:  userID,
		EventID: eventID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	score := r.Score
	return &score, nil
}

func (s *EventService) RateEvent(ctx context.Context, eventID, userID uuid.UUID, score int32) error {
	if score < 1 || score > 5 {
		return ErrInvalidScore
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := rejectBot(user); err != nil {
		return err
	}

	return s.repo.InTx(ctx, func(q repository.Querier) error {
		// 잠금 순서: (유저, 이벤트) advisory lock → 이벤트 행. PutEventAction·DeleteEventRating과 같은 순서여야 데드락이 없습니다.
		if err := q.LockUserEventAction(ctx, repository.LockUserEventActionParams{UserID: userID, EventID: eventID}); err != nil {
			return err
		}
		event, err := q.GetEventForUpdate(ctx, eventID)
		if err != nil {
			return err
		}

		actionStatus, err := q.GetUserEventAction(ctx, repository.GetUserEventActionParams{
			UserID:  userID,
			EventID: eventID,
		})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil || actionStatus != 2 {
			return ErrNotAttendee
		}

		prevRating, err := q.GetUserRatingForEvent(ctx, repository.GetUserRatingForEventParams{
			UserID:  userID,
			EventID: eventID,
		})

		var scoreDelta float64
		var countDelta int32

		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				scoreDelta = float64(score)
				countDelta = 1
			} else {
				return err
			}
		} else {
			scoreDelta = float64(score - prevRating.Score)
			countDelta = 0
		}

		inserted, err := q.RateEvent(ctx, repository.RateEventParams{
			UserID:  userID,
			EventID: eventID,
			Score:   score,
		})
		if err != nil {
			return err
		}

		if scoreDelta != 0 || countDelta != 0 {
			if err := q.UpdateEventRating(ctx, repository.UpdateEventRatingParams{
				ScoreDelta: scoreDelta,
				CountDelta: countDelta,
				ID:         eventID,
			}); err != nil {
				return err
			}

			// 이벤트 평점이 갱신되면 해당 공연장(해당 공연장에서 개최한 이벤트들의 평균 평점)과
			// 참가 출연자(해당 출연자가 참가한 이벤트들의 평균 평점)를 즉시 재계산
			if event.VenueID.Valid {
				if err := q.RecalculateVenueRatingFromEvents(ctx, event.VenueID.UUID); err != nil {
					return err
				}
			}

			if err := q.RecalculateEventArtistsRatingFromEvents(ctx, eventID); err != nil {
				return err
			}
		}

		if !inserted {
			return nil
		}
		return awardPoints(ctx, q, userID, PointRateEvent)
	})
}

func removeUserEventRatingTx(ctx context.Context, q repository.Querier, eventID, userID uuid.UUID) error {
	prevScore, err := q.DeleteUserEventRating(ctx, repository.DeleteUserEventRatingParams{
		UserID:  userID,
		EventID: eventID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}

	if err := q.UpdateEventRating(ctx, repository.UpdateEventRatingParams{
		ScoreDelta: -float64(prevScore),
		CountDelta: -1,
		ID:         eventID,
	}); err != nil {
		return err
	}

	event, err := q.GetEvent(ctx, eventID)
	if err == nil {
		if event.VenueID.Valid {
			_ = q.RecalculateVenueRatingFromEvents(ctx, event.VenueID.UUID)
		}
		_ = q.RecalculateEventArtistsRatingFromEvents(ctx, eventID)
	}

	return revokePoints(ctx, q, PointRateEvent, userID)
}

func (s *EventService) DeleteEventRating(ctx context.Context, eventID, userID uuid.UUID) error {
	return s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := q.LockUserEventAction(ctx, repository.LockUserEventActionParams{UserID: userID, EventID: eventID}); err != nil {
			return err
		}
		return removeUserEventRatingTx(ctx, q, eventID, userID)
	})
}

func (s *EventService) PutEventAction(ctx context.Context, userID, eventID uuid.UUID, status int32) error {
	// Attending feeds attendee counts and points; bots may bookmark but never attend.
	if status == 2 {
		user, err := s.repo.GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		if err := rejectBot(user); err != nil {
			return err
		}
	}
	return s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := q.LockUserEventAction(ctx, repository.LockUserEventActionParams{UserID: userID, EventID: eventID}); err != nil {
			return err
		}
		if status == 2 {
			started, err := q.AttendEvent(ctx, repository.AttendEventParams{UserID: userID, EventID: eventID})
			if err != nil || started == 0 {
				return err
			}
			return awardPoints(ctx, q, userID, PointAttendEvent)
		}

		// '참가' 상태(status=2)에서 해제(status=0)하거나 다른 상태로 변경 시 평점도 삭제
		if err := removeUserEventRatingTx(ctx, q, eventID, userID); err != nil {
			return err
		}
		left, err := q.LeaveEventAttendance(ctx, repository.LeaveEventAttendanceParams{UserID: userID, EventID: eventID})
		if err != nil {
			return err
		}
		if left == 1 {
			if err := revokePoints(ctx, q, PointAttendEvent, userID); err != nil {
				return err
			}
		}

		if status == 0 {
			return q.DeleteUserEventAction(ctx, repository.DeleteUserEventActionParams{
				UserID:  userID,
				EventID: eventID,
			})
		}
		return q.UpsertUserEventAction(ctx, repository.UpsertUserEventActionParams{
			UserID:  userID,
			EventID: eventID,
			Status:  status,
		})
	})
}

func (s *EventService) GetEventAttendees(ctx context.Context, viewerID, eventID uuid.UUID, limit, offset int32) ([]repository.GetEventAttendeesRow, error) {
	return s.repo.GetEventAttendees(ctx, repository.GetEventAttendeesParams{
		EventID:   eventID,
		BlockerID: viewerID,
		Limit:     limit,
		Offset:    offset,
	})
}

func (s *EventService) DeleteEvent(ctx context.Context, eventID, userID uuid.UUID) (retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return err
	}
	ev, err := s.repo.GetEvent(ctx, eventID)
	if err != nil {
		return err
	}
	if err := canMutateEntity(user, ev.Status, ev.AuthorID); err != nil {
		return err
	}

	return s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := q.LockMascotLocationsByEvent(ctx, eventID); err != nil {
			return err
		}
		oldArtists, _ := q.GetArtistsForEvent(ctx, eventID)

		deleted, err := q.DeleteEvent(ctx, eventID)
		if err != nil {
			return err
		}
		if ev.VenueID.Valid {
			_ = q.RecalculateVenueRatingFromEvents(ctx, ev.VenueID.UUID)
		}
		for _, oa := range oldArtists {
			_ = q.RecalculateArtistRatingFromEvents(ctx, oa.ID)
		}

		// 승인된 이벤트는 관리자가 삭제해도 작성 포인트를 회수하지 않습니다.
		if deleted.Status != "PENDING" {
			return nil
		}
		return revokeAuthorPoints(ctx, q, PointCreateEvent, deleted.AuthorID)
	})
}

func (s *EventService) ApproveEvent(ctx context.Context, eventID, userID uuid.UUID) (_ *EventDetail, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return nil, err
	}
	if user.Role != "ADMIN" {
		return nil, ErrForbidden
	}
	if _, err := s.repo.ApproveEvent(ctx, eventID); err != nil {
		return nil, err
	}
	return s.GetEventDetail(ctx, eventID)
}
