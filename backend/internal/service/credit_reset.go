package service

import (
	"context"
	"database/sql"
	"slices"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

// authorEditInvalidatesVotes reports whether an edit to a PENDING entity must discard its credit votes.
// Votes endorse the content as it was, so an author's edit may not carry a positive score over. A score of
// zero or below is kept: otherwise a trivial edit would let the author escape the low-credit deletion.
func authorEditInvalidatesVotes(editor repository.User, creditScore int32, changed bool) bool {
	return changed && editor.Role != "ADMIN" && creditScore > 0
}

// resetCreditVotes runs one of the Reset*CreditVotes queries and takes back the voters' points, which they
// earn again by voting on the new content.
func resetCreditVotes(
	ctx context.Context,
	q repository.Querier,
	reset func(context.Context, uuid.UUID) ([]uuid.UUID, error),
	id uuid.UUID,
) error {
	voterIDs, err := reset(ctx, id)
	if err != nil {
		return err
	}
	return revokePoints(ctx, q, PointVoteCredit, voterIDs...)
}

func eventContentChanged(before, after repository.Event, oldArtists []repository.Artist, newArtistIDs []uuid.UUID) bool {
	return before.Title != after.Title ||
		before.VenueID != after.VenueID ||
		!sameNullTime(before.OpeningTime, after.OpeningTime) ||
		!before.StartTime.Equal(after.StartTime) ||
		!before.EndTime.Equal(after.EndTime) ||
		!slices.Equal(before.RelatedLinks, after.RelatedLinks) ||
		before.Category != after.Category ||
		!sameArtists(oldArtists, newArtistIDs)
}

// artistContentChanged and venueContentChanged treat NULL and "" alike: edit forms submit "" for unset fields.
func artistContentChanged(before, after repository.Artist) bool {
	return before.OfficialName != after.OfficialName ||
		before.Hiragana.String != after.Hiragana.String ||
		before.Disambiguation.String != after.Disambiguation.String ||
		before.Gender != after.Gender ||
		before.ProfileImageUrl.String != after.ProfileImageUrl.String
}

func venueContentChanged(before, after repository.Venue) bool {
	return before.OfficialName != after.OfficialName ||
		before.EnglishName.String != after.EnglishName.String ||
		before.Address != after.Address ||
		before.Latitude != after.Latitude ||
		before.Longitude != after.Longitude ||
		!slices.Equal(before.RelatedLinks, after.RelatedLinks) ||
		before.Capacity != after.Capacity
}

func sameNullTime(a, b sql.NullTime) bool {
	if !a.Valid || !b.Valid {
		return a.Valid == b.Valid
	}
	return a.Time.Equal(b.Time)
}

func sameArtists(old []repository.Artist, newIDs []uuid.UUID) bool {
	oldSet := make(map[uuid.UUID]struct{}, len(old))
	for _, a := range old {
		oldSet[a.ID] = struct{}{}
	}
	newSet := make(map[uuid.UUID]struct{}, len(newIDs))
	for _, id := range newIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := oldSet[id]; !ok {
			return false
		}
		newSet[id] = struct{}{}
	}
	return len(newSet) == len(oldSet)
}
