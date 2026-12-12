package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"
	"github.com/google/uuid"
)

type venueStubConnector struct {
	state   *stubTxState
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
	execFn  func(query string, args []driver.NamedValue) (driver.Result, error)
}

func (c *venueStubConnector) Connect(context.Context) (driver.Conn, error) {
	return &venueStubConn{state: c.state, queryFn: c.queryFn, execFn: c.execFn}, nil
}

func (c *venueStubConnector) Driver() driver.Driver { return nil }

type venueStubConn struct {
	state   *stubTxState
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
	execFn  func(query string, args []driver.NamedValue) (driver.Result, error)
}

func (c *venueStubConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *venueStubConn) Close() error { return nil }
func (c *venueStubConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *venueStubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if c.state != nil {
		c.state.begun++
	}
	return &stubTx{state: c.state}, nil
}
func (c *venueStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.queryFn != nil {
		return c.queryFn(query, args)
	}
	return &stubRows{}, nil
}
func (c *venueStubConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.execFn != nil {
		return c.execFn(query, args)
	}
	return driver.RowsAffected(1), nil
}

func venueStubRow(v repository.Venue) driver.Rows {
	now := time.Now().UTC()
	var capacity driver.Value
	if v.Capacity.Valid {
		capacity = int64(v.Capacity.Int32)
	}
	var authorID driver.Value
	if v.AuthorID.Valid {
		authorID = v.AuthorID.UUID.String()
	}
	var englishName, normalizedEnglishName driver.Value
	if v.EnglishName.Valid {
		englishName = v.EnglishName.String
		normalizedEnglishName = normalizeVenueName(v.EnglishName.String)
	}
	return &stubRows{
		cols: []string{
			"id", "official_name", "address", "latitude", "longitude",
			"related_links", "capacity", "rating_sum", "rating_count", "status",
			"author_id", "created_at", "updated_at", "credit_score", "credit_count",
			"high_credit_since", "low_credit_since", "normalized_name",
			"english_name", "normalized_english_name",
		},
		data: [][]driver.Value{{
			v.ID.String(), v.OfficialName, v.Address, v.Latitude, v.Longitude,
			"{}", capacity, v.RatingSum, int64(v.RatingCount), v.Status,
			authorID, now, now, int64(v.CreditScore), int64(v.CreditCount),
			nil, nil, normalizeVenueName(v.OfficialName),
			englishName, normalizedEnglishName,
		}},
	}
}

func TestNormalizeVenueName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Ｋアリーナ横浜", "kアリーナ横浜"},
		{"Kアリーナ横浜", "kアリーナ横浜"},
		{"k アリーナ　横浜", "kアリーナ横浜"},
		{"Ｋｱﾘｰﾅ横浜", "kアリーナ横浜"},
		{"  　\t\n  ", ""},
	}
	for _, tc := range cases {
		if got := normalizeVenueName(tc.in); got != tc.want {
			t.Errorf("normalizeVenueName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestVenueServiceSearchVenuesNormalizationAndEscaping(t *testing.T) {
	ctx := context.Background()
	var capturedQuery string
	var capturedLimit int64
	var queryCount int

	db := sql.OpenDB(&venueStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			if !strings.Contains(query, "normalize($2::text, NFKC)") ||
				!strings.Contains(query, "v.normalized_name LIKE") ||
				!strings.Contains(query, "v.normalized_english_name LIKE") {
				t.Fatalf("expected SQL-side term normalization matched against normalized_name and normalized_english_name, got: %s", query)
			}
			capturedLimit, _ = args[0].Value.(int64)
			capturedQuery, _ = args[1].Value.(string)
			return &stubRows{
				cols: []string{"id", "official_name", "english_name", "address", "latitude", "longitude", "rating_sum", "rating_count", "status"},
				data: [][]driver.Value{{
					uuid.NewString(), "Ｋアリーナ横浜", "K-Arena Yokohama", "Yokohama", float64(35.464), float64(139.631), float64(0), int64(0), "APPROVED",
				}},
			}, nil
		},
	})
	defer db.Close()

	svc := NewVenueService(store.New(db))

	// Whitespace-only query (including full-width space) skips DB entirely
	emptyRows, err := svc.SearchVenues(ctx, " 　 ", 10)
	if err != nil || len(emptyRows) != 0 || queryCount != 0 {
		t.Fatalf("expected empty result without DB query, got rows=%d err=%v queryCount=%d", len(emptyRows), err, queryCount)
	}

	// Raw (trimmed) query is passed; SQL normalizes and LIKE-escapes it.
	rows, err := svc.SearchVenues(ctx, `Ｋ アリーナ_100%\横浜`, 10)
	if err != nil {
		t.Fatalf("SearchVenues returned error: %v", err)
	}
	if len(rows) != 1 || rows[0].OfficialName != "Ｋアリーナ横浜" || rows[0].EnglishName.String != "K-Arena Yokohama" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if capturedQuery != `Ｋ アリーナ_100%\横浜` {
		t.Fatalf("unexpected query arg: got %q", capturedQuery)
	}
	if capturedLimit != 10 {
		t.Fatalf("unexpected limit: got %d", capturedLimit)
	}
}

