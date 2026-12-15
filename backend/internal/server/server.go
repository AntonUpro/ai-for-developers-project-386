// Package server собирает HTTP-приложение: API по контракту OpenAPI
// и раздачу статики фронтенда.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/api"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/calendar"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	internalErrorMessage     = "Внутренняя ошибка сервера. Попробуйте ещё раз позже."
	validationErrorMessage   = "Проверьте корректность заполнения полей."
	eventTypeExistsMessage   = "Тип события с таким id уже существует."
	eventTypeNotFoundMessage = "Тип события не найден."
	bookingNotFoundMessage   = "Бронирование не найдено."
	slotOccupiedMessage      = "Это время уже занято. Выберите другой Слот."
	slotUnavailableMessage   = "Выбранный Слот больше недоступен. Обновите список и выберите другое время."
)

var eventTypeIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// EventTypeStore читает и создаёт Типы событий.
type EventTypeStore interface {
	ListEventTypes(ctx context.Context) ([]store.EventType, error)
	CreateEventType(ctx context.Context, arg store.CreateEventTypeParams) (store.EventType, error)
	GetEventType(ctx context.Context, id string) (store.EventType, error)
}

// BookingIntervalsStore возвращает существующие Бронирования,
// пересекающиеся с запрошенным диапазоном.
type BookingIntervalsStore interface {
	ListBookedIntervals(ctx context.Context, from, to time.Time) ([]calendar.Interval, error)
}

// BookingStore создаёт Бронирование транзакцией, читает его по UUID
// и возвращает предстоящие Бронирования.
type BookingStore interface {
	BeginBooking(ctx context.Context) (store.BookingTx, error)
	GetBooking(ctx context.Context, id pgtype.UUID) (store.GetBookingRow, error)
	ListBookings(ctx context.Context, now time.Time) ([]store.ListBookingsRow, error)
}

// Deps — зависимости HTTP-приложения.
type Deps struct {
	EventTypes EventTypeStore
	// BookedIntervals исключает существующие Бронирования из Слотов.
	BookedIntervals BookingIntervalsStore
	Bookings        BookingStore
	Schedule        *calendar.Schedule
	Clock           calendar.Clock
}

// Server реализует api.ServerInterface, сгенерированный из api/openapi/openapi.yaml.
type Server struct {
	eventTypes      EventTypeStore
	bookedIntervals BookingIntervalsStore
	bookings        BookingStore
	schedule        *calendar.Schedule
	clock           calendar.Clock
}

// Health отвечает на GET /api/health.
func (Server) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.Health{Status: "ok"})
}

// ListEventTypes отвечает на GET /api/event-types.
func (s Server) ListEventTypes(w http.ResponseWriter, r *http.Request) {
	if s.eventTypes == nil {
		log.Printf("list event types: store is not configured")
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	items, err := s.eventTypes.ListEventTypes(r.Context())
	if err != nil {
		log.Printf("list event types: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	result := make([]api.EventType, 0, len(items))
	for _, item := range items {
		result = append(result, toAPIEventType(item))
	}

	writeJSON(w, http.StatusOK, result)
}

// ListSlots отвечает на GET /api/event-types/{eventTypeId}/slots.
func (s Server) ListSlots(w http.ResponseWriter, r *http.Request, eventTypeId string) {
	if s.eventTypes == nil {
		log.Printf("list slots: store is not configured")
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	eventType, err := s.eventTypes.GetEventType(r.Context(), eventTypeId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "EVENT_TYPE_NOT_FOUND", eventTypeNotFoundMessage)
			return
		}
		log.Printf("get event type for slots: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	now := s.clock.Now()
	windowStart, windowEnd := s.schedule.Window(now)

	var busy []calendar.Interval
	if s.bookedIntervals != nil {
		busy, err = s.bookedIntervals.ListBookedIntervals(r.Context(), windowStart, windowEnd)
		if err != nil {
			log.Printf("list booked intervals: %v", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
			return
		}
	}

	slots := s.schedule.Slots(now, time.Duration(eventType.DurationMinutes)*time.Minute, busy)
	result := make([]api.Slot, 0, len(slots))
	for _, slot := range slots {
		result = append(result, api.Slot{
			StartAt: slot.StartAt.UTC(),
			EndAt:   slot.EndAt.UTC(),
		})
	}

	writeJSON(w, http.StatusOK, result)
}

// CreateEventType отвечает на POST /api/event-types.
func (s Server) CreateEventType(w http.ResponseWriter, r *http.Request) {
	var payload api.CreateEventTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			writeFieldErrors(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage, []api.FieldError{
				{Field: typeErr.Field, Message: "Некорректное значение поля."},
			})
			return
		}
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage)
		return
	}

	params, fieldErrors := validateCreateEventType(payload)
	if len(fieldErrors) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage, fieldErrors)
		return
	}

	if s.eventTypes == nil {
		log.Printf("create event type: store is not configured")
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	created, err := s.eventTypes.CreateEventType(r.Context(), params)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				writeError(w, http.StatusConflict, "EVENT_TYPE_EXISTS", eventTypeExistsMessage)
				return
			case "23514":
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage)
				return
			}
		}
		log.Printf("create event type: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	writeJSON(w, http.StatusCreated, toAPIEventType(created))
}

