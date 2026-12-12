package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/storage"

	"github.com/google/uuid"
)

const (
	MinCreditVotes          int32 = 5
	PromoteScoreThreshold   int32 = 5
	DeleteScoreThreshold    int32 = -5
	SustainedCreditDuration       = 24 * time.Hour

	MinTrustVotes          int32 = 5
	MinApplyTrustThreshold int32 = 5
	MaxApplyTrustThreshold int32 = 10
	RejectTrustThreshold   int32 = -5
	SustainedTrustDuration       = 0
	ModificationRequestTTL       = 7 * 24 * time.Hour

	lifecycleCheckInterval = 30 * time.Second
)

var (
	ErrInvalidCreditScore          = errors.New("score must be -1, 0, or 1")
	ErrSelfVoteNotAllowed          = errors.New("author cannot vote on their own submission")
	ErrEntityNotOfficial           = errors.New("modification requests are only allowed on approved entities")
	ErrInvalidEventSchedule        = errors.New("proposed schedule must end after it starts")
	ErrModificationAlreadyResolved = errors.New("modification request is already resolved")
	ErrCreditVoteClosed            = errors.New("credit votes are only accepted while the entity is pending")
	ErrForbidden                   = errors.New("forbidden")
	ErrInvalidEntityType           = errors.New("entityType must be EVENT, ARTIST, or VENUE")
	ErrEmptyModification           = errors.New("proposedData must not be empty")
	ErrDuplicateModification       = errors.New("identical modification request already exists")
)

type CreditVoteResult struct {
	ID              uuid.UUID
	Status          string
	CreditScore     int32
	CreditCount     int32
	MyCreditScore   int32
	HighCreditSince *time.Time
	LowCreditSince  *time.Time
}

type CreateModificationRequestInput struct {
	EntityType   string
	EntityID     uuid.UUID
	AuthorID     uuid.UUID
	ProposedData map[string]interface{}
	Reason       string
}

type ModificationRequestDetail struct {
	ID                uuid.UUID
	EntityType        string
	EntityID          uuid.UUID
	AuthorID          *uuid.UUID
	AuthorDisplayName *string
	AuthorLevel       *int32
	AuthorIsAdmin     bool
	ProposedData      map[string]interface{}
	Reason            string
	Status            string
	TrustScore        int32
	TrustCount        int32
	// RequiredTrustScore is the trust score at which the request is applied (see requiredTrustScore).
	RequiredTrustScore int32
	MyTrustScore       int32
	HighTrustSince     *time.Time
	LowTrustSince      *time.Time
	ResolvedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type CreditService struct {
	repo             Store
	uploader         storage.Uploader
	lastLifecycleRun atomic.Int64
}

func NewCreditService(repo Store, uploader storage.Uploader) *CreditService {
	return &CreditService{
		repo:     repo,
		uploader: uploader,
	}
}

// requiredTrustScore returns the trust score a modification request needs to be applied: it must beat the
// credit score the target was approved with. The bounds keep admin-approved data (score ~0) from being
// rewritten by a single vote and popular data from becoming uneditable.
func requiredTrustScore(entityCreditScore int32) int32 {
	if entityCreditScore >= MaxApplyTrustThreshold {
		return MaxApplyTrustThreshold
	}
	return max(entityCreditScore+1, MinApplyTrustThreshold)
}

func loadRequiredTrustScore(ctx context.Context, q repository.Querier, entityType string, entityID uuid.UUID) (int32, error) {
	creditScore, err := q.GetEntityCreditScore(ctx, repository.GetEntityCreditScoreParams{
		EntityType: entityType,
		EntityID:   entityID,
	})
	if err != nil {
		return 0, err
	}
	return requiredTrustScore(creditScore), nil
}

func extractProposedProfileImageURL(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var data map[string]interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return ""
	}
	if v, ok := data["profileImageUrl"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func (s *CreditService) deleteProfileImageBestEffort(ctx context.Context, imageURL string) {
	if s == nil || s.uploader == nil || strings.TrimSpace(imageURL) == "" {
		return
	}
	if err := s.uploader.DeleteArtistProfileImageByURL(ctx, imageURL); err != nil {
		log.Printf("[CreditService] DeleteArtistProfileImageByURL error (url=%q): %v", imageURL, err)
	}
}

func (s *CreditService) cleanupDeletedRequestsMedia(ctx context.Context, rows []repository.ModificationRequest) {
	if s == nil || s.uploader == nil {
		return
	}
	for _, r := range rows {
		if url := extractProposedProfileImageURL(r.ProposedData); url != "" {
			s.deleteProfileImageBestEffort(ctx, url)
		}
	}
}

// MaybeProcessSustainedLifecycle runs sustained promotion/deletion checks at most once per lifecycleCheckInterval.
func (s *CreditService) MaybeProcessSustainedLifecycle(ctx context.Context) {
	if s == nil || s.repo == nil {
		return
	}
	now := time.Now().UnixNano()
	prev := s.lastLifecycleRun.Load()
	if now-prev < int64(lifecycleCheckInterval) {
		return
	}
	if !s.lastLifecycleRun.CompareAndSwap(prev, now) {
		return
	}
	_ = s.ProcessSustainedLifecycle(ctx)
}

// ProcessSustainedLifecycle promotes/deletes PENDING entities and applies/deletes PENDING modification requests
// whose sustained score window has elapsed.
func (s *CreditService) ProcessSustainedLifecycle(ctx context.Context) error {
	if s == nil || s.repo == nil {
		return nil
	}
	creditCutoff := sql.NullTime{Time: time.Now().UTC().Add(-SustainedCreditDuration), Valid: true}
	_ = s.repo.PromoteSustainedEvents(ctx, creditCutoff)
	s.deleteLowCreditAndRevoke(ctx, "events", PointCreateEvent, func(q repository.Querier) ([]uuid.NullUUID, error) {
		return deleteLowCreditEventsAndRecalcRatings(ctx, q, creditCutoff)
	})
	_ = s.repo.PromoteSustainedArtists(ctx, creditCutoff)
	s.deleteLowCreditAndRevoke(ctx, "artists", PointCreateArtist, func(q repository.Querier) ([]uuid.NullUUID, error) {
		rows, err := q.DeleteSustainedLowCreditArtists(ctx, creditCutoff)
		authors := make([]uuid.NullUUID, 0, len(rows))
		for _, r := range rows {
			authors = append(authors, r.AuthorID)
		}
		return authors, err
	})
	_ = s.repo.PromoteSustainedVenues(ctx, creditCutoff)
	s.deleteLowCreditAndRevoke(ctx, "venues", PointCreateVenue, func(q repository.Querier) ([]uuid.NullUUID, error) {
		rows, err := q.DeleteSustainedLowCreditVenues(ctx, creditCutoff)
		authors := make([]uuid.NullUUID, 0, len(rows))
		for _, r := range rows {
			authors = append(authors, r.AuthorID)
		}
		return authors, err
	})

	trustCutoff := sql.NullTime{Time: time.Now().UTC().Add(-SustainedTrustDuration), Valid: true}
	if highTrustReqs, err := s.repo.ListSustainedHighTrustModificationRequests(ctx, trustCutoff); err == nil {
		for _, req := range highTrustReqs {
			if err := s.applyModificationRequest(ctx, req); err != nil {
				if errors.Is(err, ErrVenueAlreadyExists) {
					// The proposal became unappliable after reaching high trust; drop it like a rejected request.
					log.Printf("[ProcessSustainedLifecycle] dropping request %s: %v", req.ID, err)
					if _, err := s.repo.DeleteModificationRequest(ctx, req.ID); err != nil {
						log.Printf("[ProcessSustainedLifecycle] DeleteModificationRequest %s error: %v", req.ID, err)
					}
					continue
				}
				log.Printf("[ProcessSustainedLifecycle] apply modification request %s error: %v", req.ID, err)
			}
		}
	}
	var lowTrustRows []repository.ModificationRequest
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		var err error
		lowTrustRows, err = q.DeleteSustainedLowTrustModificationRequests(ctx, trustCutoff)
		if err != nil {
			return err
		}
		authors := make([]uuid.NullUUID, 0, len(lowTrustRows))
		for _, r := range lowTrustRows {
			authors = append(authors, r.AuthorID)
		}
		return revokeAuthorPoints(ctx, q, PointCreateModificationRequest, authors...)
	}); err != nil {
		log.Printf("[ProcessSustainedLifecycle] DeleteSustainedLowTrustModificationRequests error: %v", err)
	} else {
		s.cleanupDeletedRequestsMedia(ctx, lowTrustRows)
	}
	if expiredRows, err := s.repo.DeleteExpiredModificationRequests(ctx, time.Now().UTC().Add(-ModificationRequestTTL)); err != nil {
		log.Printf("[ProcessSustainedLifecycle] DeleteExpiredModificationRequests error: %v", err)
	} else {
		s.cleanupDeletedRequestsMedia(ctx, expiredRows)
	}
	return nil
}

