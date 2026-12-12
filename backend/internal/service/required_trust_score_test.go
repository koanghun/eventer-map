package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

func TestRequiredTrustScore(t *testing.T) {
	cases := map[int32]int32{-7: 5, 0: 5, 4: 5, 5: 6, 8: 9, 9: 10, 10: 10, 30: 10}
	for credit, want := range cases {
		if got := requiredTrustScore(credit); got != want {
			t.Errorf("requiredTrustScore(%d) = %d, want %d", credit, got, want)
		}
	}
}

func TestVoteModificationRequestTrustUsesEntityCreditScore(t *testing.T) {
	cases := []struct {
		entityCredit, trust, required int32
		applied                       bool
	}{
		{entityCredit: 0, trust: 5, required: 5, applied: true},
		{entityCredit: 5, trust: 5, required: 6, applied: false},
		{entityCredit: 5, trust: 6, required: 6, applied: true},
		{entityCredit: 30, trust: 9, required: 10, applied: false},
		{entityCredit: 30, trust: 10, required: 10, applied: true},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("credit %d trust %d", c.entityCredit, c.trust), func(t *testing.T) {
			voter := repository.User{ID: uuid.New(), DisplayName: "voter", Role: "USER"}
			venue := repository.Venue{ID: uuid.New(), OfficialName: "Hall", Status: "APPROVED", CreditScore: c.entityCredit}
			req := repository.ModificationRequest{
				ID: uuid.New(), EntityType: "VENUE", EntityID: venue.ID,
				AuthorID:     uuid.NullUUID{UUID: uuid.New(), Valid: true},
				ProposedData: []byte(`{"address":"Tokyo"}`),
				Status:       "PENDING", TrustScore: c.trust, TrustCount: c.trust,
			}
			var updated, deleted bool
			db := sql.OpenDB(&venueStubConnector{
				state: &stubTxState{},
				execFn: func(query string, _ []driver.NamedValue) (driver.Result, error) {
					if strings.Contains(query, "name: DeleteModificationRequest :execrows") {
						deleted = true
					}
					return driver.RowsAffected(1), nil
				},
				queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
					switch {
					case strings.Contains(query, "FROM users"):
						return userStubRows(voter), nil
					case strings.Contains(query, "name: UpsertModificationRequestVote"):
						return &stubRows{cols: []string{"inserted"}, data: [][]driver.Value{{true}}}, nil
					case strings.Contains(query, "name: GetModificationRequest :one"):
						return modificationRequestStubRows(req, true), nil
					case strings.Contains(query, "name: GetEntityCreditScore"):
						return &stubRows{cols: []string{"credit_score"}, data: [][]driver.Value{{int64(c.entityCredit)}}}, nil
					case strings.Contains(query, "name: RecalculateModificationRequestTrust"):
						var passed bool
						for _, a := range args {
							passed = passed || a.Value == int64(c.required)
						}
						if !passed {
							t.Errorf("apply threshold %d not passed to the query: %v", c.required, args)
						}
						return modificationRequestStubRows(req, false), nil
					case strings.Contains(query, "name: GetVenue :one"):
						return venueStubRow(venue), nil
					case strings.Contains(query, "UPDATE venues"):
						updated = true
						return venueStubRow(venue), nil
					}
					return &stubRows{}, nil
				},
			})
			defer db.Close()
			svc := NewCreditService(store.New(db), nil)
			svc.lastLifecycleRun.Store(time.Now().UnixNano())

			detail, err := svc.VoteModificationRequestTrust(context.Background(), req.ID, voter.ID, 1)
			if err != nil {
				t.Fatalf("vote failed: %v", err)
			}
			if detail.RequiredTrustScore != c.required {
				t.Errorf("RequiredTrustScore = %d, want %d", detail.RequiredTrustScore, c.required)
			}
			if updated != c.applied || deleted != c.applied || (detail.Status == "APPLIED") != c.applied {
				t.Errorf("updated=%v deleted=%v status=%s, want applied=%v", updated, deleted, detail.Status, c.applied)
			}
		})
	}
}
