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

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/api"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/testdb"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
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
	handler, err := New(staticDir, eventTypes)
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
