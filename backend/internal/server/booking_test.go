package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/api"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCreateBookingAndReadItBack(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventTypeWithDescription(t, pool, "consultation-60", "Консультация", ptr("Разберём задачу."), 60)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	body := `{"eventTypeId":"consultation-60","startAt":"2026-06-15T06:30:00Z","guestName":"  Иван  ","guestEmail":"  guest@example.com  "}`
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusCreated, res.Body.String())
	}
	var created api.Booking
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Id.String() == "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("booking id = %s, want server-generated UUID", created.Id)
	}
	assertEventType(t, created.EventType, "consultation-60", "Консультация", ptr("Разберём задачу."), 60)
	if created.GuestName != "Иван" || created.GuestEmail != "guest@example.com" {
		t.Fatalf("guest = %q %q, want trimmed values", created.GuestName, created.GuestEmail)
	}
	if got, want := created.StartAt.Format(time.RFC3339), "2026-06-15T06:30:00Z"; got != want {
		t.Fatalf("startAt = %s, want %s", got, want)
	}
	if got, want := created.EndAt.Format(time.RFC3339), "2026-06-15T07:30:00Z"; got != want {
		t.Fatalf("endAt = %s, want %s", got, want)
	}
	assertOpenAPIResponse(t, req, res)

	var (
		eventTypeID string
		guestName   string
		guestEmail  string
		startAt     time.Time
		endAt       time.Time
	)
	err := pool.QueryRow(context.Background(), `
		SELECT event_type_id, guest_name, guest_email, start_at, end_at
		FROM bookings
		WHERE id = $1
	`, created.Id).Scan(&eventTypeID, &guestName, &guestEmail, &startAt, &endAt)
	if err != nil {
		t.Fatalf("query created booking: %v", err)
	}
	if eventTypeID != "consultation-60" || guestName != "Иван" || guestEmail != "guest@example.com" {
		t.Fatalf("stored booking = %q %q %q", eventTypeID, guestName, guestEmail)
	}
	if endAt.Sub(startAt) != time.Hour {
		t.Fatalf("stored duration = %s, want 1h", endAt.Sub(startAt))
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/bookings/"+created.Id.String(), nil)
	getRes := httptest.NewRecorder()
	handler.ServeHTTP(getRes, getReq)

	if getRes.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d; body = %s", getRes.Code, http.StatusOK, getRes.Body.String())
	}
	var read api.Booking
	if err := json.Unmarshal(getRes.Body.Bytes(), &read); err != nil {
		t.Fatalf("decode read response: %v", err)
	}
	if read.Id != created.Id {
		t.Fatalf("read id = %s, want %s", read.Id, created.Id)
	}
	assertEventType(t, read.EventType, "consultation-60", "Консультация", ptr("Разберём задачу."), 60)
	if read.GuestName != "Иван" || read.GuestEmail != "guest@example.com" {
		t.Fatalf("read guest = %q %q", read.GuestName, read.GuestEmail)
	}
	if !read.StartAt.Equal(created.StartAt) || !read.EndAt.Equal(created.EndAt) {
		t.Fatalf("read interval = %s–%s, want %s–%s", read.StartAt, read.EndAt, created.StartAt, created.EndAt)
	}
	assertOpenAPIResponse(t, getReq, getRes)
}

func TestCreateBookingAllowsAdjacentAndRepeatedEmail(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	for _, startAt := range []string{"2026-06-15T06:30:00Z", "2026-06-15T07:00:00Z"} {
		req := httptest.NewRequest(http.MethodPost, "/api/bookings", strings.NewReader(
			`{"eventTypeId":"consultation-30","startAt":"`+startAt+`","guestName":"Гость","guestEmail":"guest@example.com"}`,
		))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusCreated {
			t.Fatalf("status for %s = %d, want %d; body = %s", startAt, res.Code, http.StatusCreated, res.Body.String())
		}
	}
}