func TestVenueServiceDuplicatePrevention(t *testing.T) {
	ctx := context.Background()
	user := repository.User{ID: uuid.New(), DisplayName: "alice", Role: "USER"}
	existingVenue := repository.Venue{
		ID:           uuid.New(),
		OfficialName: "Ｋアリーナ横浜",
		Address:      "Yokohama",
		Latitude:     35.464,
		Longitude:    139.631,
		Status:       "APPROVED",
	}

	t.Run("CreateVenue rejects normalized duplicate with ErrVenueAlreadyExists and rolls back tx", func(t *testing.T) {
		txState := &stubTxState{}
		var locks []string
		var insertCalled bool

		db := sql.OpenDB(&venueStubConnector{
			state: txState,
			execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
				if strings.Contains(query, "pg_advisory_xact_lock") && len(args) > 0 {
					locks = append(locks, args[0].Value.(string))
				}
				return driver.RowsAffected(1), nil
			},
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "FROM users"):
					return userStubRows(user), nil
				case strings.Contains(query, "FindDuplicateVenue"):
					if args[1].Value != "K アリーナ横浜" {
						t.Fatalf("expected raw official_name 'K アリーナ横浜', got %v", args[1].Value)
					}
					return venueStubRow(existingVenue), nil
				case strings.Contains(query, "INSERT INTO venues"):
					insertCalled = true
					return venueStubRow(existingVenue), nil
				default:
					return &stubRows{}, nil
				}
			},
		})
		defer db.Close()

		svc := NewVenueService(store.New(db))
		_, err := svc.CreateVenue(ctx, CreateVenueInput{
			OfficialName: "K アリーナ横浜",
			Latitude:     35.464,
			Longitude:    139.631,
			AuthorID:     user.ID,
		})
		if !errors.Is(err, ErrVenueAlreadyExists) {
			t.Fatalf("expected ErrVenueAlreadyExists, got %v", err)
		}
		var dupErr *VenueAlreadyExistsError
		if !errors.As(err, &dupErr) || dupErr.ExistingVenue.ID != existingVenue.ID {
			t.Fatalf("expected existing venue %s, got %+v", existingVenue.ID, dupErr)
		}
		if insertCalled {
			t.Fatal("CreateVenue must not insert when duplicate exists")
		}
		if len(locks) != 1 || locks[0] != "venue:name:kアリーナ横浜" {
			t.Fatalf("unexpected lock keys: %v", locks)
		}
		if txState.begun != 1 || txState.committed != 0 || txState.rolledBack != 1 {
			t.Fatalf("unexpected tx state: %+v", txState)
		}
	})

	t.Run("UpdateVenue excludes self and rejects collision with another venue", func(t *testing.T) {
		targetVenue := repository.Venue{
			ID:           uuid.New(),
			OfficialName: "Other Hall",
			Status:       "PENDING",
			AuthorID:     uuid.NullUUID{UUID: user.ID, Valid: true},
		}
		var gotExcludeID any
		var updateCalled bool

		db := sql.OpenDB(&venueStubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "FROM users"):
					return userStubRows(user), nil
				case strings.Contains(query, "GetVenue"):
					return venueStubRow(targetVenue), nil
				case strings.Contains(query, "FindDuplicateVenue"):
					gotExcludeID = args[0].Value
					return venueStubRow(existingVenue), nil
				case strings.Contains(query, "UPDATE venues"):
					updateCalled = true
					return venueStubRow(targetVenue), nil
				default:
					return &stubRows{}, nil
				}
			},
		})
		defer db.Close()

		svc := NewVenueService(store.New(db))
		_, err := svc.UpdateVenue(ctx, targetVenue.ID, CreateVenueInput{
			OfficialName: "Kアリーナ横浜",
			Latitude:     35.464,
			Longitude:    139.631,
			AuthorID:     user.ID,
		})
		if !errors.Is(err, ErrVenueAlreadyExists) {
			t.Fatalf("expected ErrVenueAlreadyExists, got %v", err)
		}
		if gotExcludeID != targetVenue.ID.String() {
			t.Fatalf("expected exclude_id=%s, got %v", targetVenue.ID, gotExcludeID)
		}
		if updateCalled {
			t.Fatal("UpdateVenue must not update when duplicate exists")
		}
	})
}

