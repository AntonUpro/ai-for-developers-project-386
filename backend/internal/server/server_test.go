package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/api"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/calendar"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/testdb"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5/pgxpool"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
)

func TestHealthSmoke(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), nil).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
	}
	if got, want := strings.TrimSpace(res.Body.String()), `{"status":"ok"}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestListEventTypesEmpty(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	req := httptest.NewRequest(http.MethodGet, "/api/event-types", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), store.New(pool)).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
	}
	if got, want := strings.TrimSpace(res.Body.String()), `[]`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
	if got := res.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestListEventTypesSortedWithNullableDescription(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO event_types (id, name, description, duration_minutes)
		VALUES
			('zulu-30', 'Zulu', NULL, 30),
			('beta-15', 'Alpha', NULL, 15),
			('alpha-30', 'Alpha', 'Описание', 30)
	`)
	if err != nil {
		t.Fatalf("seed event types: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/event-types", nil)
	res := httptest.NewRecorder()
	newTestHandler(t, t.TempDir(), store.New(pool)).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
	}

	var got []api.EventType
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(got) != 3 {
		t.Fatalf("len(event types) = %d, want 3; body = %s", len(got), res.Body.String())
	}
	assertEventType(t, got[0], "alpha-30", "Alpha", ptr("Описание"), 30)
	assertEventType(t, got[1], "beta-15", "Alpha", nil, 15)
	assertEventType(t, got[2], "zulu-30", "Zulu", nil, 30)
	assertOpenAPIResponse(t, req, res)
}

func TestListEventTypesStoreFailure(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/event-types", nil)
	res := httptest.NewRecorder()
	newTestHandler(t, t.TempDir(), failingEventTypeStore{}).ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusInternalServerError, res.Body.String())
	}
	if strings.Contains(res.Body.String(), "database is down") {
		t.Fatalf("body leaks internal error: %s", res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "INTERNAL_ERROR" {
		t.Fatalf("code = %q, want INTERNAL_ERROR", got.Code)
	}
	if got.Message != internalErrorMessage {
		t.Fatalf("message = %q, want %q", got.Message, internalErrorMessage)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestCreateEventType(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	req := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(
		`{"id":"consultation-30","name":"Консультация","description":"Разберём задачу.","durationMinutes":30}`,
	))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), store.New(pool)).ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusCreated, res.Body.String())
	}
	var got api.EventType
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	assertEventType(t, got, "consultation-30", "Консультация", ptr("Разберём задачу."), 30)
	assertOpenAPIResponse(t, req, res)

	var description *string
	var name string
	var duration int32
	err := pool.QueryRow(context.Background(), `
		SELECT name, description, duration_minutes FROM event_types WHERE id = 'consultation-30'
	`).Scan(&name, &description, &duration)
	if err != nil {
		t.Fatalf("query created event type: %v", err)
	}
	if name != "Консультация" || description == nil || *description != "Разберём задачу." || duration != 30 {
		t.Fatalf("stored event type = name %q description %v duration %d", name, description, duration)
	}
}

func TestCreateEventTypeNormalizesFields(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	handler := newTestHandler(t, t.TempDir(), store.New(pool))

	tests := []struct {
		name     string
		body     string
		wantName string
		wantDesc *string
		wantDur  int32
	}{
		{
			name:     "trims name and description",
			body:     `{"id":"trimmed-30","name":"  Консультация  ","description":"  Разберём задачу.  ","durationMinutes":30}`,
			wantName: "Консультация",
			wantDesc: ptr("Разберём задачу."),
			wantDur:  30,
		},
		{
			name:     "missing description becomes null",
			body:     `{"id":"missing-desc-15","name":"Без описания","durationMinutes":15}`,
			wantName: "Без описания",
			wantDur:  15,
		},
		{
			name:     "null description becomes null",
			body:     `{"id":"null-desc-15","name":"Без описания","description":null,"durationMinutes":15}`,
			wantName: "Без описания",
			wantDur:  15,
		},
		{
			name:     "empty description becomes null",
			body:     `{"id":"empty-desc-15","name":"Без описания","description":"","durationMinutes":15}`,
			wantName: "Без описания",
			wantDur:  15,
		},
		{
			name:     "whitespace description becomes null",
			body:     `{"id":"spaces-desc-15","name":"Без описания","description":"   ","durationMinutes":15}`,
			wantName: "Без описания",
			wantDur:  15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()

			handler.ServeHTTP(res, req)

			if res.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusCreated, res.Body.String())
			}
			var got api.EventType
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			assertEventType(t, got, extractID(t, tt.body), tt.wantName, tt.wantDesc, tt.wantDur)
			assertOpenAPIResponse(t, req, res)
		})
	}
}