func TestCreateBookingValidation(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{name: "missing event type", body: `{"startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`, wantField: "eventTypeId"},
		{name: "invalid event type format", body: `{"eventTypeId":"Consultation","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`, wantField: "eventTypeId"},
		{name: "too long event type", body: `{"eventTypeId":"` + strings.Repeat("a", 65) + `","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`, wantField: "eventTypeId"},
		{name: "missing startAt", body: `{"eventTypeId":"consultation-30","guestName":"Гость","guestEmail":"guest@example.com"}`, wantField: "startAt"},
		{name: "invalid startAt format", body: `{"eventTypeId":"consultation-30","startAt":" tomorrow ","guestName":"Гость","guestEmail":"guest@example.com"}`, wantField: "startAt"},
		{name: "wrong startAt type", body: `{"eventTypeId":"consultation-30","startAt":123,"guestName":"Гость","guestEmail":"guest@example.com"}`, wantField: "startAt"},
		{name: "missing guest name", body: `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestEmail":"guest@example.com"}`, wantField: "guestName"},
		{name: "whitespace guest name", body: `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"   ","guestEmail":"guest@example.com"}`, wantField: "guestName"},
		{name: "too long guest name", body: `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"` + strings.Repeat("я", 101) + `","guestEmail":"guest@example.com"}`, wantField: "guestName"},
		{name: "missing email", body: `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость"}`, wantField: "guestEmail"},
		{name: "invalid email", body: `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"not-an-email"}`, wantField: "guestEmail"},
		{name: "too long email", body: `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"` + strings.Repeat("a", 243) + `@example.com"}`, wantField: "guestEmail"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/bookings", strings.NewReader(tt.body))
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
			if got.Code != "VALIDATION_ERROR" || got.Message != validationErrorMessage {
				t.Fatalf("response = %#v, want VALIDATION_ERROR", got)
			}
			if got.FieldErrors == nil || !hasFieldError(*got.FieldErrors, tt.wantField) {
				t.Fatalf("fieldErrors = %v, want field %q", got.FieldErrors, tt.wantField)
			}
			assertOpenAPIResponse(t, req, res)
		})
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 0 {
		t.Fatalf("bookings count = %d, want 0", count)
	}
}

func TestCreateBookingUnknownEventType(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	req := httptest.NewRequest(http.MethodPost, "/api/bookings", strings.NewReader(
		`{"eventTypeId":"missing-type","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`,
	))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusNotFound, res.Body.String())
	}
	assertErrorCode(t, req, res, "EVENT_TYPE_NOT_FOUND", eventTypeNotFoundMessage)
}

func TestCreateBookingUnavailableSlot(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	insertEventType(t, pool, "deep-60", "Час", 60)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	tests := []struct {
		name      string
		eventType string
		startAt   string
	}{
		{name: "start equals now", eventType: "consultation-30", startAt: "2026-06-15T06:00:00Z"},
		{name: "past start", eventType: "consultation-30", startAt: "2026-06-15T05:30:00Z"},
		{name: "off grid", eventType: "consultation-30", startAt: "2026-06-15T06:35:00Z"},
		{name: "before availability", eventType: "consultation-30", startAt: "2026-06-15T05:00:00Z"},
		{name: "outside availability", eventType: "consultation-30", startAt: "2026-06-15T15:30:00Z"},
		{name: "ends after availability", eventType: "deep-60", startAt: "2026-06-15T14:30:00Z"},
		{name: "weekend", eventType: "consultation-30", startAt: "2026-06-20T06:30:00Z"},
		{name: "outside window", eventType: "consultation-30", startAt: "2026-06-29T06:30:00Z"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/bookings", strings.NewReader(
				`{"eventTypeId":"`+tt.eventType+`","startAt":"`+tt.startAt+`","guestName":"Гость","guestEmail":"guest@example.com"}`,
			))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)

			if res.Code != http.StatusConflict {
				t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusConflict, res.Body.String())
			}
			assertErrorCode(t, req, res, "SLOT_UNAVAILABLE", slotUnavailableMessage)
		})
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 0 {
		t.Fatalf("bookings count = %d, want 0", count)
	}
}

