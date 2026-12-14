// Package calendar реализует календарные правила записи: часовой пояс,
// Доступность Владельца, Окно записи и вычисление свободных Слотов.
package calendar

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// TimeZone — единственный поддерживаемый часовой пояс приложения.
const TimeZone = "Europe/Moscow"

// DayInterval — один непрерывный интервал Доступности внутри местных суток.
// Start и End заданы в минутах от местной полуночи; 0 <= Start < End <= 1440.
type DayInterval struct {
	Start int
	End   int
}

// Availability — повторяющийся еженедельный шаблон Доступности.
type Availability struct {
	days map[time.Weekday]DayInterval
}

// NewAvailability создаёт шаблон из интервалов по дням недели.
func NewAvailability(days map[time.Weekday]DayInterval) Availability {
	copied := make(map[time.Weekday]DayInterval, len(days))
	for day, interval := range days {
		copied[day] = interval
	}
	return Availability{days: copied}
}

// DefaultAvailability возвращает шаблон MVP: понедельник–пятница 09:00–18:00,
// суббота и воскресенье — выходные.
func DefaultAvailability() Availability {
	weekday := DayInterval{Start: 9 * 60, End: 18 * 60}
	return NewAvailability(map[time.Weekday]DayInterval{
		time.Monday:    weekday,
		time.Tuesday:   weekday,
		time.Wednesday: weekday,
		time.Thursday:  weekday,
		time.Friday:    weekday,
	})
}

// IntervalFor возвращает интервал Доступности для дня недели.
func (a Availability) IntervalFor(day time.Weekday) (DayInterval, bool) {
	interval, ok := a.days[day]
	return interval, ok
}

// LoadAvailability читает шаблон Доступности из конфигурации. Пустое значение
// означает шаблон по умолчанию.
func LoadAvailability(raw string) (Availability, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultAvailability(), nil
	}
	return ParseAvailability([]byte(trimmed))
}

type rawInterval struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ParseAvailability разбирает и валидирует JSON-шаблон Доступности.
func ParseAvailability(data []byte) (Availability, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var raw map[string]json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return Availability{}, fmt.Errorf("decode availability JSON: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return Availability{}, errors.New("availability JSON must contain a single object")
	}
	if raw == nil {
		return Availability{}, errors.New("availability JSON must be an object")
	}

	days := make(map[time.Weekday]DayInterval, len(raw))
	for name, value := range raw {
		weekday, ok := weekdayByName(name)
		if !ok {
			return Availability{}, fmt.Errorf("unknown weekday %q", name)
		}
		if _, exists := days[weekday]; exists {
			return Availability{}, fmt.Errorf("duplicate weekday %q", name)
		}

		intervalDecoder := json.NewDecoder(bytes.NewReader(value))
		intervalDecoder.DisallowUnknownFields()
		var interval rawInterval
		if err := intervalDecoder.Decode(&interval); err != nil {
			return Availability{}, fmt.Errorf("weekday %q: invalid interval: %w", name, err)
		}

		start, err := parseClock(interval.Start)
		if err != nil {
			return Availability{}, fmt.Errorf("weekday %q: start: %w", name, err)
		}
		end, err := parseClock(interval.End)
		if err != nil {
			return Availability{}, fmt.Errorf("weekday %q: end: %w", name, err)
		}
		if end > 24*60 {
			return Availability{}, fmt.Errorf("weekday %q: end must be within the same day", name)
		}
		if start >= end {
			return Availability{}, fmt.Errorf("weekday %q: start must be before end within the same day", name)
		}

		days[weekday] = DayInterval{Start: start, End: end}
	}

	return Availability{days: days}, nil
}

func weekdayByName(name string) (time.Weekday, bool) {
	switch name {
	case "sunday":
		return time.Sunday, true
	case "monday":
		return time.Monday, true
	case "tuesday":
		return time.Tuesday, true
	case "wednesday":
		return time.Wednesday, true
	case "thursday":
		return time.Thursday, true
	case "friday":
		return time.Friday, true
	case "saturday":
		return time.Saturday, true
	default:
		return 0, false
	}
}

func parseClock(value string) (int, error) {
	if len(value) != 5 || value[2] != ':' {
		return 0, fmt.Errorf("expected HH:MM, got %q", value)
	}
	for _, index := range []int{0, 1, 3, 4} {
		if value[index] < '0' || value[index] > '9' {
			return 0, fmt.Errorf("expected HH:MM, got %q", value)
		}
	}
	hours, err := strconv.Atoi(value[:2])
	if err != nil {
		return 0, fmt.Errorf("expected HH:MM, got %q", value)
	}
	minutes, err := strconv.Atoi(value[3:])
	if err != nil || minutes > 59 {
		return 0, fmt.Errorf("expected HH:MM, got %q", value)
	}
	if hours > 24 || (hours == 24 && minutes != 0) {
		return 0, fmt.Errorf("time is outside the day: %q", value)
	}
	return hours*60 + minutes, nil
}