func TestCreateEventTypeValidation(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	handler := newTestHandler(t, t.TempDir(), store.New(pool))

	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{name: "missing id", body: `{"name":"Name","durationMinutes":30}`, wantField: "id"},
		{name: "empty id", body: `{"id":"","name":"Name","durationMinutes":30}`, wantField: "id"},
		{name: "uppercase id", body: `{"id":"Consultation","name":"Name","durationMinutes":30}`, wantField: "id"},
		{name: "double hyphen id", body: `{"id":"a--b","name":"Name","durationMinutes":30}`, wantField: "id"},
		{name: "trailing hyphen id", body: `{"id":"a-","name":"Name","durationMinutes":30}`, wantField: "id"},
		{name: "too long id", body: `{"id":"` + strings.Repeat("a", 65) + `","name":"Name","durationMinutes":30}`, wantField: "id"},
		{name: "empty name", body: `{"id":"empty-name","name":"","durationMinutes":30}`, wantField: "name"},
		{name: "whitespace name", body: `{"id":"spaces-name","name":"   ","durationMinutes":30}`, wantField: "name"},
		{name: "too long name", body: `{"id":"long-name","name":"` + strings.Repeat("я", 101) + `","durationMinutes":30}`, wantField: "name"},
		{name: "too long description", body: `{"id":"long-desc","name":"Name","description":"` + strings.Repeat("я", 1001) + `","durationMinutes":30}`, wantField: "description"},
		{name: "duration below range", body: `{"id":"duration-low","name":"Name","durationMinutes":4}`, wantField: "durationMinutes"},
		{name: "duration above range", body: `{"id":"duration-high","name":"Name","durationMinutes":485}`, wantField: "durationMinutes"},
		{name: "duration step", body: `{"id":"duration-step","name":"Name","durationMinutes":32}`, wantField: "durationMinutes"},
		{name: "wrong duration type", body: `{"id":"wrong-type","name":"Name","durationMinutes":"30"}`, wantField: "durationMinutes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()

			handler.ServeHTTP(res, req)

			if res.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusBadRequest, res.Body.String())
			}
			var got api.ErrorResponse
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got.Code != "VALIDATION_ERROR" {
				t.Fatalf("code = %q, want VALIDATION_ERROR", got.Code)
			}
			if got.Message != validationErrorMessage {
				t.Fatalf("message = %q, want %q", got.Message, validationErrorMessage)
			}
			if got.FieldErrors == nil || len(*got.FieldErrors) == 0 {
				t.Fatalf("fieldErrors = %v, want error for %q", got.FieldErrors, tt.wantField)
			}
			found := false
			for _, fieldError := range *got.FieldErrors {
				if fieldError.Field == tt.wantField && fieldError.Message != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("fieldErrors = %v, want field %q", *got.FieldErrors, tt.wantField)
			}
			assertOpenAPIResponse(t, req, res)
		})
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM event_types").Scan(&count); err != nil {
		t.Fatalf("count event types: %v", err)
	}
	if count != 0 {
		t.Fatalf("event_types count = %d, want 0", count)
	}
}

func TestCreateEventTypeMalformedJSON(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	req := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(`{"id":`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), store.New(pool)).ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusBadRequest, res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "VALIDATION_ERROR" {
		t.Fatalf("code = %q, want VALIDATION_ERROR", got.Code)
	}
	if got.Message != validationErrorMessage {
		t.Fatalf("message = %q, want %q", got.Message, validationErrorMessage)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestCreateEventTypeDuplicateID(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	handler := newTestHandler(t, t.TempDir(), store.New(pool))
	body := `{"id":"consultation-30","name":"Консультация","durationMinutes":30}`

	first := httptest.NewRecorder()
	firstReq := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(body))
	firstReq.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(first, firstReq)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d; body = %s", first.Code, http.StatusCreated, first.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusConflict, res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "EVENT_TYPE_EXISTS" {
		t.Fatalf("code = %q, want EVENT_TYPE_EXISTS", got.Code)
	}
	if got.Message != eventTypeExistsMessage {
		t.Fatalf("message = %q, want %q", got.Message, eventTypeExistsMessage)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestCreateEventTypeStoreFailure(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/api/event-types", strings.NewReader(
		`{"id":"consultation-30","name":"Консультация","durationMinutes":30}`,
	))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), failingEventTypeStore{}).ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusInternalServerError, res.Body.String())
	}
	if strings.Contains(res.Body.String(), "database is down") {
		t.Fatalf("body leaks internal error: %s", res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "INTERNAL_ERROR" || got.Message != internalErrorMessage {
		t.Fatalf("response = %#v, want INTERNAL_ERROR", got)
	}
	assertOpenAPIResponse(t, req, res)
}

func extractID(t *testing.T, body string) string {
	t.Helper()
	var payload struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	return payload.ID
}

func TestUnknownAPIRouteRejected(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), nil).ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusNotFound, res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "NOT_FOUND" {
		t.Fatalf("code = %q, want NOT_FOUND", got.Code)
	}
	if got.Message != "Ресурс не найден." {
		t.Fatalf("message = %q, want %q", got.Message, "Ресурс не найден.")
	}
}