func TestCreateBookingOccupiedSlot(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	insertEventType(t, pool, "deep-60", "Час", 60)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	first := postBooking(t, handler, `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Первый","guestEmail":"first@example.com"}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d; body = %s", first.Code, http.StatusCreated, first.Body.String())
	}

	secondReq, second := postBookingWithRequest(t, handler, `{"eventTypeId":"deep-60","startAt":"2026-06-15T06:30:00Z","guestName":"Второй","guestEmail":"second@example.com"}`)
	if second.Code != http.StatusConflict {
		t.Fatalf("second status = %d, want %d; body = %s", second.Code, http.StatusConflict, second.Body.String())
	}
	assertErrorCode(t, secondReq, second, "SLOT_OCCUPIED", slotOccupiedMessage)

	slotsReq := httptest.NewRequest(http.MethodGet, "/api/event-types/deep-60/slots", nil)
	slotsRes := httptest.NewRecorder()
	handler.ServeHTTP(slotsRes, slotsReq)
	if slotsRes.Code != http.StatusOK {
		t.Fatalf("slots status = %d, want %d; body = %s", slotsRes.Code, http.StatusOK, slotsRes.Body.String())
	}
	var slots []api.Slot
	if err := json.Unmarshal(slotsRes.Body.Bytes(), &slots); err != nil {
		t.Fatalf("decode slots: %v", err)
	}
	for _, slot := range slots {
		if slot.StartAt.Format(time.RFC3339) == "2026-06-15T06:30:00Z" {
			t.Fatalf("occupied slot is still returned: %s", slotsRes.Body.String())
		}
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 1 {
		t.Fatalf("bookings count = %d, want 1", count)
	}
}

func TestCreateBookingHTTPRaceAllowsOneBooking(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventType(t, pool, "consultation-30", "Консультация", 30)
	insertEventType(t, pool, "deep-60", "Час", 60)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	type result struct {
		status int
		body   string
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, eventTypeID := range []string{"consultation-30", "deep-60"} {
		body := `{"eventTypeId":"` + eventTypeID + `","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res := postBooking(t, handler, body)
			results <- result{status: res.Code, body: res.Body.String()}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var created, conflicts int
	for res := range results {
		switch res.status {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
			var got api.ErrorResponse
			if err := json.Unmarshal([]byte(res.body), &got); err != nil {
				t.Fatalf("decode conflict: %v", err)
			}
			if got.Code != "SLOT_OCCUPIED" {
				t.Fatalf("conflict code = %q, want SLOT_OCCUPIED; body = %s", got.Code, res.body)
			}
		default:
			t.Fatalf("unexpected status %d: %s", res.status, res.body)
		}
	}
	if created != 1 || conflicts != 1 {
		t.Fatalf("created = %d, conflicts = %d, want 1 and 1", created, conflicts)
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 1 {
		t.Fatalf("bookings count = %d, want 1", count)
	}
}

func TestCreateBookingMapsPostgresConflicts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  *pgconn.PgError
	}{
		{
			name: "overlap",
			err:  &pgconn.PgError{Code: "23P01", ConstraintName: "bookings_no_overlap"},
		},
		{
			name: "deadlock",
			err:  &pgconn.PgError{Code: "40P01"},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			handler := newBookingTestHandler(t, Deps{
				Bookings: &fakeBookingStore{tx: &fakeBookingTx{createErr: tt.err}},
				Clock:    fixedClock(fixedMoment(t, "2026-06-15T06:00:00Z")),
			})

			req, res := postBookingWithRequest(t, handler, `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`)
			if res.Code != http.StatusConflict {
				t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusConflict, res.Body.String())
			}
			assertErrorCode(t, req, res, "SLOT_OCCUPIED", slotOccupiedMessage)
		})
	}
}

