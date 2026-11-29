package service

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log"
	"reflect"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

func TestCreditServiceConstants(t *testing.T) {
	if MinCreditVotes != 5 {
		t.Fatalf("expected MinCreditVotes=5, got %d", MinCreditVotes)
	}
	if PromoteScoreThreshold != 5 {
		t.Fatalf("expected PromoteScoreThreshold=5, got %d", PromoteScoreThreshold)
	}
	if DeleteScoreThreshold != -5 {
		t.Fatalf("expected DeleteScoreThreshold=-5, got %d", DeleteScoreThreshold)
	}
	if SustainedCreditDuration != 24*time.Hour {
		t.Fatalf("expected SustainedCreditDuration=24h, got %v", SustainedCreditDuration)
	}
	if MinTrustVotes != 5 || ApplyTrustThreshold != 5 || RejectTrustThreshold != -5 {
		t.Fatalf("unexpected trust thresholds: min=%d apply=%d reject=%d", MinTrustVotes, ApplyTrustThreshold, RejectTrustThreshold)
	}
	if SustainedTrustDuration != 0 {
		t.Fatalf("expected SustainedTrustDuration=0 for immediate apply/delete, got %v", SustainedTrustDuration)
	}
	if ModificationRequestTTL != 7*24*time.Hour {
		t.Fatalf("expected ModificationRequestTTL=7d, got %v", ModificationRequestTTL)
	}
}

func TestVoteEntityCreditRejectsInvalidScore(t *testing.T) {
	svc := NewCreditService(nil, nil, nil)
	for _, bad := range []int32{2, -2, 99} {
		_, err := svc.VoteEntityCredit(context.Background(), "EVENT", uuid.New(), uuid.New(), bad)
		if !errors.Is(err, ErrInvalidCreditScore) {
			t.Fatalf("expected ErrInvalidCreditScore for %d, got %v", bad, err)
		}
	}
}

func TestSplitProposedDataFields(t *testing.T) {
	t.Run("splits EVENT multi-field update into independent items", func(t *testing.T) {
		venueID := uuid.NewString()
		a1 := uuid.NewString()
		a2 := uuid.NewString()

		items := splitProposedDataFields("EVENT", map[string]interface{}{
			"title":       "  수정된 타이틀1  ",
			"startTime":   "15:00",
			"venueId":     venueID,
			"venueName":   "Zepp Haneda",
			"artistIds":   []interface{}{a1, a2},
			"artistNames": []interface{}{"Artist A", "Artist B"},
		})

		if len(items) != 4 {
			t.Fatalf("expected 4 separated items, got %d: %+v", len(items), items)
		}
		if items[0]["title"] != "수정된 타이틀1" || len(items[0]) != 1 {
			t.Fatalf("unexpected item[0]: %+v", items[0])
		}
		if items[1]["startTime"] != "15:00" || len(items[1]) != 1 {
			t.Fatalf("unexpected item[1]: %+v", items[1])
		}
		if items[2]["venueId"] != venueID || items[2]["venueName"] != "Zepp Haneda" || len(items[2]) != 2 {
			t.Fatalf("unexpected item[2]: %+v", items[2])
		}
		if !reflect.DeepEqual(items[3]["artistIds"], []string{a1, a2}) || !reflect.DeepEqual(items[3]["artistNames"], []string{"Artist A", "Artist B"}) {
			t.Fatalf("unexpected item[3]: %+v", items[3])
		}
	})

	t.Run("splits ARTIST and VENUE fields independently", func(t *testing.T) {
		artistItems := splitProposedDataFields("ARTIST", map[string]interface{}{
			"officialName":   "Perfume",
			"hiragana":       "ぱふゅーむ",
			"disambiguation": "테크노 팝 유닛",
		})
		if len(artistItems) != 3 {
			t.Fatalf("expected 3 artist items, got %d", len(artistItems))
		}

		venueItems := splitProposedDataFields("VENUE", map[string]interface{}{
			"officialName": "Tokyo Dome",
			"address":      "Tokyo",
			"capacity":     float64(55000),
			"latitude":     35.7056,
			"longitude":    139.7519,
		})
		if len(venueItems) != 4 {
			t.Fatalf("expected 4 venue items (coordinates grouped), got %d: %+v", len(venueItems), venueItems)
		}
		if venueItems[2]["capacity"] != int32(55000) {
			t.Fatalf("expected capacity int32(55000), got %T(%v)", venueItems[2]["capacity"], venueItems[2]["capacity"])
		}
	})

	t.Run("returns empty slice when no valid fields exist", func(t *testing.T) {
		items := splitProposedDataFields("EVENT", map[string]interface{}{
			"title":   "   ",
			"unknown": "ignored",
		})
		if len(items) != 0 {
			t.Fatalf("expected 0 items, got %d: %+v", len(items), items)
		}
	})
}