// deleteLowCreditEventsAndRecalcRatings 는 저신뢰 PENDING 이벤트를 삭제하고 작성자 목록(이벤트당 1개)을 반환하며,
// 삭제된 이벤트가 속했던 공연장/출연자의 평점을 남은 이벤트 기준으로 재계산합니다.
// 재계산하지 않으면 삭제된 이벤트의 평점이 공연장/출연자 평점에 계속 남습니다.
func deleteLowCreditEventsAndRecalcRatings(ctx context.Context, q repository.Querier, cutoff sql.NullTime) ([]uuid.NullUUID, error) {
	rows, err := q.DeleteSustainedLowCreditEvents(ctx, cutoff)
	if err != nil {
		return nil, err
	}
	authors := make([]uuid.NullUUID, 0, len(rows))
	seenEvents := make(map[uuid.UUID]struct{}, len(rows))
	venueIDs := make(map[uuid.UUID]struct{})
	artistIDs := make(map[uuid.UUID]struct{})
	for _, r := range rows {
		if _, ok := seenEvents[r.ID]; !ok {
			seenEvents[r.ID] = struct{}{}
			authors = append(authors, r.AuthorID)
		}
		if r.VenueID.Valid {
			venueIDs[r.VenueID.UUID] = struct{}{}
		}
		if r.ArtistID.Valid {
			artistIDs[r.ArtistID.UUID] = struct{}{}
		}
	}
	for id := range venueIDs {
		if err := q.RecalculateVenueRatingFromEvents(ctx, id); err != nil {
			return nil, err
		}
	}
	for id := range artistIDs {
		if err := q.RecalculateArtistRatingFromEvents(ctx, id); err != nil {
			return nil, err
		}
	}
	return authors, nil
}

// deleteLowCreditAndRevoke 는 투표로 삭제된 PENDING 엔티티의 작성자 포인트를 같은 트랜잭션에서 회수합니다.
func (s *CreditService) deleteLowCreditAndRevoke(ctx context.Context, label string, action PointAction, del func(q repository.Querier) ([]uuid.NullUUID, error)) {
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		authors, err := del(q)
		if err != nil {
			return err
		}
		return revokeAuthorPoints(ctx, q, action, authors...)
	}); err != nil {
		log.Printf("[ProcessSustainedLifecycle] delete low-credit %s error: %v", label, err)
	}
}

func (s *CreditService) VoteEntityCredit(ctx context.Context, entityType string, entityID, userID uuid.UUID, score int32) (_ *CreditVoteResult, retErr error) {
	defer translateNotFound(&retErr)
	if score != -1 && score != 0 && score != 1 {
		return nil, ErrInvalidCreditScore
	}
	if _, err := getActiveHumanUser(ctx, s.repo, userID); err != nil {
		return nil, err
	}

	var authorID uuid.NullUUID
	var status string
	switch entityType {
	case "EVENT":
		ev, err := s.repo.GetEvent(ctx, entityID)
		if err != nil {
			return nil, err
		}
		authorID, status = ev.AuthorID, ev.Status
	case "ARTIST":
		ar, err := s.repo.GetArtist(ctx, entityID)
		if err != nil {
			return nil, err
		}
		authorID, status = ar.AuthorID, ar.Status
	case "VENUE":
		ve, err := s.repo.GetVenue(ctx, entityID)
		if err != nil {
			return nil, err
		}
		authorID, status = ve.AuthorID, ve.Status
	default:
		return nil, ErrInvalidEntityType
	}

	if status != "PENDING" {
		return nil, ErrCreditVoteClosed
	}
	if authorID.Valid && authorID.UUID == userID {
		return nil, ErrSelfVoteNotAllowed
	}

	s.MaybeProcessSustainedLifecycle(ctx)

	res := &CreditVoteResult{
		MyCreditScore: score,
	}
	setCreditState := func(id uuid.UUID, status string, creditScore, creditCount int32, highCreditSince, lowCreditSince sql.NullTime) {
		res.ID = id
		res.Status = status
		res.CreditScore = creditScore
		res.CreditCount = creditCount
		if highCreditSince.Valid {
			t := highCreditSince.Time
			res.HighCreditSince = &t
		}
		if lowCreditSince.Valid {
			t := lowCreditSince.Time
			res.LowCreditSince = &t
		}
	}

	runVote := func(q repository.Querier) error {
		var err error
		var voteAdded, voteRemoved bool
		// 표를 바꾸기 전에 행을 잠가야, 동시에 진행된 투표나 작성자 수정(투표 초기화)이 재계산에 반영됩니다.
		switch entityType {
		case "EVENT":
			if _, err = q.GetEventForUpdate(ctx, entityID); err != nil {
				return err
			}
			if score == 0 {
				var deleted int64
				deleted, err = q.DeleteEventCreditVote(ctx, repository.DeleteEventCreditVoteParams{
					UserID:  userID,
					EventID: entityID,
				})
				voteRemoved = deleted == 1
			} else {
				voteAdded, err = q.UpsertEventCreditVote(ctx, repository.UpsertEventCreditVoteParams{
					UserID:  userID,
					EventID: entityID,
					Score:   score,
				})
			}
			if err != nil {
				return err
			}
			state, err := q.RecalculateEventCredit(ctx, repository.RecalculateEventCreditParams{
				ID:               entityID,
				MinVotes:         MinCreditVotes,
				PromoteThreshold: PromoteScoreThreshold,
				DeleteThreshold:  DeleteScoreThreshold,
			})
			if err != nil {
				return err
			}
			setCreditState(state.ID, state.Status, state.CreditScore, state.CreditCount, state.HighCreditSince, state.LowCreditSince)
		case "ARTIST":
			if _, err = q.GetArtistForUpdate(ctx, entityID); err != nil {
				return err
			}
			if score == 0 {
				var deleted int64
				deleted, err = q.DeleteArtistCreditVote(ctx, repository.DeleteArtistCreditVoteParams{
					UserID:   userID,
					ArtistID: entityID,
				})
				voteRemoved = deleted == 1
			} else {
				voteAdded, err = q.UpsertArtistCreditVote(ctx, repository.UpsertArtistCreditVoteParams{
					UserID:   userID,
					ArtistID: entityID,
					Score:    score,
				})
			}
			if err != nil {
				return err
			}
			state, err := q.RecalculateArtistCredit(ctx, repository.RecalculateArtistCreditParams{
				ID:               entityID,
				MinVotes:         MinCreditVotes,
				PromoteThreshold: PromoteScoreThreshold,
				DeleteThreshold:  DeleteScoreThreshold,
			})
			if err != nil {
				return err
			}
			setCreditState(state.ID, state.Status, state.CreditScore, state.CreditCount, state.HighCreditSince, state.LowCreditSince)
		case "VENUE":
			if _, err = q.GetVenueForUpdate(ctx, entityID); err != nil {
				return err
			}
			if score == 0 {
				var deleted int64
				deleted, err = q.DeleteVenueCreditVote(ctx, repository.DeleteVenueCreditVoteParams{
					UserID:  userID,
					VenueID: entityID,
				})
				voteRemoved = deleted == 1
			} else {
				voteAdded, err = q.UpsertVenueCreditVote(ctx, repository.UpsertVenueCreditVoteParams{
					UserID:  userID,
					VenueID: entityID,
					Score:   score,
				})
			}
			if err != nil {
				return err
			}
			state, err := q.RecalculateVenueCredit(ctx, repository.RecalculateVenueCreditParams{
				ID:               entityID,
				MinVotes:         MinCreditVotes,
				PromoteThreshold: PromoteScoreThreshold,
				DeleteThreshold:  DeleteScoreThreshold,
			})
			if err != nil {
				return err
			}
			setCreditState(state.ID, state.Status, state.CreditScore, state.CreditCount, state.HighCreditSince, state.LowCreditSince)
		}
		// 사전 검사와 행 잠금 사이에 승인된 경우를 막습니다(롤백).
		if res.Status != "PENDING" {
			return ErrCreditVoteClosed
		}
		switch {
		case voteAdded:
			return awardPoints(ctx, q, userID, PointVoteCredit)
		case voteRemoved:
			return revokePoints(ctx, q, PointVoteCredit, userID)
		}
		return nil
	}

	if err := s.repo.InTx(ctx, runVote); err != nil {
		return nil, err
	}

	return res, nil
}