func TestCreateBookingMapsCheckViolationToValidationError(t *testing.T) {
	t.Parallel()

	handler := newBookingTestHandler(t, Deps{
		Bookings: &fakeBookingStore{tx: &fakeBookingTx{createErr: &pgconn.PgError{Code: "23514"}}},
		Clock:    fixedClock(fixedMoment(t, "2026-06-15T06:00:00Z")),
	})

	req, res := postBookingWithRequest(t, handler, `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusBadRequest, res.Body.String())
	}
	assertErrorCode(t, req, res, "VALIDATION_ERROR", validationErrorMessage)
}

func TestBookingDependencyFailuresReturnInternalError(t *testing.T) {
	t.Parallel()

	t.Run("begin transaction", func(t *testing.T) {
		handler := newBookingTestHandler(t, Deps{
			Bookings: &fakeBookingStore{beginErr: errors.New("database is down")},
			Clock:    fixedClock(fixedMoment(t, "2026-06-15T06:00:00Z")),
		})

		req, res := postBookingWithRequest(t, handler, `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`)
		assertInternalError(t, req, res)
	})

	t.Run("insert", func(t *testing.T) {
		handler := newBookingTestHandler(t, Deps{
			Bookings: &fakeBookingStore{tx: &fakeBookingTx{createErr: errors.New("database is down")}},
			Clock:    fixedClock(fixedMoment(t, "2026-06-15T06:00:00Z")),
		})

		req, res := postBookingWithRequest(t, handler, `{"eventTypeId":"consultation-30","startAt":"2026-06-15T06:30:00Z","guestName":"Гость","guestEmail":"guest@example.com"}`)
		assertInternalError(t, req, res)
	})

	t.Run("read booking", func(t *testing.T) {
		handler := newBookingTestHandler(t, Deps{
			Bookings: &fakeBookingStore{getErr: errors.New("database is down")},
		})

		req := httptest.NewRequest(http.MethodGet, "/api/bookings/11111111-2222-3333-4444-555555555555", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		assertInternalError(t, req, res)
	})

	t.Run("list bookings", func(t *testing.T) {
		handler := newBookingTestHandler(t, Deps{
			Bookings: &fakeBookingStore{listErr: errors.New("database is down")},
		})

		req := httptest.NewRequest(http.MethodGet, "/api/bookings", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		assertInternalError(t, req, res)
	})
}

func TestGetBookingNotFoundAndInvalidUUID(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	t.Run("missing booking", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/bookings/00000000-0000-0000-0000-000000000000", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusNotFound, res.Body.String())
		}
		assertErrorCode(t, req, res, "BOOKING_NOT_FOUND", bookingNotFoundMessage)
	})

	t.Run("invalid uuid", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/bookings/not-a-uuid", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusBadRequest, res.Body.String())
		}
		assertErrorCode(t, req, res, "VALIDATION_ERROR", validationErrorMessage)
	})
}

func TestListBookingsReturnsOnlyUpcomingSortedWithEventTypes(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	insertEventTypeWithDescription(t, pool, "consultation-30", "Консультация", ptr("Разберём задачу."), 30)
	insertEventTypeWithDescription(t, pool, "deep-60", "Глубокий разбор", nil, 60)

	insertBookingRow(t, pool, "consultation-30", "Прошедший", "past@example.com", "2026-06-15T05:00:00Z", "2026-06-15T05:30:00Z")
	insertBookingRow(t, pool, "consultation-30", "Текущий", "now@example.com", "2026-06-15T06:00:00Z", "2026-06-15T06:30:00Z")
	insertBookingRow(t, pool, "deep-60", "Второй", "second@example.com", "2026-06-15T07:00:00Z", "2026-06-15T08:00:00Z")
	insertBookingRow(t, pool, "consultation-30", "Первый", "first@example.com", "2026-06-15T06:30:00Z", "2026-06-15T07:00:00Z")

	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))
	req := httptest.NewRequest(http.MethodGet, "/api/bookings", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
	}
	var got []api.Booking
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(bookings) = %d, want 2; body = %s", len(got), res.Body.String())
	}

	if got[0].GuestName != "Первый" || got[0].GuestEmail != "first@example.com" {
		t.Fatalf("first booking guest = %#v, want Первый", got[0])
	}
	assertEventType(t, got[0].EventType, "consultation-30", "Консультация", ptr("Разберём задачу."), 30)
	if got := got[0].StartAt.Format(time.RFC3339); got != "2026-06-15T06:30:00Z" {
		t.Fatalf("first startAt = %s, want 2026-06-15T06:30:00Z", got)
	}
	if got := got[0].EndAt.Format(time.RFC3339); got != "2026-06-15T07:00:00Z" {
		t.Fatalf("first endAt = %s, want 2026-06-15T07:00:00Z", got)
	}

	if got[1].GuestName != "Второй" || got[1].GuestEmail != "second@example.com" {
		t.Fatalf("second booking guest = %#v, want Второй", got[1])
	}
	assertEventType(t, got[1].EventType, "deep-60", "Глубокий разбор", nil, 60)
	if got := got[1].StartAt.Format(time.RFC3339); got != "2026-06-15T07:00:00Z" {
		t.Fatalf("second startAt = %s, want 2026-06-15T07:00:00Z", got)
	}
	if got := got[1].EndAt.Format(time.RFC3339); got != "2026-06-15T08:00:00Z" {
		t.Fatalf("second endAt = %s, want 2026-06-15T08:00:00Z", got)
	}
	if got[0].Id.String() == "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("first booking id is empty")
	}
	if !got[0].StartAt.Before(got[1].StartAt) {
		t.Fatalf("bookings are not sorted by startAt: %s, %s", got[0].StartAt, got[1].StartAt)
	}

	var stored int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&stored); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if stored != 4 {
		t.Fatalf("stored bookings = %d, want 4; past and current bookings must remain", stored)
	}

	assertOpenAPIResponse(t, req, res)
}

func TestListBookingsEmpty(t *testing.T) {
	t.Parallel()

	pool := testdbPool(t)
	handler := newBookingHandler(t, pool, fixedMoment(t, "2026-06-15T06:00:00Z"))

	req := httptest.NewRequest(http.MethodGet, "/api/bookings", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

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

func newBookingHandler(t *testing.T, pool *pgxpool.Pool, now time.Time) http.Handler {
	t.Helper()
	bookings := store.NewBookings(pool)
	return newTestHandlerWithDeps(t, t.TempDir(), Deps{
		EventTypes:      store.New(pool),
		BookedIntervals: bookings,
		Bookings:        bookings,
		Clock:           fixedClock(now),
	})
}

func newBookingTestHandler(t *testing.T, deps Deps) http.Handler {
	t.Helper()
	if deps.Schedule == nil {
		deps.Schedule = nil
	}
	return newTestHandlerWithDeps(t, t.TempDir(), deps)
}

func testdbPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testdb.New(t)
}

func insertEventTypeWithDescription(t *testing.T, pool *pgxpool.Pool, id, name string, description *string, duration int32) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO event_types (id, name, description, duration_minutes)
		VALUES ($1, $2, $3, $4)
	`, id, name, description, duration)
	if err != nil {
		t.Fatalf("seed event type %q: %v", id, err)
	}
}