func TestAPIMiddlewareValidationErrorUsesErrorResponse(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/event-types", nil)
	res := httptest.NewRecorder()

	handleAPIMiddlewareError(
		req.Context(),
		errors.New("invalid request"),
		res,
		req,
		nethttpmiddleware.ErrorHandlerOpts{
			StatusCode:   http.StatusBadRequest,
			MatchedRoute: &nethttpmiddleware.ErrorHandlerOptsMatchedRoute{},
		},
	)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusBadRequest, res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "VALIDATION_ERROR" {
		t.Fatalf("code = %q, want VALIDATION_ERROR", got.Code)
	}
	if got.Message != "Проверьте корректность заполнения полей." {
		t.Fatalf("message = %q", got.Message)
	}
}

func TestSPAFallback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	index := []byte("<!doctype html><title>Calendar</title>")
	if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0o600); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/booking/some/route", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, dir, nil).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
	if !strings.Contains(res.Body.String(), "<title>Calendar</title>") {
		t.Fatalf("body = %q, want index.html", res.Body.String())
	}
}

func TestRootWithoutFrontendBuild(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir(), nil).ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotFound)
	}
}

func newTestHandler(t *testing.T, staticDir string, eventTypes EventTypeStore) http.Handler {
	t.Helper()
	return newTestHandlerWithDeps(t, staticDir, Deps{EventTypes: eventTypes})
}

func newTestHandlerWithDeps(t *testing.T, staticDir string, deps Deps) http.Handler {
	t.Helper()
	handler, err := New(staticDir, deps)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

type failingEventTypeStore struct{}

func (failingEventTypeStore) ListEventTypes(context.Context) ([]store.EventType, error) {
	return nil, errors.New("database is down")
}

func (failingEventTypeStore) CreateEventType(context.Context, store.CreateEventTypeParams) (store.EventType, error) {
	return store.EventType{}, errors.New("database is down")
}

func (failingEventTypeStore) GetEventType(context.Context, string) (store.EventType, error) {
	return store.EventType{}, errors.New("database is down")
}

func assertEventType(t *testing.T, got api.EventType, id, name string, description *string, duration int32) {
	t.Helper()
	if got.Id != id || got.Name != name || got.DurationMinutes != duration {
		t.Fatalf("event type = %#v, want id=%q name=%q duration=%d", got, id, name, duration)
	}
	if description == nil {
		if got.Description != nil {
			t.Fatalf("description = %q, want nil", *got.Description)
		}
		return
	}
	if got.Description == nil || *got.Description != *description {
		t.Fatalf("description = %v, want %q", got.Description, *description)
	}
}

func ptr(value string) *string {
	return &value
}

func assertOpenAPIResponse(t *testing.T, req *http.Request, res *httptest.ResponseRecorder) {
	t.Helper()

	spec, err := api.GetSpec()
	if err != nil {
		t.Fatalf("load OpenAPI spec: %v", err)
	}
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		t.Fatalf("create OpenAPI router: %v", err)
	}

	validationRequest := req.Clone(req.Context())
	validationRequest.URL.Path = strings.TrimPrefix(validationRequest.URL.Path, "/api")
	route, pathParams, err := router.FindRoute(validationRequest)
	if err != nil {
		t.Fatalf("find OpenAPI route: %v", err)
	}

	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    validationRequest,
			PathParams: pathParams,
			Route:      route,
		},
		Status: res.Code,
		Header: res.Header(),
		Body:   io.NopCloser(bytes.NewReader(res.Body.Bytes())),
	}
	if err := openapi3filter.ValidateResponse(req.Context(), input); err != nil {
		t.Fatalf("response does not match OpenAPI: %v; body = %s", err, res.Body.String())
	}
}

type fixedClock time.Time

func (c fixedClock) Now() time.Time {
	return time.Time(c)
}

type staticBookedIntervals []calendar.Interval