func (s *CreditService) GetUserEntityCreditVote(ctx context.Context, entityType string, entityID, userID uuid.UUID) int32 {
	if s == nil || s.repo == nil || userID == uuid.Nil {
		return 0
	}
	var (
		score int32
		err   error
	)
	switch entityType {
	case "EVENT":
		score, err = s.repo.GetUserEventCreditVote(ctx, repository.GetUserEventCreditVoteParams{
			UserID:  userID,
			EventID: entityID,
		})
	case "ARTIST":
		score, err = s.repo.GetUserArtistCreditVote(ctx, repository.GetUserArtistCreditVoteParams{
			UserID:   userID,
			ArtistID: entityID,
		})
	case "VENUE":
		score, err = s.repo.GetUserVenueCreditVote(ctx, repository.GetUserVenueCreditVoteParams{
			UserID:  userID,
			VenueID: entityID,
		})
	default:
		return 0
	}
	if err != nil {
		return 0
	}
	return score
}

func toStringSlice(raw interface{}) ([]string, bool) {
	switch v := raw.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out, true
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					out = append(out, trimmed)
				}
			}
		}
		return out, true
	default:
		return nil, false
	}
}

func toFloat64Value(raw interface{}) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func toPositiveInt32(raw interface{}) (int32, bool) {
	f, ok := toFloat64Value(raw)
	if !ok || f <= 0 {
		return 0, false
	}
	return int32(f), true
}

func isValidArtistGender(v string) bool {
	return v == "MALE" || v == "FEMALE" || v == "MIXED" || v == "UNKNOWN"
}

// splitProposedDataFields splits a modification payload into independent field-level modification payloads.
func splitProposedDataFields(entityType string, data map[string]interface{}) []map[string]interface{} {
	if len(data) == 0 {
		return nil
	}

	var items []map[string]interface{}
	switch entityType {
	case "EVENT":
		if v, ok := data["title"].(string); ok && strings.TrimSpace(v) != "" {
			items = append(items, map[string]interface{}{"title": strings.TrimSpace(v)})
		}
		if v, ok := data["date"].(string); ok && strings.TrimSpace(v) != "" {
			items = append(items, map[string]interface{}{"date": strings.TrimSpace(v)})
		}
		if v, ok := data["endDate"].(string); ok && strings.TrimSpace(v) != "" {
			items = append(items, map[string]interface{}{"endDate": strings.TrimSpace(v)})
		}
		if v, ok := data["openingTime"].(string); ok {
			items = append(items, map[string]interface{}{"openingTime": strings.TrimSpace(v)})
		}
		if v, ok := data["startTime"].(string); ok {
			items = append(items, map[string]interface{}{"startTime": strings.TrimSpace(v)})
		}
		if v, ok := data["endTime"].(string); ok {
			items = append(items, map[string]interface{}{"endTime": strings.TrimSpace(v)})
		}
		if v, ok := data["venueId"].(string); ok && strings.TrimSpace(v) != "" {
			item := map[string]interface{}{"venueId": strings.TrimSpace(v)}
			if vn, ok := data["venueName"].(string); ok && strings.TrimSpace(vn) != "" {
				item["venueName"] = strings.TrimSpace(vn)
			}
			items = append(items, item)
		}
		if rawArtistIDs, exists := data["artistIds"]; exists {
			if ids, ok := toStringSlice(rawArtistIDs); ok {
				item := map[string]interface{}{"artistIds": ids}
				if names, ok := toStringSlice(data["artistNames"]); ok && len(names) > 0 {
					item["artistNames"] = names
				}
				items = append(items, item)
			}
		}
		if rawLinks, exists := data["relatedLinks"]; exists {
			if links, ok := toStringSlice(rawLinks); ok {
				items = append(items, map[string]interface{}{"relatedLinks": links})
			}
		}
		if v, ok := data["category"].(string); ok && IsValidEventCategory(v) {
			items = append(items, map[string]interface{}{"category": v})
		}
	case "ARTIST":
		if v, ok := data["officialName"].(string); ok && strings.TrimSpace(v) != "" {
			items = append(items, map[string]interface{}{"officialName": strings.TrimSpace(v)})
		}
		if v, ok := data["hiragana"].(string); ok {
			items = append(items, map[string]interface{}{"hiragana": strings.TrimSpace(v)})
		}
		if v, ok := data["disambiguation"].(string); ok {
			items = append(items, map[string]interface{}{"disambiguation": strings.TrimSpace(v)})
		}
		if v, ok := data["gender"].(string); ok && isValidArtistGender(v) {
			items = append(items, map[string]interface{}{"gender": v})
		}
	case "VENUE":
		if v, ok := data["officialName"].(string); ok && strings.TrimSpace(v) != "" {
			items = append(items, map[string]interface{}{"officialName": strings.TrimSpace(v)})
		}
		if v, ok := data["englishName"].(string); ok {
			items = append(items, map[string]interface{}{"englishName": strings.TrimSpace(v)})
		}
		if v, ok := data["address"].(string); ok {
			items = append(items, map[string]interface{}{"address": strings.TrimSpace(v)})
		}
		if capVal, ok := toPositiveInt32(data["capacity"]); ok {
			items = append(items, map[string]interface{}{"capacity": capVal})
		}
		coordItem := map[string]interface{}{}
		if lat, ok := toFloat64Value(data["latitude"]); ok {
			coordItem["latitude"] = lat
		}
		if lng, ok := toFloat64Value(data["longitude"]); ok {
			coordItem["longitude"] = lng
		}
		if len(coordItem) > 0 {
			items = append(items, coordItem)
		}
		if rawLinks, exists := data["relatedLinks"]; exists {
			if links, ok := toStringSlice(rawLinks); ok {
				items = append(items, map[string]interface{}{"relatedLinks": links})
			}
		}
	}
	return items
}