func TestVenueServiceUpdateCollisionScope(t *testing.T) {
	ctx := context.Background()
	user := repository.User{ID: uuid.New(), DisplayName: "alice", Role: "USER"}
	other := repository.Venue{ID: uuid.New(), OfficialName: "Other", Status: "APPROVED"}
	target := repository.Venue{
		ID: uuid.New(), OfficialName: "Ｋアリーナ横浜", Status: "PENDING",
		AuthorID: uuid.NullUUID{UUID: user.ID, Valid: true},
	}

	run := func(t *testing.T, input CreateVenueInput) (dupChecks int, gotName any, err error) {
		t.Helper()
		db := sql.OpenDB(&venueStubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "FROM users"):
					return userStubRows(user), nil
				case strings.Contains(query, "FindDuplicateVenue"):
					dupChecks++
					gotName = args[1].Value
					return venueStubRow(other), nil
				case strings.Contains(query, "GetVenue"), strings.Contains(query, "UPDATE venues"):
					return venueStubRow(target), nil
				default:
					return &stubRows{}, nil
				}
			},
		})
		defer db.Close()
		input.AuthorID = user.ID
		input.Latitude, input.Longitude = 35.4, 139.6
		_, err = NewVenueService(store.New(db)).UpdateVenue(ctx, target.ID, input)
		return
	}

	t.Run("unchanged name skips duplicate check (legacy duplicates stay editable)", func(t *testing.T) {
		n, _, err := run(t, CreateVenueInput{OfficialName: "Ｋアリーナ横浜", Address: "new"})
		if err != nil || n != 0 {
			t.Fatalf("expected no check and no error, got checks=%d err=%v", n, err)
		}
	})
	t.Run("width-only name change of itself is allowed", func(t *testing.T) {
		n, _, err := run(t, CreateVenueInput{OfficialName: "K アリーナ横浜"})
		if err != nil || n != 0 {
			t.Fatalf("expected no check and no error, got checks=%d err=%v", n, err)
		}
	})
	t.Run("rename into another venue is blocked", func(t *testing.T) {
		n, name, err := run(t, CreateVenueInput{OfficialName: "Other"})
		if !errors.Is(err, ErrVenueAlreadyExists) || n != 1 || name != "Other" {
			t.Fatalf("unexpected: checks=%d name=%v err=%v", n, name, err)
		}
	})
}

func TestVenueServiceCreateRejectsEmptyNormalizedName(t *testing.T) {
	user := repository.User{ID: uuid.New(), DisplayName: "alice", Role: "USER"}
	db := sql.OpenDB(&venueStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FROM users") {
				return userStubRows(user), nil
			}
			t.Fatalf("unexpected query: %s", query)
			return nil, nil
		},
	})
	defer db.Close()
	_, err := NewVenueService(store.New(db)).CreateVenue(context.Background(), CreateVenueInput{OfficialName: " 　 ", AuthorID: user.ID})
	if !errors.Is(err, ErrVenueNameRequired) {
		t.Fatalf("expected ErrVenueNameRequired, got %v", err)
	}
}

func TestEnsureVenueModificationNoCollision(t *testing.T) {
	current := repository.Venue{ID: uuid.New(), OfficialName: "Ｋアリーナ横浜", Status: "APPROVED"}
	other := repository.Venue{ID: uuid.New(), OfficialName: "Other", Status: "APPROVED"}
	var checks int
	var locks []string
	db := sql.OpenDB(&venueStubConnector{
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			if strings.Contains(query, "pg_advisory_xact_lock") {
				locks = append(locks, args[0].Value.(string))
			}
			return driver.RowsAffected(1), nil
		},
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FindDuplicateVenue"):
				checks++
				return venueStubRow(other), nil
			case strings.Contains(query, "GetVenue"):
				return venueStubRow(current), nil
			}
			return &stubRows{}, nil
		},
	})
	defer db.Close()
	q := repository.New(db)
	ctx := context.Background()

	if err := ensureVenueModificationNoCollision(ctx, q, current.ID, map[string]interface{}{"address": "x"}); err != nil || checks != 0 {
		t.Fatalf("non-name change must pass without check: err=%v checks=%d", err, checks)
	}
	if err := ensureVenueModificationNoCollision(ctx, q, current.ID, map[string]interface{}{"officialName": "K アリーナ横浜"}); err != nil || checks != 0 {
		t.Fatalf("width-only change must pass without check: err=%v checks=%d", err, checks)
	}
	err := ensureVenueModificationNoCollision(ctx, q, current.ID, map[string]interface{}{"officialName": "Other"})
	if !errors.Is(err, ErrVenueAlreadyExists) || checks != 1 {
		t.Fatalf("expected collision, got err=%v checks=%d", err, checks)
	}
	if len(locks) != 1 || locks[0] != "venue:name:other" {
		t.Fatalf("expected name lock before duplicate check, got %v", locks)
	}
}