func TestParseEventFieldTime(t *testing.T) {
	jst := time.FixedZone("UTC+9", 9*60*60)
	t1, err := parseEventFieldTime("15:00", 2026, 12, 1, jst)
	if err != nil {
		t.Fatalf("unexpected error for HH:mm: %v", err)
	}
	want := time.Date(2026, 12, 1, 15, 0, 0, 0, jst)
	if !t1.Equal(want) {
		t.Fatalf("expected %v, got %v", want, t1)
	}

	rfc := "2026-12-01T18:30:00+09:00"
	t2, err := parseEventFieldTime(rfc, 2026, 12, 1, jst)
	if err != nil {
		t.Fatalf("unexpected error for RFC3339: %v", err)
	}
	want2 := time.Date(2026, 12, 1, 18, 30, 0, 0, jst)
	if !t2.Equal(want2) {
		t.Fatalf("expected %v, got %v", want2, t2)
	}
}

func TestFilterNonDuplicateFieldItems(t *testing.T) {
	venueID := uuid.NewString()
	a1 := uuid.NewString()
	a2 := uuid.NewString()

	existingRaw := [][]byte{
		[]byte(`{"title":"수정된 타이틀1"}`),
		[]byte(`{"venueId":"` + venueID + `","venueName":"Tokyo Dome"}`),
		[]byte(`{"artistIds":["` + a1 + `","` + a2 + `"],"artistNames":["A","B"]}`),
	}

	t.Run("keeps only non-duplicate fields regardless of helper label keys or artist order", func(t *testing.T) {
		candidates := []map[string]interface{}{
			{"title": "수정된 타이틀1"},
			{"venueId": venueID}, // duplicate even without venueName
			{"artistIds": []string{a2, a1}, "artistNames": []string{"B", "A"}}, // duplicate regardless of order
			{"startTime": "15:00"}, // new field!
		}
		filtered := filterNonDuplicateFieldItems(candidates, existingRaw)
		if len(filtered) != 1 || filtered[0]["startTime"] != "15:00" {
			t.Fatalf("expected only startTime item to remain, got %+v", filtered)
		}
	})

	t.Run("returns empty slice when all items are duplicates", func(t *testing.T) {
		candidates := []map[string]interface{}{
			{"title": "  수정된 타이틀1  "},
		}
		filtered := filterNonDuplicateFieldItems(candidates, existingRaw)
		if len(filtered) != 0 {
			t.Fatalf("expected 0 items, got %+v", filtered)
		}
	})
}