func canonicalFieldSignature(item map[string]interface{}) string {
	normalized := make(map[string]interface{}, len(item))
	for k, v := range item {
		if k == "venueName" || k == "artistNames" {
			continue
		}
		switch k {
		case "artistIds":
			if ids, ok := toStringSlice(v); ok {
				sorted := make([]string, len(ids))
				copy(sorted, ids)
				sort.Strings(sorted)
				normalized[k] = sorted
			} else {
				normalized[k] = v
			}
		case "relatedLinks":
			if links, ok := toStringSlice(v); ok {
				normalized[k] = links
			} else {
				normalized[k] = v
			}
		case "capacity":
			if capVal, ok := toPositiveInt32(v); ok {
				normalized[k] = capVal
			} else {
				normalized[k] = v
			}
		case "latitude", "longitude":
			if f, ok := toFloat64Value(v); ok {
				normalized[k] = f
			} else {
				normalized[k] = v
			}
		default:
			if s, ok := v.(string); ok {
				normalized[k] = strings.TrimSpace(s)
			} else {
				normalized[k] = v
			}
		}
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return ""
	}
	return string(raw)
}

func filterNonDuplicateFieldItems(candidateItems []map[string]interface{}, existingRawList [][]byte) []map[string]interface{} {
	seen := make(map[string]struct{}, len(existingRawList)+len(candidateItems))
	for _, raw := range existingRawList {
		var existing map[string]interface{}
		if err := json.Unmarshal(raw, &existing); err != nil {
			continue
		}
		if sig := canonicalFieldSignature(existing); sig != "" {
			seen[sig] = struct{}{}
		}
	}

	filtered := make([]map[string]interface{}, 0, len(candidateItems))
	for _, item := range candidateItems {
		sig := canonicalFieldSignature(item)
		if sig != "" {
			if _, exists := seen[sig]; exists {
				continue
			}
			seen[sig] = struct{}{}
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func enrichFieldModificationLabels(ctx context.Context, q repository.Querier, entityType string, items []map[string]interface{}) {
	if q == nil || entityType != "EVENT" {
		return
	}
	for _, item := range items {
		if venueIDStr, ok := item["venueId"].(string); ok {
			if _, hasName := item["venueName"].(string); !hasName {
				if vid, err := uuid.Parse(venueIDStr); err == nil && vid != uuid.Nil {
					if v, err := q.GetVenue(ctx, vid); err == nil {
						item["venueName"] = v.OfficialName
					}
				}
			}
		}
		if ids, ok := item["artistIds"].([]string); ok {
			if _, hasNames := item["artistNames"]; !hasNames && len(ids) > 0 {
				names := make([]string, 0, len(ids))
				for _, idStr := range ids {
					if aid, err := uuid.Parse(idStr); err == nil && aid != uuid.Nil {
						if a, err := q.GetArtist(ctx, aid); err == nil {
							names = append(names, a.OfficialName)
						}
					}
				}
				if len(names) > 0 {
					item["artistNames"] = names
				}
			}
		}
	}
}

func (s *CreditService) CreateModificationRequest(ctx context.Context, input CreateModificationRequestInput) (_ *ModificationRequestDetail, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveHumanUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}
	if len(input.ProposedData) == 0 {
		return nil, ErrEmptyModification
	}

	var targetEvent *repository.Event
	var requiredScore int32
	switch input.EntityType {
	case "EVENT":
		ev, err := s.repo.GetEvent(ctx, input.EntityID)
		if err != nil {
			return nil, err
		}
		if ev.Status != "APPROVED" {
			return nil, ErrEntityNotOfficial
		}
		targetEvent = &ev
		requiredScore = requiredTrustScore(ev.CreditScore)
	case "ARTIST":
		ar, err := s.repo.GetArtist(ctx, input.EntityID)
		if err != nil {
			return nil, err
		}
		if ar.Status != "APPROVED" {
			return nil, ErrEntityNotOfficial
		}
		requiredScore = requiredTrustScore(ar.CreditScore)
	case "VENUE":
		ve, err := s.repo.GetVenue(ctx, input.EntityID)
		if err != nil {
			return nil, err
		}
		if ve.Status != "APPROVED" {
			return nil, ErrEntityNotOfficial
		}
		requiredScore = requiredTrustScore(ve.CreditScore)
		if err := ensureVenueModificationNoCollision(ctx, s.repo, input.EntityID, input.ProposedData); err != nil {
			return nil, err
		}
	default:
		return nil, ErrInvalidEntityType
	}

	items := splitProposedDataFields(input.EntityType, input.ProposedData)
	if targetEvent != nil {
		var err error
		if items, err = adaptEventModificationItems(*targetEvent, items); err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		return nil, ErrEmptyModification
	}

	s.MaybeProcessSustainedLifecycle(ctx)

	trimmedReason := strings.TrimSpace(input.Reason)
	if user.Role == "ADMIN" {
		if err := s.repo.InTx(ctx, func(q repository.Querier) error {
			enrichFieldModificationLabels(ctx, q, input.EntityType, items)
			for _, item := range items {
				if _, err := applyModificationDataWithQueries(ctx, q, input.EntityType, input.EntityID, item); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}

		mergedData := make(map[string]interface{})
		for _, item := range items {
			for k, v := range item {
				mergedData[k] = v
			}
		}
		now := time.Now().UTC()
		authorName := user.DisplayName
		authorLevel := LevelForExperience(user.Experience)
		return &ModificationRequestDetail{
			ID:                 uuid.New(),
			EntityType:         input.EntityType,
			EntityID:           input.EntityID,
			AuthorID:           &input.AuthorID,
			AuthorDisplayName:  &authorName,
			AuthorLevel:        &authorLevel,
			AuthorIsAdmin:      true,
			ProposedData:       mergedData,
			Reason:             trimmedReason,
			Status:             "APPLIED",
			RequiredTrustScore: requiredScore,
			ResolvedAt:         &now,
			CreatedAt:          now,
			UpdatedAt:          now,
		}, nil
	}

	expiredCutoff := time.Now().UTC().Add(-ModificationRequestTTL)
	var expiredRows []repository.ModificationRequest
	createAll := func(q repository.Querier) ([]repository.ModificationRequest, error) {
		if rows, err := q.DeleteExpiredModificationRequests(ctx, expiredCutoff); err != nil {
			log.Printf("[CreateModificationRequest] DeleteExpiredModificationRequests error: %v", err)
		} else {
			expiredRows = rows
		}

		existingRows, err := q.ListModificationRequestsByEntity(ctx, repository.ListModificationRequestsByEntityParams{
			ViewerID:   input.AuthorID,
			EntityType: input.EntityType,
			EntityID:   input.EntityID,
			Status:     "PENDING",
		})
		if err != nil {
			return nil, err
		}
		existingRawList := make([][]byte, 0, len(existingRows))
		for _, r := range existingRows {
			existingRawList = append(existingRawList, r.ProposedData)
		}
		itemsToCreate := filterNonDuplicateFieldItems(items, existingRawList)
		if len(itemsToCreate) == 0 {
			return nil, ErrDuplicateModification
		}

		enrichFieldModificationLabels(ctx, q, input.EntityType, itemsToCreate)

		created := make([]repository.ModificationRequest, 0, len(itemsToCreate))
		for _, item := range itemsToCreate {
			raw, err := json.Marshal(item)
			if err != nil {
				return nil, err
			}
			mr, err := q.CreateModificationRequest(ctx, repository.CreateModificationRequestParams{
				EntityType:   input.EntityType,
				EntityID:     input.EntityID,
				AuthorID:     uuid.NullUUID{UUID: input.AuthorID, Valid: true},
				ProposedData: raw,
				Reason:       trimmedReason,
			})
			if err != nil {
				return nil, err
			}
			if err := awardPoints(ctx, q, input.AuthorID, PointCreateModificationRequest); err != nil {
				return nil, err
			}
			created = append(created, mr)
		}
		return created, nil
	}

	var createdList []repository.ModificationRequest
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		var err error
		createdList, err = createAll(q)
		return err
	}); err != nil {
		return nil, err
	}
	s.cleanupDeletedRequestsMedia(ctx, expiredRows)

	first := createdList[0]
	row, err := s.repo.GetModificationRequest(ctx, first.ID)
	if err != nil {
		authorName := user.DisplayName
		return mapModificationRequestToDetail(first, &authorName, 0, requiredScore), nil
	}
	return mapGetModificationRequestRowToDetail(row, requiredScore), nil
}

func (s *CreditService) CreateArtistProfileImageModificationRequest(
	ctx context.Context,
	artistID, authorID uuid.UUID,
	profileImage io.Reader,
	contentType, reason string,
) (_ *ModificationRequestDetail, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveHumanUser(ctx, s.repo, authorID)
	if err != nil {
		return nil, err
	}
	artist, err := s.repo.GetArtist(ctx, artistID)
	if err != nil {
		return nil, err
	}
	if artist.Status != "APPROVED" {
		return nil, ErrEntityNotOfficial
	}
	requiredScore := requiredTrustScore(artist.CreditScore)
	if s.uploader == nil {
		return nil, errors.New("S3 storage is not configured")
	}

	imageURL, err := s.uploader.UploadArtistProfileImage(ctx, profileImage, contentType)
	if err != nil {
		return nil, err
	}

	trimmedReason := strings.TrimSpace(reason)
	now := time.Now().UTC()
	authorName := user.DisplayName
	authorLevel := LevelForExperience(user.Experience)

	if user.Role == "ADMIN" {
		if err := s.repo.InTx(ctx, func(q repository.Querier) error {
			_, err := q.UpdateArtist(ctx, repository.UpdateArtistParams{
				ID:              artistID,
				ProfileImageUrl: sql.NullString{String: imageURL, Valid: true},
			})
			return err
		}); err != nil {
			s.deleteProfileImageBestEffort(ctx, imageURL)
			return nil, err
		}
		if artist.ProfileImageUrl.Valid && artist.ProfileImageUrl.String != "" && artist.ProfileImageUrl.String != imageURL {
			s.deleteProfileImageBestEffort(ctx, artist.ProfileImageUrl.String)
		}
		return &ModificationRequestDetail{
			ID:                 uuid.New(),
			EntityType:         "ARTIST",
			EntityID:           artistID,
			AuthorID:           &authorID,
			AuthorDisplayName:  &authorName,
			AuthorLevel:        &authorLevel,
			AuthorIsAdmin:      true,
			ProposedData:       map[string]interface{}{"profileImageUrl": imageURL},
			Reason:             trimmedReason,
			Status:             "APPLIED",
			RequiredTrustScore: requiredScore,
			ResolvedAt:         &now,
			CreatedAt:          now,
			UpdatedAt:          now,
		}, nil
	}

	s.MaybeProcessSustainedLifecycle(ctx)

	raw, err := json.Marshal(map[string]interface{}{"profileImageUrl": imageURL})
	if err != nil {
		s.deleteProfileImageBestEffort(ctx, imageURL)
		return nil, err
	}

	var created repository.ModificationRequest
	var expiredRows []repository.ModificationRequest
	expiredCutoff := time.Now().UTC().Add(-ModificationRequestTTL)
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		if rows, delErr := q.DeleteExpiredModificationRequests(ctx, expiredCutoff); delErr != nil {
			log.Printf("[CreateArtistProfileImageModificationRequest] DeleteExpiredModificationRequests error: %v", delErr)
		} else {
			expiredRows = rows
		}
		var err error
		created, err = q.CreateModificationRequest(ctx, repository.CreateModificationRequestParams{
			EntityType:   "ARTIST",
			EntityID:     artistID,
			AuthorID:     uuid.NullUUID{UUID: authorID, Valid: true},
			ProposedData: raw,
			Reason:       trimmedReason,
		})
		if err != nil {
			return err
		}
		return awardPoints(ctx, q, authorID, PointCreateModificationRequest)
	}); err != nil {
		s.deleteProfileImageBestEffort(ctx, imageURL)
		return nil, err
	}
	s.cleanupDeletedRequestsMedia(ctx, expiredRows)

	row, err := s.repo.GetModificationRequest(ctx, created.ID)
	if err != nil {
		return mapModificationRequestToDetail(created, &authorName, 0, requiredScore), nil
	}
	return mapGetModificationRequestRowToDetail(row, requiredScore), nil
}