func modificationRequestStubRows(mr repository.ModificationRequest, withAuthorName bool) driver.Rows {
	cols := []string{
		"id", "entity_type", "entity_id", "author_id", "proposed_data",
		"reason", "status", "trust_score", "trust_count",
		"high_trust_since", "low_trust_since", "resolved_at", "created_at", "updated_at",
	}
	now := time.Now().UTC()
	row := []driver.Value{
		mr.ID.String(), mr.EntityType, mr.EntityID.String(), mr.AuthorID.UUID.String(), []byte(mr.ProposedData),
		mr.Reason, mr.Status, int64(mr.TrustScore), int64(mr.TrustCount),
		now, nil, nil, now, now,
	}
	if withAuthorName {
		cols = append(cols, "author_display_name", "author_experience", "author_is_admin")
		row = append(row, "author", int64(0), false)
	}
	return &stubRows{cols: cols, data: [][]driver.Value{row}}
}

// A venue rename that collides only after reaching high trust must be dropped (like a rejection),
// never retried forever or allowed to block the deciding vote.
func TestVenueModificationCollisionAtApplyDropsRequest(t *testing.T) {
	ctx := context.Background()
	voter := repository.User{ID: uuid.New(), DisplayName: "voter", Role: "USER"}
	venue := repository.Venue{ID: uuid.New(), OfficialName: "Old Hall", Status: "APPROVED"}
	other := repository.Venue{ID: uuid.New(), OfficialName: "ZEPP HANEDA", Status: "APPROVED"}
	req := repository.ModificationRequest{
		ID: uuid.New(), EntityType: "VENUE", EntityID: venue.ID,
		AuthorID:     uuid.NullUUID{UUID: uuid.New(), Valid: true},
		ProposedData: []byte(`{"officialName":"Zepp Haneda"}`),
		Status:       "PENDING", TrustScore: MinApplyTrustThreshold, TrustCount: MinTrustVotes,
	}

	type calls struct {
		deleted, voteUpserted, venueUpdated bool
		locks                               []string
	}
	newDB := func(c *calls, state *stubTxState, listHighTrust bool) *sql.DB {
		return sql.OpenDB(&venueStubConnector{
			state: state,
			execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
				switch {
				case strings.Contains(query, "name: DeleteModificationRequest :execrows"):
					if args[0].Value != req.ID.String() {
						t.Fatalf("unexpected delete id %v", args[0].Value)
					}
					c.deleted = true
				case strings.Contains(query, "pg_advisory_xact_lock"):
					c.locks = append(c.locks, args[0].Value.(string))
				}
				return driver.RowsAffected(1), nil
			},
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "FROM users"):
					return userStubRows(voter), nil
				case strings.Contains(query, "name: UpsertModificationRequestVote"):
					c.voteUpserted = true
					return &stubRows{cols: []string{"inserted"}, data: [][]driver.Value{{true}}}, nil
				case strings.Contains(query, "name: GetModificationRequest :one"):
					return modificationRequestStubRows(req, true), nil
				case strings.Contains(query, "name: GetEntityCreditScore"):
					return &stubRows{cols: []string{"credit_score"}, data: [][]driver.Value{{int64(0)}}}, nil
				case strings.Contains(query, "name: RecalculateModificationRequestTrust"):
					return modificationRequestStubRows(req, false), nil
				case listHighTrust && strings.Contains(query, "name: ListSustainedHighTrustModificationRequests"):
					return modificationRequestStubRows(req, false), nil
				case strings.Contains(query, "name: GetVenue :one"):
					return venueStubRow(venue), nil
				case strings.Contains(query, "name: FindDuplicateVenue"):
					return venueStubRow(other), nil
				case strings.Contains(query, "UPDATE venues"):
					c.venueUpdated = true
					return venueStubRow(venue), nil
				}
				return &stubRows{}, nil
			},
		})
	}

	t.Run("deciding vote is saved and the unappliable request is deleted", func(t *testing.T) {
		c, state := &calls{}, &stubTxState{}
		db := newDB(c, state, false)
		defer db.Close()
		svc := NewCreditService(store.New(db), nil)
		svc.lastLifecycleRun.Store(time.Now().UnixNano()) // isolate the vote path from the lifecycle sweep

		if _, err := svc.VoteModificationRequestTrust(ctx, req.ID, voter.ID, 1); err != nil {
			t.Fatalf("vote must succeed, got %v", err)
		}
		if !c.voteUpserted || !c.deleted || c.venueUpdated {
			t.Fatalf("unexpected calls: %+v", c)
		}
		if len(c.locks) != 1 || c.locks[0] != "venue:name:zepphaneda" {
			t.Fatalf("expected name lock during apply, got %v", c.locks)
		}
		if state.committed != 1 {
			t.Fatalf("vote tx must commit, got %+v", state)
		}
	})

	t.Run("lifecycle deletes the unappliable request instead of retrying", func(t *testing.T) {
		c := &calls{}
		db := newDB(c, &stubTxState{}, true)
		defer db.Close()
		svc := NewCreditService(store.New(db), nil)

		if err := svc.ProcessSustainedLifecycle(ctx); err != nil {
			t.Fatalf("ProcessSustainedLifecycle failed: %v", err)
		}
		if !c.deleted || c.venueUpdated {
			t.Fatalf("unexpected calls: %+v", c)
		}
	})
}

