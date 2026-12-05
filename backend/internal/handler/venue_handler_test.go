package handler

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

func TestGetVenuesNearby(t *testing.T) {
	venueID := uuid.New()
	var lastArgs []driver.NamedValue
	queries := 0

	db := sql.OpenDB(&handlerStubConnector{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if !strings.Contains(query, "ListNearbyVenues") {
				t.Fatalf("unexpected query: %s", query)
			}
			queries++
			lastArgs = args
			return &handlerStubRows{
				cols: []string{"id", "official_name", "address", "latitude", "longitude", "rating_sum", "rating_count", "status", "distance_meters"},
				data: [][]driver.Value{{
					venueID.String(), "일본 무도관", "도쿄도 지요다구", float64(35.693318), float64(139.749885), float64(0), int64(0), "APPROVED", float64(12.5),
				}},
			}, nil
		},
	})
	defer db.Close()

	srv := NewServer(&service.Services{Venue: service.NewVenueService(store.New(db))})
	mux := http.NewServeMux()
	HandlerFromMux(srv, mux)

	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}

	t.Run("returns nearby venues with distance and applies defaults", func(t *testing.T) {
		rec := get("/venues/nearby?latitude=35.6933&longitude=139.7498")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		var body []NearbyVenue
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(body) != 1 || body[0].Id == nil || *body[0].Id != venueID ||
			*body[0].OfficialName != "일본 무도관" || body[0].DistanceMeters != 12.5 ||
			body[0].Status == nil || *body[0].Status != NearbyVenueStatusAPPROVED {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
		// args: latitude, longitude, radius_meters, limit (sqlc positional order)
		if lastArgs[2].Value != float64(service.DefaultNearbyVenueRadiusMeters) || lastArgs[3].Value != int64(service.DefaultNearbyVenueLimit) {
			t.Fatalf("expected default radius/limit, got %v / %v", lastArgs[2].Value, lastArgs[3].Value)
		}
	})

	t.Run("caps limit", func(t *testing.T) {
		rec := get("/venues/nearby?latitude=35.6933&longitude=139.7498&radiusMeters=300&limit=999")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if lastArgs[2].Value != float64(300) || lastArgs[3].Value != int64(service.MaxNearbyVenueLimit) {
			t.Fatalf("expected radius 300 and capped limit, got %v / %v", lastArgs[2].Value, lastArgs[3].Value)
		}
	})

	before := queries
	for _, target := range []string{
		"/venues/nearby?latitude=91&longitude=139.7",
		"/venues/nearby?latitude=35.6&longitude=-181",
		"/venues/nearby?latitude=NaN&longitude=139.7",
		"/venues/nearby?latitude=35.6&longitude=139.7&radiusMeters=0",
		"/venues/nearby?latitude=35.6&longitude=139.7&radiusMeters=1001",
		"/venues/nearby?longitude=139.7",
	} {
		if rec := get(target); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d (%s)", target, rec.Code, rec.Body.String())
		}
	}
	if queries != before {
		t.Fatalf("invalid requests must not reach the database")
	}
}
