package calendar

import (
	"sort"
	"time"
)

// GridStep — общий для всех Типов событий шаг сетки начала Слотов.
const GridStep = 30 * time.Minute

// WindowDays — количество московских календарных дат в Окне записи.
const WindowDays = 14

// Interval — полуоткрытый интервал [StartAt, EndAt) конкретных моментов.
type Interval struct {
	StartAt time.Time
	EndAt   time.Time
}

// Slot — свободный Слот, вычисленный для Типа события.
type Slot struct {
	StartAt time.Time
	EndAt   time.Time
}

// Clock — источник текущего момента; production использует системные часы.
type Clock interface {
	Now() time.Time
}

// SystemClock возвращает системное время.
type SystemClock struct{}

// Now реализует Clock.
func (SystemClock) Now() time.Time {
	return time.Now()
}

// Schedule вычисляет Слоты по Доступности в часовом поясе приложения.
type Schedule struct {
	availability Availability
	location     *time.Location
}

// NewSchedule создаёт расписание с указанной Доступностью в Europe/Moscow.
func NewSchedule(availability Availability) *Schedule {
	location, err := time.LoadLocation(TimeZone)
	if err != nil {
		// Зона встроена через time/tzdata, поэтому ошибка означает повреждение
		// сборки; фиксированное смещение не используется намеренно.
		panic("calendar: load " + TimeZone + ": " + err.Error())
	}
	return &Schedule{availability: availability, location: location}
}

// Location возвращает часовой пояс календарных вычислений.
func (s *Schedule) Location() *time.Location {
	return s.location
}

// Window возвращает границы Окна записи для момента now в UTC:
// местные 00:00 текущей даты включительно и 00:00 через 14 дат исключительно.
func (s *Schedule) Window(now time.Time) (time.Time, time.Time) {
	local := now.In(s.location)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.location)
	end := start.AddDate(0, 0, WindowDays)
	return start.UTC(), end.UTC()
}

// Dates возвращает 14 московских календарных дат Окна записи.
func (s *Schedule) Dates(now time.Time) []time.Time {
	local := now.In(s.location)
	first := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.location)
	dates := make([]time.Time, 0, WindowDays)
	for offset := 0; offset < WindowDays; offset++ {
		dates = append(dates, first.AddDate(0, 0, offset))
	}
	return dates
}

// Slots вычисляет свободные Слоты Типа события за всё Окно записи.
// duration — длительность Типа события; busy — существующие Бронирования.
func (s *Schedule) Slots(now time.Time, duration time.Duration, busy []Interval) []Slot {
	slots := make([]Slot, 0)
	if duration <= 0 {
		return slots
	}

	now = now.UTC()
	windowStart, windowEnd := s.Window(now)
	localWindowStart := windowStart.In(s.location)

	for offset := 0; offset < WindowDays; offset++ {
		day := localWindowStart.AddDate(0, 0, offset)
		interval, ok := s.availability.IntervalFor(day.Weekday())
		if !ok {
			continue
		}

		dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, s.location)
		availabilityStart := dayStart.Add(time.Duration(interval.Start) * time.Minute)
		availabilityEnd := dayStart.Add(time.Duration(interval.End) * time.Minute)

		for start := availabilityStart; !start.Add(duration).After(availabilityEnd); start = start.Add(GridStep) {
			end := start.Add(duration)
			if !start.After(now) {
				continue
			}
			if start.Before(windowStart) || end.After(windowEnd) {
				continue
			}
			if overlapsAny(start, end, busy) {
				continue
			}
			slots = append(slots, Slot{StartAt: start.UTC(), EndAt: end.UTC()})
		}
	}

	sort.SliceStable(slots, func(i, j int) bool {
		return slots[i].StartAt.Before(slots[j].StartAt)
	})
	return slots
}

// SlotAvailable проверяет, что [startAt, endAt) можно предложить как Слот:
// начало строго в будущем, интервал целиком внутри Доступности и Окна записи,
// а начало совпадает с общей 30-минутной сеткой от начала дневной Доступности.
// Пересечения с существующими Бронированиями проверяет PostgreSQL.
func (s *Schedule) SlotAvailable(now, startAt, endAt time.Time) bool {
	if !startAt.Before(endAt) || !startAt.After(now) {
		return false
	}

	start := startAt.UTC()
	end := endAt.UTC()
	windowStart, windowEnd := s.Window(now)
	if start.Before(windowStart) || end.After(windowEnd) {
		return false
	}

	localStart := start.In(s.location)
	dayStart := time.Date(localStart.Year(), localStart.Month(), localStart.Day(), 0, 0, 0, 0, s.location)
	interval, ok := s.availability.IntervalFor(localStart.Weekday())
	if !ok {
		return false
	}

	availabilityStart := dayStart.Add(time.Duration(interval.Start) * time.Minute)
	availabilityEnd := dayStart.Add(time.Duration(interval.End) * time.Minute)
	if start.Before(availabilityStart) || end.After(availabilityEnd) {
		return false
	}

	offset := start.Sub(availabilityStart)
	return offset >= 0 && offset%GridStep == 0
}

func overlapsAny(start, end time.Time, busy []Interval) bool {
	for _, interval := range busy {
		if start.Before(interval.EndAt) && interval.StartAt.Before(end) {
			return true
		}
	}
	return false
}