func (s *CreditService) ListModificationRequests(ctx context.Context, entityType string, entityID uuid.UUID, status string, viewerID uuid.UUID) ([]*ModificationRequestDetail, error) {
	if entityType != "EVENT" && entityType != "ARTIST" && entityType != "VENUE" {
		return nil, ErrInvalidEntityType
	}
	s.MaybeProcessSustainedLifecycle(ctx)

	rows, err := s.repo.ListModificationRequestsByEntity(ctx, repository.ListModificationRequestsByEntityParams{
		ViewerID:   viewerID,
		EntityType: entityType,
		EntityID:   entityID,
		Status:     status,
	})
	if err != nil {
		return nil, err
	}
	result := make([]*ModificationRequestDetail, 0, len(rows))
	if len(rows) == 0 {
		return result, nil
	}
	requiredScore, err := loadRequiredTrustScore(ctx, s.repo, entityType, entityID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result = append(result, mapListModificationRequestRowToDetail(row, requiredScore))
	}
	return result, nil
}

func (s *CreditService) DeleteModificationRequest(ctx context.Context, requestID, userID uuid.UUID) (retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return err
	}
	req, err := s.repo.GetModificationRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if err := canMutateEntity(user, req.Status, req.AuthorID); err != nil {
		return err
	}
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		deleted, err := q.DeleteModificationRequest(ctx, requestID)
		if err != nil || deleted == 0 {
			return err
		}
		return revokeAuthorPoints(ctx, q, PointCreateModificationRequest, req.AuthorID)
	}); err != nil {
		return err
	}
	s.deleteProfileImageBestEffort(ctx, extractProposedProfileImageURL(req.ProposedData))
	return nil
}