func TestVenueServiceEnglishName(t *testing.T) {
	ctx := context.Background()
	user := repository.User{ID: uuid.New(), DisplayName: "alice", Role: "USER"}
	target := repository.Venue{
		ID: uuid.New(), OfficialName: "東京ドーム", Status: "PENDING",
		EnglishName: sql.NullString{String: "Tokyo Dome", Valid: true},
		AuthorID:    uuid.NullUUID{UUID: user.ID, Valid: true},
	}
	str := func(s string) *string { return &s }

	// run returns the english_name argument ($2) sent with the INSERT or UPDATE.
	run := func(t *testing.T, update bool, englishName *string) any {
		t.Helper()
		var got any = "not called"
		db := sql.OpenDB(&venueStubConnector{
			queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "FROM users"):
					return userStubRows(user), nil
				case strings.Contains(query, "INSERT INTO venues"), strings.Contains(query, "UPDATE venues"):
					got = args[1].Value
					return venueStubRow(target), nil
				case strings.Contains(query, "GetVenue"):
					return venueStubRow(target), nil
				default:
					return &stubRows{}, nil
				}
			},
		})
		defer db.Close()
		svc := NewVenueService(store.New(db))
		input := CreateVenueInput{
			OfficialName: "東京ドーム", EnglishName: englishName,
			Latitude: 35.705, Longitude: 139.751, AuthorID: user.ID,
		}
		var err error
		if update {
			_, err = svc.UpdateVenue(ctx, target.ID, input)
		} else {
			_, err = svc.CreateVenue(ctx, input)
		}
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return got
	}

	cases := []struct {
		name        string
		update      bool
		englishName *string
		want        any
	}{
		{"create trims the English name", false, str("  Tokyo Dome "), "Tokyo Dome"},
		{"create stores a blank English name as NULL", false, str("  "), nil},
		{"update without englishName keeps the current value", true, nil, nil},
		{"update with an empty englishName clears it", true, str(""), ""},
		{"update trims the English name", true, str(" Tokyo Dome City "), "Tokyo Dome City"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := run(t, c.update, c.englishName); got != c.want {
				t.Fatalf("english_name arg = %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestApplyVenueModificationEnglishName(t *testing.T) {
	ctx := context.Background()
	venue := repository.Venue{ID: uuid.New(), OfficialName: "東京ドーム", Status: "APPROVED"}

	cases := []struct {
		name string
		data map[string]interface{}
		want any
	}{
		{"sets the trimmed English name", map[string]interface{}{"englishName": " Tokyo Dome "}, "Tokyo Dome"},
		{"empty string clears it", map[string]interface{}{"englishName": ""}, ""},
		{"absent key keeps it", map[string]interface{}{"address": "Bunkyo"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got any = "not called"
			db := sql.OpenDB(&venueStubConnector{
				queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
					if strings.Contains(query, "UPDATE venues") {
						got = args[1].Value
					}
					return venueStubRow(venue), nil
				},
			})
			defer db.Close()
			if err := applyVenueModification(ctx, repository.New(db), venue.ID, c.data); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Fatalf("english_name arg = %#v, want %#v", got, c.want)
			}
		})
	}
}