func (s staticBookedIntervals) ListBookedIntervals(context.Context, time.Time, time.Time) ([]calendar.Interval, error) {
	return s, nil
}

type failingBookedIntervals struct{}

func (failingBookedIntervals) ListBookedIntervals(context.Context, time.Time, time.Time) ([]calendar.Interval, error) {
	return nil, errors.New("bookings database is down")
}

func insertEventType(t *testing.T, pool *pgxpool.Pool, id string, name string, duration int32) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO event_types (id, name, description, duration_minutes)
		VALUES ($1, $2, NULL, $3)
	`, id, name, duration)
	if err != nil {
		t.Fatalf("seed event type %q: %v", id, err)
	}
}

func fixedMoment(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse fixed moment %q: %v", value, err)
	}
	return parsed
}

func moscowMoment(t *testing.T, year int, month time.Month, day, hour, minute int) time.Time {
	t.Helper()
	location, err := time.LoadLocation(calendar.TimeZone)
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	return time.Date(year, month, day, hour, minute, 0, 0, location)
}

func TestListSlotsComputedAndSorted(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	insertEventType(t, pool, "quick-5", "Быстрый созвон", 5)

	now := fixedMoment(t, "2026-06-15T06:00:00Z")
	handler := newTestHandlerWithDeps(t, t.TempDir(), Deps{
		EventTypes: store.New(pool),
		Clock:      fixedClock(now),
	})

	t.Run("thirty minutes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/event-types/consultation-30/slots", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)

		if res.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
		}
		if got := res.Header().Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		if !strings.Contains(res.Body.String(), `"startAt":"2026-06-15T06:30:00Z"`) {
			t.Fatalf("body does not contain UTC RFC 3339 startAt: %s", res.Body.String())
		}

		var got []api.Slot
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(got) != 179 {
			t.Fatalf("len(slots) = %d, want 179", len(got))
		}

		var previous time.Time
		for index, slot := range got {
			if index > 0 && !slot.StartAt.After(previous) {
				t.Fatalf("slots are not sorted by startAt at index %d: %s after %s", index, slot.StartAt, previous)
			}
			if slot.EndAt.Sub(slot.StartAt) != 30*time.Minute {
				t.Fatalf("slot %d duration = %s, want 30m", index, slot.EndAt.Sub(slot.StartAt))
			}
			if !slot.StartAt.After(now) {
				t.Fatalf("slot %d starts at %s, not after now %s", index, slot.StartAt, now)
			}
			if slot.StartAt.Location() != time.UTC || slot.EndAt.Location() != time.UTC {
				t.Fatalf("slot %d is not in UTC: %s - %s", index, slot.StartAt.Location(), slot.EndAt.Location())
			}
			previous = slot.StartAt
		}
		if got[0].StartAt.Format(time.RFC3339) != "2026-06-15T06:30:00Z" {
			t.Fatalf("first startAt = %s, want 2026-06-15T06:30:00Z", got[0].StartAt.Format(time.RFC3339))
		}
		if got[len(got)-1].StartAt.Format(time.RFC3339) != "2026-06-26T14:30:00Z" {
			t.Fatalf("last startAt = %s, want 2026-06-26T14:30:00Z", got[len(got)-1].StartAt.Format(time.RFC3339))
		}
		if got[len(got)-1].EndAt.Format(time.RFC3339) != "2026-06-26T15:00:00Z" {
			t.Fatalf("last endAt = %s, want 2026-06-26T15:00:00Z", got[len(got)-1].EndAt.Format(time.RFC3339))
		}
		assertOpenAPIResponse(t, req, res)
	})

	t.Run("five minutes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/event-types/quick-5/slots", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)

		if res.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
		}
		var got []api.Slot
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(got) == 0 {
			t.Fatal("no slots returned")
		}
		if got[0].EndAt.Sub(got[0].StartAt) != 5*time.Minute {
			t.Fatalf("slot duration = %s, want 5m", got[0].EndAt.Sub(got[0].StartAt))
		}
		if got[len(got)-1].EndAt.Format(time.RFC3339) != "2026-06-26T14:35:00Z" {
			t.Fatalf("last endAt = %s, want 2026-06-26T14:35:00Z", got[len(got)-1].EndAt.Format(time.RFC3339))
		}
		assertOpenAPIResponse(t, req, res)
	})
}

func TestListSlotsEmptyResult(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)

	handler := newTestHandlerWithDeps(t, t.TempDir(), Deps{
		EventTypes: store.New(pool),
		Schedule:   calendar.NewSchedule(calendar.NewAvailability(nil)),
		Clock:      fixedClock(fixedMoment(t, "2026-06-15T06:00:00Z")),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/event-types/consultation-30/slots", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
	}
	if got, want := strings.TrimSpace(res.Body.String()), `[]`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestListSlotsExcludesBookedIntervalsAndAllowsAdjacency(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	insertEventType(t, pool, "deep-60", "Час", 60)

	busy := staticBookedIntervals{{
		StartAt: moscowMoment(t, 2026, time.June, 15, 10, 0),
		EndAt:   moscowMoment(t, 2026, time.June, 15, 11, 0),
	}}
	handler := newTestHandlerWithDeps(t, t.TempDir(), Deps{
		EventTypes:      store.New(pool),
		BookedIntervals: busy,
		Clock:           fixedClock(fixedMoment(t, "2026-06-15T05:00:00Z")),
	})

	mondayStarts := func(eventTypeID string) []string {
		req := httptest.NewRequest(http.MethodGet, "/api/event-types/"+eventTypeID+"/slots", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
		}
		var slots []api.Slot
		if err := json.Unmarshal(res.Body.Bytes(), &slots); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		location, err := time.LoadLocation(calendar.TimeZone)
		if err != nil {
			t.Fatalf("load location: %v", err)
		}
		starts := make([]string, 0, len(slots))
		for _, slot := range slots {
			local := slot.StartAt.In(location)
			if local.Format("2006-01-02") == "2026-06-15" {
				starts = append(starts, local.Format("15:04"))
			}
		}
		assertOpenAPIResponse(t, req, res)
		return starts
	}

	thirty := mondayStarts("consultation-30")
	for _, want := range []string{"09:00", "09:30", "11:00"} {
		if !containsString(thirty, want) {
			t.Fatalf("30-minute slots %v do not contain %s", thirty, want)
		}
	}
	for _, unwanted := range []string{"10:00", "10:30"} {
		if containsString(thirty, unwanted) {
			t.Fatalf("30-minute slots %v unexpectedly contain %s", thirty, unwanted)
		}
	}

	sixty := mondayStarts("deep-60")
	for _, want := range []string{"09:00", "11:00"} {
		if !containsString(sixty, want) {
			t.Fatalf("60-minute slots %v do not contain %s", sixty, want)
		}
	}
	for _, unwanted := range []string{"09:30", "10:00", "10:30"} {
		if containsString(sixty, unwanted) {
			t.Fatalf("60-minute slots %v unexpectedly contain %s", sixty, unwanted)
		}
	}
}

func TestListSlotsUnknownEventType(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	handler := newTestHandlerWithDeps(t, t.TempDir(), Deps{
		EventTypes: store.New(pool),
		Clock:      fixedClock(fixedMoment(t, "2026-06-15T06:00:00Z")),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/event-types/missing-type/slots", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusNotFound, res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "EVENT_TYPE_NOT_FOUND" {
		t.Fatalf("code = %q, want EVENT_TYPE_NOT_FOUND", got.Code)
	}
	if got.Message != eventTypeNotFoundMessage {
		t.Fatalf("message = %q, want %q", got.Message, eventTypeNotFoundMessage)
	}
	assertOpenAPIResponse(t, req, res)
}

func TestListSlotsStoreFailure(t *testing.T) {
	t.Parallel()

	t.Run("event type store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/event-types/consultation-30/slots", nil)
		res := httptest.NewRecorder()
		newTestHandlerWithDeps(t, t.TempDir(), Deps{
			EventTypes: failingEventTypeStore{},
		}).ServeHTTP(res, req)

		assertInternalError(t, req, res)
	})

	t.Run("booked intervals store", func(t *testing.T) {
		pool := testdb.New(t)
		insertEventType(t, pool, "consultation-30", "Консультация", 30)

		req := httptest.NewRequest(http.MethodGet, "/api/event-types/consultation-30/slots", nil)
		res := httptest.NewRecorder()
		newTestHandlerWithDeps(t, t.TempDir(), Deps{
			EventTypes:      store.New(pool),
			BookedIntervals: failingBookedIntervals{},
		}).ServeHTTP(res, req)

		assertInternalError(t, req, res)
	})
}

func assertInternalError(t *testing.T, req *http.Request, res *httptest.ResponseRecorder) {
	t.Helper()
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusInternalServerError, res.Body.String())
	}
	if strings.Contains(res.Body.String(), "down") {
		t.Fatalf("body leaks internal error: %s", res.Body.String())
	}
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Code != "INTERNAL_ERROR" || got.Message != internalErrorMessage {
		t.Fatalf("response = %#v, want INTERNAL_ERROR", got)
	}
	assertOpenAPIResponse(t, req, res)
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