func (s *CreditService) VoteModificationRequestTrust(ctx context.Context, requestID, userID uuid.UUID, score int32) (_ *ModificationRequestDetail, retErr error) {
	defer translateNotFound(&retErr)
	if score != -1 && score != 0 && score != 1 {
		return nil, ErrInvalidCreditScore
	}
	if _, err := getActiveHumanUser(ctx, s.repo, userID); err != nil {
		return nil, err
	}

	reqRow, err := s.repo.GetModificationRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if reqRow.Status != "PENDING" {
		return nil, ErrModificationAlreadyResolved
	}
	if reqRow.AuthorID.Valid && reqRow.AuthorID.UUID == userID {
		return nil, ErrSelfVoteNotAllowed
	}

	s.MaybeProcessSustainedLifecycle(ctx)

	var updated repository.ModificationRequest
	var replacedImageURL string
	var rejectedMediaURL string
	var requiredScore int32
	var voteAdded, voteRemoved bool
	applyTrustVote := func(q repository.Querier) error {
		var err error
		if score == 0 {
			var deleted int64
			deleted, err = q.DeleteModificationRequestVote(ctx, repository.DeleteModificationRequestVoteParams{
				UserID:    userID,
				RequestID: requestID,
			})
			voteRemoved = deleted == 1
		} else {
			voteAdded, err = q.UpsertModificationRequestVote(ctx, repository.UpsertModificationRequestVoteParams{
				UserID:    userID,
				RequestID: requestID,
				Score:     score,
			})
		}
		if err != nil {
			return err
		}
		requiredScore, err = loadRequiredTrustScore(ctx, q, reqRow.EntityType, reqRow.EntityID)
		if err != nil {
			return err
		}
		updated, err = q.RecalculateModificationRequestTrust(ctx, repository.RecalculateModificationRequestTrustParams{
			ID:              requestID,
			MinVotes:        MinTrustVotes,
			ApplyThreshold:  requiredScore,
			RejectThreshold: RejectTrustThreshold,
		})
		if err != nil {
			return err
		}
		if updated.Status == "PENDING" && updated.TrustCount >= MinTrustVotes {
			if updated.TrustScore >= requiredScore {
				replacedImageURL, err = applyModificationWithQueries(ctx, q, updated)
				if errors.Is(err, ErrVenueAlreadyExists) {
					// The proposal became unappliable after creation; drop it like a rejected request.
					log.Printf("[VoteModificationRequestTrust] dropping request %s: %v", requestID, err)
					_, err := q.DeleteModificationRequest(ctx, requestID)
					return err
				}
				if err != nil {
					return err
				}
				if _, err := q.DeleteModificationRequest(ctx, requestID); err != nil {
					return err
				}
				now := time.Now().UTC()
				updated.Status = "APPLIED"
				updated.HighTrustSince = sql.NullTime{}
				updated.LowTrustSince = sql.NullTime{}
				updated.ResolvedAt = sql.NullTime{Time: now, Valid: true}
			} else if updated.TrustScore <= RejectTrustThreshold {
				if _, err := q.DeleteModificationRequest(ctx, requestID); err != nil {
					return err
				}
				if err := revokeAuthorPoints(ctx, q, PointCreateModificationRequest, updated.AuthorID); err != nil {
					return err
				}
				rejectedMediaURL = extractProposedProfileImageURL(updated.ProposedData)
			}
		}
		return nil
	}

	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := applyTrustVote(q); err != nil {
			return err
		}
		switch {
		case voteAdded:
			return awardPoints(ctx, q, userID, PointVoteModificationRequest)
		case voteRemoved:
			return revokePoints(ctx, q, PointVoteModificationRequest, userID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if replacedImageURL != "" {
		s.deleteProfileImageBestEffort(ctx, replacedImageURL)
	}
	if rejectedMediaURL != "" {
		s.deleteProfileImageBestEffort(ctx, rejectedMediaURL)
	}

	var authorName *string
	if reqRow.AuthorDisplayName.Valid {
		authorName = &reqRow.AuthorDisplayName.String
	}
	detail := mapModificationRequestToDetail(updated, authorName, score, requiredScore)
	detail.AuthorLevel = levelFromNullExperience(reqRow.AuthorExperience)
	detail.AuthorIsAdmin = reqRow.AuthorIsAdmin
	return detail, nil
}

func (s *CreditService) ApplyModificationRequestByAdmin(ctx context.Context, requestID, adminUserID uuid.UUID) (_ *ModificationRequestDetail, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, adminUserID)
	if err != nil {
		return nil, err
	}
	if user.Role != "ADMIN" {
		return nil, ErrForbidden
	}
	reqRow, err := s.repo.GetModificationRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if reqRow.Status != "PENDING" {
		return nil, ErrModificationAlreadyResolved
	}
	requiredScore, err := loadRequiredTrustScore(ctx, s.repo, reqRow.EntityType, reqRow.EntityID)
	if err != nil {
		return nil, err
	}
	mr := modificationRequestFromGetRow(reqRow)
	if err := s.applyModificationRequest(ctx, mr); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	mr.Status = "APPLIED"
	mr.HighTrustSince = sql.NullTime{}
	mr.LowTrustSince = sql.NullTime{}
	mr.ResolvedAt = sql.NullTime{Time: now, Valid: true}
	var authorName *string
	if reqRow.AuthorDisplayName.Valid {
		authorName = &reqRow.AuthorDisplayName.String
	}
	detail := mapModificationRequestToDetail(mr, authorName, 0, requiredScore)
	detail.AuthorLevel = levelFromNullExperience(reqRow.AuthorExperience)
	detail.AuthorIsAdmin = reqRow.AuthorIsAdmin
	return detail, nil
}

func applyModificationDataWithQueries(ctx context.Context, q repository.Querier, entityType string, entityID uuid.UUID, data map[string]interface{}) (string, error) {
	switch entityType {
	case "EVENT":
		return "", applyEventModification(ctx, q, entityID, data)
	case "ARTIST":
		return applyArtistModification(ctx, q, entityID, data)
	case "VENUE":
		return "", applyVenueModification(ctx, q, entityID, data)
	default:
		return "", ErrInvalidEntityType
	}
}

func applyModificationWithQueries(ctx context.Context, q repository.Querier, req repository.ModificationRequest) (string, error) {
	var data map[string]interface{}
	if err := json.Unmarshal(req.ProposedData, &data); err != nil {
		return "", err
	}
	return applyModificationDataWithQueries(ctx, q, req.EntityType, req.EntityID, data)
}

func (s *CreditService) applyModificationRequest(ctx context.Context, req repository.ModificationRequest) error {
	var replacedImageURL string
	if err := s.repo.InTx(ctx, func(q repository.Querier) error {
		var err error
		replacedImageURL, err = applyModificationWithQueries(ctx, q, req)
		if err != nil {
			return err
		}
		_, err = q.DeleteModificationRequest(ctx, req.ID)
		return err
	}); err != nil {
		return err
	}
	if replacedImageURL != "" {
		s.deleteProfileImageBestEffort(ctx, replacedImageURL)
	}
	return nil
}

func parseEventFieldTime(raw string, year int, month time.Month, day int, loc *time.Location) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	if parsed, err := time.Parse("15:04", raw); err == nil {
		return time.Date(year, month, day, parsed.Hour(), parsed.Minute(), 0, 0, loc), nil
	}
	return time.Time{}, errors.New("invalid time format")
}

func applyEventModification(ctx context.Context, q repository.Querier, eventID uuid.UUID, data map[string]interface{}) error {
	ev, err := q.GetEvent(ctx, eventID)
	if err != nil {
		return err
	}

	jst := time.FixedZone("UTC+9", 9*60*60)
	if ev.EventType == EventTypePeriod {
		return applyPeriodEventModification(ctx, q, ev, data, jst)
	}
	baseTime := ev.StartTime.In(jst)
	if baseTime.IsZero() && ev.OpeningTime.Valid {
		baseTime = ev.OpeningTime.Time.In(jst)
	}
	baseYear, baseMonth, baseDay := baseTime.Date()

	params := repository.UpdateEventParams{ID: eventID}

	if v, ok := data["date"].(string); ok && strings.TrimSpace(v) != "" {
		if newDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(v), jst); err == nil {
			baseYear, baseMonth, baseDay = newDate.Date()

			oldStartJST := ev.StartTime.In(jst)
			oldStartDay := time.Date(oldStartJST.Year(), oldStartJST.Month(), oldStartJST.Day(), 0, 0, 0, 0, jst)
			newStart := time.Date(baseYear, baseMonth, baseDay, oldStartJST.Hour(), oldStartJST.Minute(), oldStartJST.Second(), 0, jst)
			params.StartTime = sql.NullTime{Time: newStart, Valid: true}

			oldEndJST := ev.EndTime.In(jst)
			oldEndDay := time.Date(oldEndJST.Year(), oldEndJST.Month(), oldEndJST.Day(), 0, 0, 0, 0, jst)
			dayOffset := int(oldEndDay.Sub(oldStartDay) / (24 * time.Hour))
			if dayOffset < 0 {
				dayOffset = 0
			}
			newEnd := time.Date(baseYear, baseMonth, baseDay, oldEndJST.Hour(), oldEndJST.Minute(), oldEndJST.Second(), 0, jst).AddDate(0, 0, dayOffset)
			params.EndTime = sql.NullTime{Time: newEnd, Valid: true}

			if ev.OpeningTime.Valid && !ev.OpeningTime.Time.IsZero() {
				oldOpenJST := ev.OpeningTime.Time.In(jst)
				newOpen := time.Date(baseYear, baseMonth, baseDay, oldOpenJST.Hour(), oldOpenJST.Minute(), oldOpenJST.Second(), 0, jst)
				params.OpeningTime = sql.NullTime{Time: newOpen, Valid: true}
			}
		}
	}

	if v, ok := data["openingTime"].(string); ok {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			params.ClearOpeningTime = true
		} else if t, err := parseEventFieldTime(trimmed, baseYear, baseMonth, baseDay, jst); err == nil {
			params.OpeningTime = sql.NullTime{Time: t.Truncate(time.Minute), Valid: true}
		}
	}
	if v, ok := data["startTime"].(string); ok {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			sentinel := time.Date(baseYear, baseMonth, baseDay, 0, 0, 59, 0, jst)
			params.StartTime = sql.NullTime{Time: sentinel, Valid: true}
		} else if t, err := parseEventFieldTime(trimmed, baseYear, baseMonth, baseDay, jst); err == nil {
			params.StartTime = sql.NullTime{Time: t.Truncate(time.Minute), Valid: true}
		}
	}
	if v, ok := data["endTime"].(string); ok {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			sentinel := time.Date(baseYear, baseMonth, baseDay, 23, 59, 59, 0, jst)
			params.EndTime = sql.NullTime{Time: sentinel, Valid: true}
		} else if t, err := parseEventFieldTime(trimmed, baseYear, baseMonth, baseDay, jst); err == nil {
			endT := t.Truncate(time.Minute)
			refStart := ev.StartTime
			if params.StartTime.Valid {
				refStart = params.StartTime.Time
			}
			if refStart.Second() != 59 && endT.Before(refStart) {
				endT = endT.Add(24 * time.Hour)
			} else if refStart.Second() == 59 && ev.OpeningTime.Valid && ev.OpeningTime.Time.Second() != 59 && endT.Before(ev.OpeningTime.Time) {
				endT = endT.Add(24 * time.Hour)
			}
			params.EndTime = sql.NullTime{Time: endT, Valid: true}
		}
	}
	return updateEventWithModification(ctx, q, ev, params, data)
}

