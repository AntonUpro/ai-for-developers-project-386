// Package server собирает HTTP-приложение: API по контракту OpenAPI
// и раздачу статики фронтенда.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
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
)

const (
	internalErrorMessage     = "Внутренняя ошибка сервера. Попробуйте ещё раз позже."
	validationErrorMessage   = "Проверьте корректность заполнения полей."
	eventTypeExistsMessage   = "Тип события с таким id уже существует."
	eventTypeNotFoundMessage = "Тип события не найден."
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

// Deps — зависимости HTTP-приложения.
type Deps struct {
	EventTypes EventTypeStore
	// BookedIntervals исключает существующие Бронирования из Слотов.
	// Пока таблица bookings не создана (тикет 04), зависимость может быть nil.
	BookedIntervals BookingIntervalsStore
	Schedule        *calendar.Schedule
	Clock           calendar.Clock
}

// Server реализует api.ServerInterface, сгенерированный из api/openapi/openapi.yaml.
type Server struct {
	eventTypes      EventTypeStore
	bookedIntervals BookingIntervalsStore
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
	apiHandler := validator(api.Handler(Server{
		eventTypes:      deps.EventTypes,
		bookedIntervals: deps.BookedIntervals,
		schedule:        schedule,
		clock:           clock,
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