// CreateBooking отвечает на POST /api/bookings.
func (s Server) CreateBooking(w http.ResponseWriter, r *http.Request) {
	var raw createBookingRaw
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			writeFieldErrors(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage, []api.FieldError{
				{Field: typeErr.Field, Message: "Некорректное значение поля."},
			})
			return
		}
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage)
		return
	}

	payload, parseErrors := parseCreateBooking(raw)
	skip := make(map[string]bool, len(parseErrors))
	for _, fieldError := range parseErrors {
		skip[fieldError.Field] = true
	}
	input, fieldErrors := validateCreateBooking(payload, skip)
	fieldErrors = append(parseErrors, fieldErrors...)
	if len(fieldErrors) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage, fieldErrors)
		return
	}

	if s.bookings == nil {
		log.Printf("create booking: store is not configured")
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	// Время фиксируется один раз на всё создание Бронирования.
	now := s.clock.Now()

	tx, err := s.bookings.BeginBooking(r.Context())
	if err != nil {
		log.Printf("begin create booking: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(r.Context()))
	}()

	eventType, err := tx.GetEventType(r.Context(), input.eventTypeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "EVENT_TYPE_NOT_FOUND", eventTypeNotFoundMessage)
			return
		}
		log.Printf("get event type for booking: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	endAt := input.startAt.Add(time.Duration(eventType.DurationMinutes) * time.Minute)
	if !s.schedule.SlotAvailable(now, input.startAt, endAt) {
		writeError(w, http.StatusConflict, "SLOT_UNAVAILABLE", slotUnavailableMessage)
		return
	}

	created, err := tx.CreateBooking(r.Context(), store.CreateBookingParams{
		EventTypeID: eventType.ID,
		GuestName:   input.guestName,
		GuestEmail:  input.guestEmail,
		StartAt:     pgtype.Timestamptz{Time: input.startAt, Valid: true},
		EndAt:       pgtype.Timestamptz{Time: endAt, Valid: true},
	})
	if err != nil {
		writeBookingWriteError(w, err)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeBookingWriteError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, api.Booking{
		Id:         openapi_types.UUID(created.ID.Bytes),
		EventType:  toAPIEventType(eventType),
		GuestName:  created.GuestName,
		GuestEmail: created.GuestEmail,
		StartAt:    created.StartAt.Time.UTC(),
		EndAt:      created.EndAt.Time.UTC(),
	})
}

// ListBookings отвечает на GET /api/bookings.
func (s Server) ListBookings(w http.ResponseWriter, r *http.Request) {
	if s.bookings == nil {
		log.Printf("list bookings: store is not configured")
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	// Текущий момент фиксируется один раз на весь запрос.
	now := s.clock.Now()

	items, err := s.bookings.ListBookings(r.Context(), now)
	if err != nil {
		log.Printf("list bookings: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	result := make([]api.Booking, 0, len(items))
	for _, item := range items {
		result = append(result, toAPIBooking(store.GetBookingRow(item)))
	}

	writeJSON(w, http.StatusOK, result)
}

// GetBooking отвечает на GET /api/bookings/{bookingId}.
func (s Server) GetBooking(w http.ResponseWriter, r *http.Request, bookingId openapi_types.UUID) {
	if s.bookings == nil {
		log.Printf("get booking: store is not configured")
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	booking, err := s.bookings.GetBooking(r.Context(), pgtype.UUID{Bytes: [16]byte(bookingId), Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "BOOKING_NOT_FOUND", bookingNotFoundMessage)
			return
		}
		log.Printf("get booking: %v", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
		return
	}

	writeJSON(w, http.StatusOK, toAPIBooking(booking))
}

// toAPIBooking преобразует строку Бронирования с вложенным Типом события
// в представление API.
func toAPIBooking(booking store.GetBookingRow) api.Booking {
	eventType := store.EventType{
		ID:              booking.EventTypeID,
		Name:            booking.EventTypeName,
		Description:     booking.EventTypeDescription,
		DurationMinutes: booking.EventTypeDurationMinutes,
	}

	return api.Booking{
		Id:         openapi_types.UUID(booking.ID.Bytes),
		EventType:  toAPIEventType(eventType),
		GuestName:  booking.GuestName,
		GuestEmail: booking.GuestEmail,
		StartAt:    booking.StartAt.Time.UTC(),
		EndAt:      booking.EndAt.Time.UTC(),
	}
}

// writeBookingWriteError преобразует ошибки записи Бронирования в ответы API.
func writeBookingWriteError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23P01" && pgErr.ConstraintName == "bookings_no_overlap":
			writeError(w, http.StatusConflict, "SLOT_OCCUPIED", slotOccupiedMessage)
			return
		case pgErr.Code == "40P01":
			writeError(w, http.StatusConflict, "SLOT_OCCUPIED", slotOccupiedMessage)
			return
		case pgErr.Code == "23514":
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage)
			return
		case pgErr.Code == "23503":
			writeError(w, http.StatusNotFound, "EVENT_TYPE_NOT_FOUND", eventTypeNotFoundMessage)
			return
		}
	}
	log.Printf("create booking: %v", err)
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
}

type bookingInput struct {
	eventTypeID string
	startAt     time.Time
	guestName   string
	guestEmail  string
}

type createBookingRaw struct {
	EventTypeId json.RawMessage `json:"eventTypeId"`
	StartAt     json.RawMessage `json:"startAt"`
	GuestName   json.RawMessage `json:"guestName"`
	GuestEmail  json.RawMessage `json:"guestEmail"`
}

func parseCreateBooking(raw createBookingRaw) (api.CreateBookingRequest, []api.FieldError) {
	var payload api.CreateBookingRequest
	var fieldErrors []api.FieldError

	parseString := func(field string, value json.RawMessage, target *string) {
		if len(value) == 0 {
			return
		}
		if err := json.Unmarshal(value, target); err != nil {
			fieldErrors = append(fieldErrors, api.FieldError{Field: field, Message: "Некорректное значение поля."})
		}
	}
	parseString("eventTypeId", raw.EventTypeId, &payload.EventTypeId)
	parseString("guestName", raw.GuestName, &payload.GuestName)
	parseString("guestEmail", raw.GuestEmail, &payload.GuestEmail)

	if len(raw.StartAt) != 0 {
		if err := json.Unmarshal(raw.StartAt, &payload.StartAt); err != nil {
			fieldErrors = append(fieldErrors, api.FieldError{Field: "startAt", Message: "Укажите дату и время в формате RFC 3339."})
		}
	}

	return payload, fieldErrors
}

func validateCreateBooking(payload api.CreateBookingRequest, skip map[string]bool) (bookingInput, []api.FieldError) {
	var fieldErrors []api.FieldError
	addError := func(field, message string) {
		fieldErrors = append(fieldErrors, api.FieldError{Field: field, Message: message})
	}

	eventTypeID := payload.EventTypeId
	if !skip["eventTypeId"] {
		switch {
		case eventTypeID == "":
			addError("eventTypeId", "Укажите Тип события.")
		case utf8.RuneCountInString(eventTypeID) > 64:
			addError("eventTypeId", "eventTypeId должен содержать не больше 64 символов.")
		case !eventTypeIDPattern.MatchString(eventTypeID):
			addError("eventTypeId", "eventTypeId может содержать только строчные латинские буквы, цифры и одиночные дефисы.")
		}
	}

	if !skip["startAt"] && payload.StartAt.IsZero() {
		addError("startAt", "Выберите Слот.")
	}

	guestName := strings.TrimSpace(payload.GuestName)
	if !skip["guestName"] {
		switch {
		case guestName == "":
			addError("guestName", "Укажите имя.")
		case utf8.RuneCountInString(guestName) > 100:
			addError("guestName", "Имя должно содержать не больше 100 символов.")
		}
	}

	guestEmail := strings.TrimSpace(payload.GuestEmail)
	if !skip["guestEmail"] {
		switch {
		case guestEmail == "":
			addError("guestEmail", "Укажите email.")
		case utf8.RuneCountInString(guestEmail) > 254:
			addError("guestEmail", "Email должен содержать не больше 254 символов.")
		case !isValidEmail(guestEmail):
			addError("guestEmail", "Укажите корректный email.")
		}
	}

	return bookingInput{
		eventTypeID: eventTypeID,
		startAt:     payload.StartAt.UTC(),
		guestName:   guestName,
		guestEmail:  guestEmail,
	}, fieldErrors
}

func isValidEmail(value string) bool {
	if strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	if err != nil {
		return false
	}
	return address.Name == "" && address.Address == value
}

func validateCreateEventType(payload api.CreateEventTypeRequest) (store.CreateEventTypeParams, []api.FieldError) {
	var fieldErrors []api.FieldError
	addError := func(field, message string) {
		fieldErrors = append(fieldErrors, api.FieldError{Field: field, Message: message})
	}

	id := payload.Id
	switch {
	case id == "":
		addError("id", "Укажите id.")
	case utf8.RuneCountInString(id) > 64:
		addError("id", "id должен содержать не больше 64 символов.")
	case !eventTypeIDPattern.MatchString(id):
		addError("id", "id может содержать только строчные латинские буквы, цифры и одиночные дефисы.")
	}

	name := strings.TrimSpace(payload.Name)
	switch {
	case name == "":
		addError("name", "Укажите название.")
	case utf8.RuneCountInString(name) > 100:
		addError("name", "Название должно содержать не больше 100 символов.")
	}

	var description pgtype.Text
	if payload.Description != nil {
		normalized := strings.TrimSpace(*payload.Description)
		switch {
		case utf8.RuneCountInString(normalized) > 1000:
			addError("description", "Описание должно содержать не больше 1000 символов.")
		case normalized != "":
			description = pgtype.Text{String: normalized, Valid: true}
		}
	}

	switch {
	case payload.DurationMinutes < 5 || payload.DurationMinutes > 480:
		addError("durationMinutes", "Длительность должна быть от 5 до 480 минут.")
	case payload.DurationMinutes%5 != 0:
		addError("durationMinutes", "Длительность должна быть кратна 5 минутам.")
	}

	return store.CreateEventTypeParams{
		ID:              id,
		Name:            name,
		Description:     description,
		DurationMinutes: payload.DurationMinutes,
	}, fieldErrors
}

func toAPIEventType(item store.EventType) api.EventType {
	var description *string
	if item.Description.Valid {
		value := item.Description.String
		description = &value
	}
	return api.EventType{
		Id:              item.ID,
		Name:            item.Name,
		Description:     description,
		DurationMinutes: item.DurationMinutes,
	}
}

// New монтирует API под /api (с валидацией запросов по OpenAPI-спецификации),
// все прочие пути обслуживает SPA-раздача из staticDir.
func New(staticDir string, deps Deps) (http.Handler, error) {
	spec, err := api.GetSpec()
	if err != nil {
		return nil, err
	}

	schedule := deps.Schedule
	if schedule == nil {
		schedule = calendar.NewSchedule(calendar.DefaultAvailability())
	}
	clock := deps.Clock
	if clock == nil {
		clock = calendar.SystemClock{}
	}

	// StripPrefix приводит путь запроса к виду спецификации (/event-types),
	// чтобы валидатор и сгенерированные маршруты работали с ней напрямую.
	// Тело запроса валидируют обработчики, чтобы вернуть fieldErrors.
	validator := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		Options:              openapi3filter.Options{ExcludeRequestBody: true},
		ErrorHandlerWithOpts: handleAPIMiddlewareError,
	})
	apiHandler := validator(api.HandlerWithOptions(Server{
		eventTypes:      deps.EventTypes,
		bookedIntervals: deps.BookedIntervals,
		bookings:        deps.Bookings,
		schedule:        schedule,
		clock:           clock,
	}, api.ChiServerOptions{
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage)
		},
	}))

	r := chi.NewRouter()
	r.Use(middleware.Logger, recoverAPI)
	r.Mount("/api", http.StripPrefix("/api", apiHandler))

	spa := newSPAHandler(staticDir)
	r.Get("/", spa)
	r.NotFound(spa)

	return r, nil
}

func handleAPIMiddlewareError(
	_ context.Context,
	_ error,
	w http.ResponseWriter,
	_ *http.Request,
	opts nethttpmiddleware.ErrorHandlerOpts,
) {
	if opts.MatchedRoute == nil || opts.StatusCode == http.StatusNotFound {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Ресурс не найден.")
		return
	}
	if opts.StatusCode == http.StatusBadRequest {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationErrorMessage)
		return
	}
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
}

func recoverAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic in HTTP handler: %v", recovered)
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", internalErrorMessage)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("encode JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, api.ErrorResponse{
		Code:    code,
		Message: message,
	})
}

func writeFieldErrors(w http.ResponseWriter, status int, code, message string, fieldErrors []api.FieldError) {
	writeJSON(w, status, api.ErrorResponse{
		Code:        code,
		Message:     message,
		FieldErrors: &fieldErrors,
	})
}