// applyPeriodEventModification 은 기간 이벤트의 수정 요청을 적용합니다.
// date/endDate는 시작일/종료일, startTime/endTime은 매일 개점/폐점 시각이며 openingTime은 무시합니다.
// 적용 결과 종료가 시작보다 앞서면 일정 변경은 반영하지 않습니다.
func applyPeriodEventModification(ctx context.Context, q repository.Querier, ev repository.Event, data map[string]interface{}, jst *time.Location) error {
	start, end := resolvePeriodSchedule(ev, data, jst)
	params := repository.UpdateEventParams{ID: ev.ID}
	if end.After(start) && (!start.Equal(ev.StartTime) || !end.Equal(ev.EndTime)) {
		params.StartTime = sql.NullTime{Time: start, Valid: true}
		params.EndTime = sql.NullTime{Time: end, Valid: true}
	}
	return updateEventWithModification(ctx, q, ev, params, data)
}

// periodScheduleFields 는 기간 이벤트에서 하나의 일정으로 묶어 처리하는 필드입니다.
var periodScheduleFields = []string{"date", "endDate", "startTime", "endTime"}

// resolvePeriodSchedule 은 기간 이벤트에 일정 필드를 적용한 결과 구간(JST)을 계산합니다.
// date/endDate는 시작일/종료일, startTime/endTime은 매일 개점/폐점 시각입니다.
func resolvePeriodSchedule(ev repository.Event, data map[string]interface{}, jst *time.Location) (time.Time, time.Time) {
	start := ev.StartTime.In(jst)
	end := ev.EndTime.In(jst)
	withDate := func(t time.Time, raw string) time.Time {
		d, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), jst)
		if err != nil {
			return t
		}
		return time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), t.Second(), 0, jst)
	}
	withClock := func(t time.Time, raw string, unsetHour, unsetMinute int) time.Time {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return time.Date(t.Year(), t.Month(), t.Day(), unsetHour, unsetMinute, 59, 0, jst)
		}
		c, err := parseEventFieldTime(raw, t.Year(), t.Month(), t.Day(), jst)
		if err != nil {
			return t
		}
		c = c.In(jst)
		return time.Date(t.Year(), t.Month(), t.Day(), c.Hour(), c.Minute(), 0, 0, jst)
	}

	if v, ok := data["date"].(string); ok {
		start = withDate(start, v)
	}
	if v, ok := data["endDate"].(string); ok {
		end = withDate(end, v)
	}
	if v, ok := data["startTime"].(string); ok {
		start = withClock(start, v, 0, 0)
	}
	if v, ok := data["endTime"].(string); ok {
		end = withClock(end, v, 23, 59)
	}
	return start, end
}

// adaptEventModificationItems 는 이벤트 종류에 맞게 필드별 수정 항목을 정리합니다.
// 단일 이벤트는 endDate를, 기간 이벤트는 openingTime을 버립니다. 기간 이벤트의 일정 필드는
// 순서에 따라 중간 구간이 무효가 되지 않도록 하나의 항목으로 묶고, 결과 구간을 미리 검증합니다.
func adaptEventModificationItems(ev repository.Event, items []map[string]interface{}) ([]map[string]interface{}, error) {
	isPeriod := ev.EventType == EventTypePeriod
	adapted := make([]map[string]interface{}, 0, len(items))
	var schedule map[string]interface{}
	for _, item := range items {
		if _, ok := item["endDate"]; ok && !isPeriod {
			continue
		}
		if _, ok := item["openingTime"]; ok && isPeriod {
			continue
		}
		if isPeriod && hasAnyKey(item, periodScheduleFields) {
			if schedule == nil {
				schedule = make(map[string]interface{}, len(periodScheduleFields))
				adapted = append(adapted, schedule)
			}
			for k, v := range item {
				schedule[k] = v
			}
			continue
		}
		adapted = append(adapted, item)
	}
	if schedule != nil {
		start, end := resolvePeriodSchedule(ev, schedule, time.FixedZone("UTC+9", 9*60*60))
		if !end.After(start) {
			return nil, ErrInvalidEventSchedule
		}
	}
	return adapted, nil
}