func insertBookingRow(t *testing.T, pool *pgxpool.Pool, eventTypeID, guestName, guestEmail, startAt, endAt string) {
	t.Helper()
	if _, err := insertBookingRawValues(pool, eventTypeID, guestName, guestEmail, startAt, endAt); err != nil {
		t.Fatalf("seed booking %q: %v", guestName, err)
	}
}

func insertBookingRawValues(pool *pgxpool.Pool, eventTypeID, guestName, guestEmail, startAt, endAt string) (pgconn.CommandTag, error) {
	start, err := time.Parse(time.RFC3339, startAt)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	end, err := time.Parse(time.RFC3339, endAt)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return pool.Exec(context.Background(), `
		INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
		VALUES ($1, $2, $3, $4, $5)
	`, eventTypeID, guestName, guestEmail, start, end)
}

func postBooking(t *testing.T, handler http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	_, res := postBookingWithRequest(t, handler, body)
	return res
}

func postBookingWithRequest(t *testing.T, handler http.Handler, body string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/bookings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return req, res
}

func hasFieldError(fieldErrors []api.FieldError, field string) bool {
	for _, item := range fieldErrors {
		if item.Field == field && item.Message != "" {
			return true
		}
	}
	return false
}

func assertErrorCode(t *testing.T, req *http.Request, res *httptest.ResponseRecorder, code, message string) {
	t.Helper()
	var got api.ErrorResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode error response: %v; body = %s", err, res.Body.String())
	}
	if got.Code != code || got.Message != message {
		t.Fatalf("response = %#v, want %s %q", got, code, message)
	}
	if req != nil {
		assertOpenAPIResponse(t, req, res)
	}
}

type fakeBookingStore struct {
	beginErr error
	getErr   error
	listErr  error
	listRows []store.ListBookingsRow
	tx       *fakeBookingTx
}

func (f *fakeBookingStore) BeginBooking(context.Context) (store.BookingTx, error) {
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	if f.tx != nil {
		return f.tx, nil
	}
	return &fakeBookingTx{}, nil
}

func (f *fakeBookingStore) GetBooking(context.Context, pgtype.UUID) (store.GetBookingRow, error) {
	return store.GetBookingRow{}, f.getErr
}

func (f *fakeBookingStore) ListBookings(context.Context, time.Time) ([]store.ListBookingsRow, error) {
	return f.listRows, f.listErr
}

type fakeBookingTx struct {
	getErr    error
	createErr error
	commitErr error
	committed bool
	rolled    bool
}

func (f *fakeBookingTx) GetEventType(context.Context, string) (store.EventType, error) {
	if f.getErr != nil {
		return store.EventType{}, f.getErr
	}
	return store.EventType{
		ID:              "consultation-30",
		Name:            "Консультация",
		DurationMinutes: 30,
	}, nil
}

func (f *fakeBookingTx) CreateBooking(_ context.Context, arg store.CreateBookingParams) (store.CreateBookingRow, error) {
	if f.createErr != nil {
		return store.CreateBookingRow{}, f.createErr
	}
	return store.CreateBookingRow{
		ID:          pgtype.UUID{Bytes: [16]byte{1, 2, 3, 4}, Valid: true},
		EventTypeID: arg.EventTypeID,
		GuestName:   arg.GuestName,
		GuestEmail:  arg.GuestEmail,
		StartAt:     arg.StartAt,
		EndAt:       arg.EndAt,
	}, nil
}

func (f *fakeBookingTx) Commit(context.Context) error {
	if f.commitErr != nil {
		return f.commitErr
	}
	f.committed = true
	return nil
}

func (f *fakeBookingTx) Rollback(context.Context) error {
	f.rolled = true
	return nil
}