func TestCreditServiceAdminImmediateApplyAndMediaCleanup(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	adminID := uuid.New()
	userID := uuid.New()
	artistID := uuid.New()
	reqID := uuid.New()

	adminUser := repository.User{ID: adminID, DisplayName: "admin", Role: "ADMIN"}
	regularUser := repository.User{ID: userID, DisplayName: "user", Role: "USER"}

	t.Run("admin CreateModificationRequest applies immediately without inserting pending row", func(t *testing.T) {
		var updatedName string
		var insertedPending bool
		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					return userStubRows(adminUser), nil
				}
				if strings.Contains(query, "FROM artists") {
					return artistStubRows(repository.Artist{
						ID: artistID, OfficialName: "Old Name", Gender: "FEMALE", Status: "APPROVED", CreatedAt: now, UpdatedAt: now,
					}), nil
				}
				if strings.Contains(query, "UPDATE artists") {
					if len(args) >= 1 {
						if s, ok := args[0].Value.(string); ok {
							updatedName = s
						}
					}
					return artistStubRows(repository.Artist{
						ID: artistID, OfficialName: updatedName, Gender: "FEMALE", Status: "APPROVED", CreatedAt: now, UpdatedAt: now,
					}), nil
				}
				if strings.Contains(query, "INSERT INTO modification_requests") {
					insertedPending = true
				}
				return &stubRows{}, nil
			},
		})
		defer db.Close()

		svc := NewCreditService(repository.New(db), nil, nil)
		detail, err := svc.CreateModificationRequest(ctx, CreateModificationRequestInput{
			EntityType:   "ARTIST",
			EntityID:     artistID,
			AuthorID:     adminID,
			ProposedData: map[string]interface{}{"officialName": "Admin Applied Name"},
			Reason:       "오탈자 수정",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if detail.Status != "APPLIED" || detail.ResolvedAt == nil {
			t.Fatalf("expected APPLIED status with ResolvedAt, got %+v", detail)
		}
		if updatedName != "Admin Applied Name" {
			t.Fatalf("expected target artist updated, got %q", updatedName)
		}
		if insertedPending {
			t.Fatal("admin modification request must not insert a PENDING modification_requests row")
		}
	})

	t.Run("regular user CreateModificationRequest ignores raw profileImageUrl injection", func(t *testing.T) {
		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					return userStubRows(regularUser), nil
				}
				if strings.Contains(query, "FROM artists") {
					return artistStubRows(repository.Artist{
						ID: artistID, OfficialName: "Perfume", Gender: "FEMALE", Status: "APPROVED", CreatedAt: now, UpdatedAt: now,
					}), nil
				}
				return &stubRows{}, nil
			},
		})
		defer db.Close()

		svc := NewCreditService(repository.New(db), nil, nil)
		_, err := svc.CreateModificationRequest(ctx, CreateModificationRequestInput{
			EntityType:   "ARTIST",
			EntityID:     artistID,
			AuthorID:     userID,
			ProposedData: map[string]interface{}{"profileImageUrl": "https://evil.example.com/x.png"},
		})
		if !errors.Is(err, ErrEmptyModification) {
			t.Fatalf("expected ErrEmptyModification, got %v", err)
		}
	})

	t.Run("regular user image modification request and DeleteModificationRequest S3 cleanup", func(t *testing.T) {
		proposedURL := "https://cdn.example.com/artists/profiles/proposed.png"
		var storedProposed []byte
		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					return userStubRows(regularUser), nil
				}
				if strings.Contains(query, "FROM artists") {
					return artistStubRows(repository.Artist{
						ID: artistID, OfficialName: "Perfume", Gender: "FEMALE", Status: "APPROVED", CreatedAt: now, UpdatedAt: now,
					}), nil
				}
				if strings.Contains(query, "INSERT INTO modification_requests") {
					if len(args) >= 4 {
						if b, ok := args[3].Value.([]byte); ok {
							storedProposed = b
						}
					}
					return &stubRows{
						cols: []string{
							"id", "entity_type", "entity_id", "author_id", "proposed_data",
							"reason", "status", "trust_score", "trust_count",
							"high_trust_since", "low_trust_since", "resolved_at", "created_at", "updated_at",
						},
						data: [][]driver.Value{{
							reqID.String(), "ARTIST", artistID.String(), userID.String(), storedProposed,
							"새 프로필", "PENDING", int64(0), int64(0), nil, nil, nil, now, now,
						}},
					}, nil
				}
				if strings.Contains(query, "FROM modification_requests mr") {
					return &stubRows{
						cols: []string{
							"id", "entity_type", "entity_id", "author_id", "proposed_data",
							"reason", "status", "trust_score", "trust_count",
							"high_trust_since", "low_trust_since", "resolved_at", "created_at", "updated_at", "author_display_name", "author_experience", "author_is_admin",
						},
						data: [][]driver.Value{{
							reqID.String(), "ARTIST", artistID.String(), userID.String(), storedProposed,
							"새 프로필", "PENDING", int64(0), int64(0), nil, nil, nil, now, now, "user", int64(60), false,
						}},
					}, nil
				}
				return &stubRows{}, nil
			},
		})
		defer db.Close()

		uploader := &fakeArtistImageUploader{returnURL: proposedURL}
		svc := NewCreditService(repository.New(db), nil, uploader)

		detail, err := svc.CreateArtistProfileImageModificationRequest(ctx, artistID, userID, bytes.NewReader([]byte("png")), "image/png", "새 프로필")
		if err != nil {
			t.Fatalf("CreateArtistProfileImageModificationRequest failed: %v", err)
		}
		if detail.Status != "PENDING" || detail.ProposedData["profileImageUrl"] != proposedURL {
			t.Fatalf("unexpected detail: %+v", detail)
		}

		if err := svc.DeleteModificationRequest(ctx, reqID, userID); err != nil {
			t.Fatalf("DeleteModificationRequest failed: %v", err)
		}
		if len(uploader.deletedURLs) != 1 || uploader.deletedURLs[0] != proposedURL {
			t.Fatalf("expected proposed S3 image cleanup on delete, got %+v", uploader.deletedURLs)
		}
	})

	t.Run("admin image modification request applies immediately and deletes replaced S3 image", func(t *testing.T) {
		oldURL := "https://cdn.example.com/artists/profiles/old.png"
		newURL := "https://cdn.example.com/artists/profiles/new.png"
		var updatedProfileArg driver.Value
		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "FROM users") {
					return userStubRows(adminUser), nil
				}
				if strings.Contains(query, "FROM artists") {
					return artistStubRows(repository.Artist{
						ID: artistID, OfficialName: "Perfume", Gender: "FEMALE", Status: "APPROVED",
						ProfileImageUrl: sql.NullString{String: oldURL, Valid: true}, CreatedAt: now, UpdatedAt: now,
					}), nil
				}
				if strings.Contains(query, "UPDATE artists") {
					if len(args) >= 5 {
						updatedProfileArg = args[4].Value
					}
					return artistStubRows(repository.Artist{
						ID: artistID, OfficialName: "Perfume", Gender: "FEMALE", Status: "APPROVED",
						ProfileImageUrl: sql.NullString{String: newURL, Valid: true}, CreatedAt: now, UpdatedAt: now,
					}), nil
				}
				return &stubRows{}, nil
			},
		})
		defer db.Close()

		uploader := &fakeArtistImageUploader{returnURL: newURL}
		svc := NewCreditService(repository.New(db), nil, uploader)

		detail, err := svc.CreateArtistProfileImageModificationRequest(ctx, artistID, adminID, bytes.NewReader([]byte("png")), "image/png", "관리자 교체")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if detail.Status != "APPLIED" || updatedProfileArg != newURL {
			t.Fatalf("expected immediate apply with new URL, got detail=%+v arg=%v", detail, updatedProfileArg)
		}
		if len(uploader.deletedURLs) != 1 || uploader.deletedURLs[0] != oldURL {
			t.Fatalf("expected old image cleanup, got %+v", uploader.deletedURLs)
		}
	})

	t.Run("ProcessSustainedLifecycle cleans up S3 images from low-trust and expired modification requests", func(t *testing.T) {
		lowTrustURL := "https://cdn.example.com/artists/profiles/low-trust.png"
		expiredURL := "https://cdn.example.com/artists/profiles/expired.png"
		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "DELETE FROM modification_requests") && strings.Contains(query, "low_trust_since IS NOT NULL") {
					return &stubRows{
						cols: []string{
							"id", "entity_type", "entity_id", "author_id", "proposed_data",
							"reason", "status", "trust_score", "trust_count",
							"high_trust_since", "low_trust_since", "resolved_at", "created_at", "updated_at",
						},
						data: [][]driver.Value{{
							uuid.NewString(), "ARTIST", artistID.String(), userID.String(),
							[]byte(`{"profileImageUrl":"` + lowTrustURL + `"}`),
							"", "PENDING", int64(-5), int64(5), nil, now, nil, now, now,
						}},
					}, nil
				}
				if strings.Contains(query, "DELETE FROM modification_requests") && strings.Contains(query, "created_at <=") {
					return &stubRows{
						cols: []string{
							"id", "entity_type", "entity_id", "author_id", "proposed_data",
							"reason", "status", "trust_score", "trust_count",
							"high_trust_since", "low_trust_since", "resolved_at", "created_at", "updated_at",
						},
						data: [][]driver.Value{{
							uuid.NewString(), "ARTIST", artistID.String(), userID.String(),
							[]byte(`{"profileImageUrl":"` + expiredURL + `"}`),
							"", "PENDING", int64(0), int64(0), nil, nil, nil, now.Add(-8 * 24 * time.Hour), now,
						}},
					}, nil
				}
				return &stubRows{}, nil
			},
		})
		defer db.Close()

		uploader := &fakeArtistImageUploader{}
		svc := NewCreditService(repository.New(db), nil, uploader)

		if err := svc.ProcessSustainedLifecycle(ctx); err != nil {
			t.Fatalf("ProcessSustainedLifecycle failed: %v", err)
		}
		if len(uploader.deletedURLs) != 2 || uploader.deletedURLs[0] != lowTrustURL || uploader.deletedURLs[1] != expiredURL {
			t.Fatalf("expected cleanup of both low-trust and expired images, got %+v", uploader.deletedURLs)
		}
	})

	t.Run("logs S3 delete failures in deleteProfileImageBestEffort and cleanupDeletedRequestsMedia", func(t *testing.T) {
		var logBuf bytes.Buffer
		origOutput := log.Writer()
		log.SetOutput(&logBuf)
		defer log.SetOutput(origOutput)

		uploader := &fakeArtistImageUploader{deleteErr: errors.New("s3 delete timeout")}
		svc := NewCreditService(nil, nil, uploader)

		directURL := "https://cdn.example.com/artists/profiles/orphan-direct.png"
		batchURL := "https://cdn.example.com/artists/profiles/orphan-batch.png"
		svc.deleteProfileImageBestEffort(ctx, directURL)
		svc.cleanupDeletedRequestsMedia(ctx, []repository.ModificationRequest{
			{ID: uuid.New(), ProposedData: []byte(`{"profileImageUrl":"` + batchURL + `"}`)},
		})

		logged := logBuf.String()
		if !strings.Contains(logged, directURL) || !strings.Contains(logged, batchURL) || !strings.Contains(logged, "s3 delete timeout") {
			t.Fatalf("expected S3 delete failures to be logged, got: %q", logged)
		}
	})

	t.Run("ProcessSustainedLifecycle logs low-trust and expired delete query errors", func(t *testing.T) {
		var logBuf bytes.Buffer
		origOutput := log.Writer()
		log.SetOutput(&logBuf)
		defer log.SetOutput(origOutput)

		db := sql.OpenDB(&stubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "DELETE FROM modification_requests") && strings.Contains(query, "low_trust_since IS NOT NULL") {
					return nil, errors.New("low-trust delete failed")
				}
				if strings.Contains(query, "DELETE FROM modification_requests") && strings.Contains(query, "created_at <=") {
					return nil, errors.New("expired delete failed")
				}
				return &stubRows{}, nil
			},
		})
		defer db.Close()

		svc := NewCreditService(repository.New(db), nil, &fakeArtistImageUploader{})
		if err := svc.ProcessSustainedLifecycle(ctx); err != nil {
			t.Fatalf("ProcessSustainedLifecycle failed: %v", err)
		}

		logged := logBuf.String()
		if !strings.Contains(logged, "DeleteSustainedLowTrustModificationRequests error: low-trust delete failed") {
			t.Fatalf("expected low-trust delete error log, got: %q", logged)
		}
		if !strings.Contains(logged, "DeleteExpiredModificationRequests error: expired delete failed") {
			t.Fatalf("expected expired delete error log, got: %q", logged)
		}
	})
}

func TestSplitProposedDataFieldsArtistGender(t *testing.T) {
	for _, gender := range []string{"MALE", "FEMALE", "MIXED"} {
		items := splitProposedDataFields("ARTIST", map[string]interface{}{"gender": gender})
		if len(items) != 1 || items[0]["gender"] != gender {
			t.Fatalf("expected gender %q to be kept, got %v", gender, items)
		}
	}
	if items := splitProposedDataFields("ARTIST", map[string]interface{}{"gender": "OTHER"}); len(items) != 0 {
		t.Fatalf("expected unknown gender to be dropped, got %v", items)
	}
}