func hasAnyKey(m map[string]interface{}, keys []string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

// updateEventWithModification 은 일정 외 공통 필드(제목, 공연장, 관련 링크, 출연자)를 반영하고 이벤트를 갱신합니다.
func updateEventWithModification(ctx context.Context, q repository.Querier, ev repository.Event, params repository.UpdateEventParams, data map[string]interface{}) error {
	eventID := ev.ID
	if v, ok := data["title"].(string); ok && strings.TrimSpace(v) != "" {
		params.Title = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}

	var venueChanged bool
	if v, ok := data["venueId"].(string); ok {
		if id, err := uuid.Parse(v); err == nil && id != uuid.Nil {
			params.VenueID = uuid.NullUUID{UUID: id, Valid: true}
			venueChanged = !ev.VenueID.Valid || ev.VenueID.UUID != id
		}
	}

	if links, ok := toStringSlice(data["relatedLinks"]); ok {
		params.RelatedLinks = links
	}
	if v, ok := data["category"].(string); ok && IsValidEventCategory(v) {
		params.Category = sql.NullString{String: v, Valid: true}
	}

	var oldArtists []repository.Artist
	rawArtists, hasArtists := toStringSlice(data["artistIds"])
	if hasArtists {
		oldArtists, _ = q.GetArtistsForEvent(ctx, eventID)
	}

	if _, err := q.UpdateEvent(ctx, params); err != nil {
		return err
	}

	if venueChanged {
		if ev.VenueID.Valid {
			_ = q.RecalculateVenueRatingFromEvents(ctx, ev.VenueID.UUID)
		}
		if params.VenueID.Valid {
			_ = q.RecalculateVenueRatingFromEvents(ctx, params.VenueID.UUID)
		}
	}

	if hasArtists {
		if err := q.ClearArtistsFromEvent(ctx, eventID); err != nil {
			return err
		}
		for _, s := range rawArtists {
			if aid, err := uuid.Parse(s); err == nil && aid != uuid.Nil {
				if err := q.AddArtistToEvent(ctx, repository.AddArtistToEventParams{
					EventID:  eventID,
					ArtistID: aid,
				}); err != nil {
					return err
				}
			}
		}
		for _, oa := range oldArtists {
			_ = q.RecalculateArtistRatingFromEvents(ctx, oa.ID)
		}
		_ = q.RecalculateEventArtistsRatingFromEvents(ctx, eventID)
	}
	return nil
}

func applyArtistModification(ctx context.Context, q repository.Querier, artistID uuid.UUID, data map[string]interface{}) (string, error) {
	params := repository.UpdateArtistParams{ID: artistID}
	if v, ok := data["officialName"].(string); ok && strings.TrimSpace(v) != "" {
		params.OfficialName = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}
	if v, ok := data["hiragana"].(string); ok {
		params.Hiragana = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}
	if v, ok := data["disambiguation"].(string); ok {
		params.Disambiguation = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}
	if v, ok := data["gender"].(string); ok && isValidArtistGender(v) {
		params.Gender = sql.NullString{String: v, Valid: true}
	}
	var replacedImageURL string
	if v, ok := data["profileImageUrl"].(string); ok && strings.TrimSpace(v) != "" {
		trimmedURL := strings.TrimSpace(v)
		oldArtist, err := q.GetArtist(ctx, artistID)
		if err != nil {
			return "", err
		}
		params.ProfileImageUrl = sql.NullString{String: trimmedURL, Valid: true}
		if oldArtist.ProfileImageUrl.Valid && oldArtist.ProfileImageUrl.String != "" && oldArtist.ProfileImageUrl.String != trimmedURL {
			replacedImageURL = oldArtist.ProfileImageUrl.String
		}
	}
	_, err := q.UpdateArtist(ctx, params)
	return replacedImageURL, err
}

// ensureVenueModificationNoCollision rejects an officialName change that collides with another venue.
func ensureVenueModificationNoCollision(ctx context.Context, q repository.Querier, venueID uuid.UUID, data map[string]interface{}) error {
	name, ok := data["officialName"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return nil
	}
	current, err := q.GetVenue(ctx, venueID)
	if err != nil {
		return err
	}
	if normalizeVenueName(name) == normalizeVenueName(current.OfficialName) {
		return nil
	}
	return lockAndEnsureNoVenueCollision(ctx, q, uuid.NullUUID{UUID: venueID, Valid: true}, strings.TrimSpace(name))
}

func applyVenueModification(ctx context.Context, q repository.Querier, venueID uuid.UUID, data map[string]interface{}) error {
	if err := ensureVenueModificationNoCollision(ctx, q, venueID, data); err != nil {
		return err
	}
	params := repository.UpdateVenueParams{ID: venueID}
	if v, ok := data["officialName"].(string); ok && strings.TrimSpace(v) != "" {
		params.OfficialName = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}
	if v, ok := data["englishName"].(string); ok {
		params.EnglishName = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}
	if v, ok := data["address"].(string); ok {
		params.Address = sql.NullString{String: strings.TrimSpace(v), Valid: true}
	}
	if lat, ok := toFloat64Value(data["latitude"]); ok {
		params.Latitude = sql.NullFloat64{Float64: lat, Valid: true}
	}
	if lng, ok := toFloat64Value(data["longitude"]); ok {
		params.Longitude = sql.NullFloat64{Float64: lng, Valid: true}
	}
	if capVal, ok := toPositiveInt32(data["capacity"]); ok {
		params.Capacity = sql.NullInt32{Int32: capVal, Valid: true}
	}
	if links, ok := toStringSlice(data["relatedLinks"]); ok {
		params.RelatedLinks = links
	}
	_, err := q.UpdateVenue(ctx, params)
	return err
}

func modificationRequestFromGetRow(row repository.GetModificationRequestRow) repository.ModificationRequest {
	return repository.ModificationRequest{
		ID:             row.ID,
		EntityType:     row.EntityType,
		EntityID:       row.EntityID,
		AuthorID:       row.AuthorID,
		ProposedData:   row.ProposedData,
		Reason:         row.Reason,
		Status:         row.Status,
		TrustScore:     row.TrustScore,
		TrustCount:     row.TrustCount,
		HighTrustSince: row.HighTrustSince,
		LowTrustSince:  row.LowTrustSince,
		ResolvedAt:     row.ResolvedAt,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func mapGetModificationRequestRowToDetail(row repository.GetModificationRequestRow, requiredScore int32) *ModificationRequestDetail {
	var authorName *string
	if row.AuthorDisplayName.Valid {
		authorName = &row.AuthorDisplayName.String
	}
	detail := mapModificationRequestToDetail(modificationRequestFromGetRow(row), authorName, 0, requiredScore)
	detail.AuthorLevel = levelFromNullExperience(row.AuthorExperience)
	detail.AuthorIsAdmin = row.AuthorIsAdmin
	return detail
}

func levelFromNullExperience(exp sql.NullInt32) *int32 {
	if !exp.Valid {
		return nil
	}
	level := LevelForExperience(exp.Int32)
	return &level
}

func mapListModificationRequestRowToDetail(row repository.ListModificationRequestsByEntityRow, requiredScore int32) *ModificationRequestDetail {
	var authorName *string
	if row.AuthorDisplayName.Valid {
		authorName = &row.AuthorDisplayName.String
	}
	detail := mapModificationRequestToDetail(repository.ModificationRequest{
		ID:             row.ID,
		EntityType:     row.EntityType,
		EntityID:       row.EntityID,
		AuthorID:       row.AuthorID,
		ProposedData:   row.ProposedData,
		Reason:         row.Reason,
		Status:         row.Status,
		TrustScore:     row.TrustScore,
		TrustCount:     row.TrustCount,
		HighTrustSince: row.HighTrustSince,
		LowTrustSince:  row.LowTrustSince,
		ResolvedAt:     row.ResolvedAt,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}, authorName, row.MyTrustScore, requiredScore)
	detail.AuthorLevel = levelFromNullExperience(row.AuthorExperience)
	detail.AuthorIsAdmin = row.AuthorIsAdmin
	return detail
}

func mapModificationRequestToDetail(mr repository.ModificationRequest, authorName *string, myTrustScore, requiredScore int32) *ModificationRequestDetail {
	proposed := map[string]interface{}{}
	if len(mr.ProposedData) > 0 {
		_ = json.Unmarshal(mr.ProposedData, &proposed)
	}
	detail := &ModificationRequestDetail{
		ID:                 mr.ID,
		EntityType:         mr.EntityType,
		EntityID:           mr.EntityID,
		AuthorDisplayName:  authorName,
		ProposedData:       proposed,
		Reason:             mr.Reason,
		Status:             mr.Status,
		TrustScore:         mr.TrustScore,
		TrustCount:         mr.TrustCount,
		RequiredTrustScore: requiredScore,
		MyTrustScore:       myTrustScore,
		CreatedAt:          mr.CreatedAt,
		UpdatedAt:          mr.UpdatedAt,
	}
	if mr.AuthorID.Valid {
		id := mr.AuthorID.UUID
		detail.AuthorID = &id
	}
	if mr.HighTrustSince.Valid {
		t := mr.HighTrustSince.Time
		detail.HighTrustSince = &t
	}
	if mr.LowTrustSince.Valid {
		t := mr.LowTrustSince.Time
		detail.LowTrustSince = &t
	}
	if mr.ResolvedAt.Valid {
		t := mr.ResolvedAt.Time
		detail.ResolvedAt = &t
	}
	return detail
}
