package calendar

import (
	"testing"
	"time"
)

func mustRFC3339(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse %q: %v", value, err)
	}
	return parsed
}

func moscowTime(t *testing.T, year int, month time.Month, day, hour, minute int) time.Time {
	t.Helper()
	location, err := time.LoadLocation(TimeZone)
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	return time.Date(year, month, day, hour, minute, 0, 0, location)
}

func TestWindowCoversFourteenMoscowDates(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T06:00:00Z")

	start, end := schedule.Window(now)
	if got, want := start.Format(time.RFC3339), "2026-06-14T21:00:00Z"; got != want {
		t.Fatalf("window start = %s, want %s", got, want)
	}
	if got, want := end.Format(time.RFC3339), "2026-06-28T21:00:00Z"; got != want {
		t.Fatalf("window end = %s, want %s", got, want)
	}
	if got := end.Sub(start); got != WindowDays*24*time.Hour {
		t.Fatalf("window duration = %s, want %s", got, WindowDays*24*time.Hour)
	}

	dates := schedule.Dates(now)
	if len(dates) != WindowDays {
		t.Fatalf("len(dates) = %d, want %d", len(dates), WindowDays)
	}
	if got, want := dates[0].Format("2006-01-02"), "2026-06-15"; got != want {
		t.Fatalf("first date = %s, want %s", got, want)
	}
	if got, want := dates[13].Format("2006-01-02"), "2026-06-28"; got != want {
		t.Fatalf("last date = %s, want %s", got, want)
	}
}

func TestWindowShiftsAtMoscowMidnight(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())

	beforeMidnight := mustRFC3339(t, "2026-06-15T20:59:59Z") // 23:59:59 MSK
	start, _ := schedule.Window(beforeMidnight)
	if got, want := start.Format(time.RFC3339), "2026-06-14T21:00:00Z"; got != want {
		t.Fatalf("window start before midnight = %s, want %s", got, want)
	}
	if got := schedule.Dates(beforeMidnight)[0].Format("2006-01-02"); got != "2026-06-15" {
		t.Fatalf("first date before midnight = %s, want 2026-06-15", got)
	}

	atMidnight := mustRFC3339(t, "2026-06-15T21:00:00Z") // 00:00 MSK next day
	start, end := schedule.Window(atMidnight)
	if got, want := start.Format(time.RFC3339), "2026-06-15T21:00:00Z"; got != want {
		t.Fatalf("window start at midnight = %s, want %s", got, want)
	}
	if got, want := end.Format(time.RFC3339), "2026-06-29T21:00:00Z"; got != want {
		t.Fatalf("window end at midnight = %s, want %s", got, want)
	}
	if got := schedule.Dates(atMidnight)[0].Format("2006-01-02"); got != "2026-06-16" {
		t.Fatalf("first date at midnight = %s, want 2026-06-16", got)
	}
}

func TestSlotsExcludeCurrentMomentAndPast(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	duration := 30 * time.Minute

	atStart := mustRFC3339(t, "2026-06-15T06:00:00Z") // 09:00 MSK
	slots := schedule.Slots(atStart, duration, nil)
	if got, want := slots[0].StartAt.Format(time.RFC3339), "2026-06-15T06:30:00Z"; got != want {
		t.Fatalf("first slot when startAt == now = %s, want %s", got, want)
	}
	for _, slot := range slots {
		if !slot.StartAt.After(atStart) {
			t.Fatalf("slot at %s is not after now %s", slot.StartAt, atStart)
		}
	}

	justBefore := mustRFC3339(t, "2026-06-15T05:59:59Z")
	slots = schedule.Slots(justBefore, duration, nil)
	if got, want := slots[0].StartAt.Format(time.RFC3339), "2026-06-15T06:00:00Z"; got != want {
		t.Fatalf("first slot one second before start = %s, want %s", got, want)
	}

	duringDay := mustRFC3339(t, "2026-06-15T12:15:00Z") // 15:15 MSK
	slots = schedule.Slots(duringDay, duration, nil)
	if got, want := slots[0].StartAt.Format(time.RFC3339), "2026-06-15T12:30:00Z"; got != want {
		t.Fatalf("first slot after 15:15 MSK = %s, want %s", got, want)
	}
	for _, slot := range slots {
		if !slot.StartAt.After(duringDay) {
			t.Fatalf("slot %s starts before or at now %s", slot.StartAt, duringDay)
		}
	}
}

func TestSlotsRespectWeekdaysHoursAndWindow(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T06:00:00Z") // Monday 09:00 MSK
	slots := schedule.Slots(now, 30*time.Minute, nil)

	if len(slots) != 179 {
		t.Fatalf("len(slots) = %d, want 179", len(slots))
	}

	location := schedule.Location()
	for _, slot := range slots {
		local := slot.StartAt.In(location)
		localEnd := slot.EndAt.In(location)
		if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
			t.Fatalf("weekend slot returned: %s", slot.StartAt)
		}
		if local.Hour() < 9 || local.Hour() >= 18 {
			t.Fatalf("slot outside availability hours: %s", slot.StartAt)
		}
		if localEnd.Sub(local) != 30*time.Minute {
			t.Fatalf("slot duration = %s, want 30m", localEnd.Sub(local))
		}
		date := local.Format("2006-01-02")
		if date < "2026-06-15" || date > "2026-06-28" {
			t.Fatalf("slot outside booking window: %s", date)
		}
		if local.Minute() != 0 && local.Minute() != 30 {
			t.Fatalf("slot start is off the 30-minute grid: %s", slot.StartAt)
		}
		if local.Second() != 0 || local.Nanosecond() != 0 {
			t.Fatalf("slot start has sub-minute precision: %s", slot.StartAt)
		}
	}

	last := slots[len(slots)-1]
	if got, want := last.StartAt.Format(time.RFC3339), "2026-06-26T14:30:00Z"; got != want {
		t.Fatalf("last slot = %s, want %s", got, want)
	}
	if got, want := last.EndAt.Format(time.RFC3339), "2026-06-26T15:00:00Z"; got != want {
		t.Fatalf("last slot end = %s, want %s", got, want)
	}
}

func TestSlotsSkipWeekendStart(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	fridayEvening := mustRFC3339(t, "2026-06-19T15:00:00Z") // Friday 18:00 MSK
	slots := schedule.Slots(fridayEvening, 30*time.Minute, nil)

	first := slots[0].StartAt.In(schedule.Location())
	if got, want := first.Format("2006-01-02 15:04"), "2026-06-22 09:00"; got != want {
		t.Fatalf("first slot after Friday evening = %s, want %s", got, want)
	}
	if got, want := slots[0].StartAt.Format(time.RFC3339), "2026-06-22T06:00:00Z"; got != want {
		t.Fatalf("first slot UTC = %s, want %s", got, want)
	}
}

func TestSlotsMustFitInsideAvailability(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T05:00:00Z") // Monday 08:00 MSK

	tests := []struct {
		name         string
		duration     time.Duration
		perDayCount  int
		lastStartMSK string
		lastEndMSK   string
		firstSlotUTC string
		firstSlotMSK string
		lastStartUTC string
	}{
		{
			name:         "five minutes",
			duration:     5 * time.Minute,
			perDayCount:  18,
			firstSlotMSK: "09:00",
			lastStartMSK: "17:30",
			lastEndMSK:   "17:35",
			firstSlotUTC: "2026-06-15T06:00:00Z",
			lastStartUTC: "2026-06-15T14:30:00Z",
		},
		{
			name:         "thirty minutes",
			duration:     30 * time.Minute,
			perDayCount:  18,
			firstSlotMSK: "09:00",
			lastStartMSK: "17:30",
			lastEndMSK:   "18:00",
			firstSlotUTC: "2026-06-15T06:00:00Z",
			lastStartUTC: "2026-06-15T14:30:00Z",
		},
		{
			name:         "sixty minutes",
			duration:     60 * time.Minute,
			perDayCount:  17,
			firstSlotMSK: "09:00",
			lastStartMSK: "17:00",
			lastEndMSK:   "18:00",
			firstSlotUTC: "2026-06-15T06:00:00Z",
			lastStartUTC: "2026-06-15T14:00:00Z",
		},
		{
			name:         "eight hours",
			duration:     480 * time.Minute,
			perDayCount:  3,
			firstSlotMSK: "09:00",
			lastStartMSK: "10:00",
			lastEndMSK:   "18:00",
			firstSlotUTC: "2026-06-15T06:00:00Z",
			lastStartUTC: "2026-06-15T07:00:00Z",
		},
	}

	moscow := schedule.Location()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			slots := schedule.Slots(now, tt.duration, nil)
			if len(slots) != tt.perDayCount*10 {
				t.Fatalf("len(slots) = %d, want %d", len(slots), tt.perDayCount*10)
			}
			if got := slots[0].StartAt.Format(time.RFC3339); got != tt.firstSlotUTC {
				t.Fatalf("first slot UTC = %s, want %s", got, tt.firstSlotUTC)
			}
			if got := slots[0].StartAt.In(moscow).Format("15:04"); got != tt.firstSlotMSK {
				t.Fatalf("first slot MSK = %s, want %s", got, tt.firstSlotMSK)
			}

			last := slots[len(slots)-1]
			if got := last.StartAt.In(moscow).Format("15:04"); got != tt.lastStartMSK {
				t.Fatalf("last slot start MSK = %s, want %s", got, tt.lastStartMSK)
			}
			if got := last.EndAt.In(moscow).Format("15:04"); got != tt.lastEndMSK {
				t.Fatalf("last slot end MSK = %s, want %s", got, tt.lastEndMSK)
			}
		})
	}

	tooLong := schedule.Slots(now, 9*time.Hour+30*time.Minute, nil)
	if len(tooLong) != 0 {
		t.Fatalf("slots for duration longer than availability = %d, want 0", len(tooLong))
	}
}

func TestSlotsAvoidBusyIntervalsAndAllowAdjacency(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T05:00:00Z") // Monday 08:00 MSK
	busy := []Interval{{
		StartAt: moscowTime(t, 2026, time.June, 15, 10, 0),
		EndAt:   moscowTime(t, 2026, time.June, 15, 11, 0),
	}}

	thirty := schedule.Slots(now, 30*time.Minute, busy)
	mondayThirty := slotStartsMSK(thirty, schedule.Location(), "2026-06-15")
	assertContains(t, mondayThirty, "09:00")
	assertContains(t, mondayThirty, "09:30")
	assertContains(t, mondayThirty, "11:00")
	assertNotContains(t, mondayThirty, "10:00")
	assertNotContains(t, mondayThirty, "10:30")

	sixty := schedule.Slots(now, 60*time.Minute, busy)
	mondaySixty := slotStartsMSK(sixty, schedule.Location(), "2026-06-15")
	assertContains(t, mondaySixty, "09:00")
	assertNotContains(t, mondaySixty, "09:30")
	assertNotContains(t, mondaySixty, "10:00")
	assertNotContains(t, mondaySixty, "10:30")
	assertContains(t, mondaySixty, "11:00")

	// Другое Бронирование влияет на все Типы событий одинаково.
	afternoonBusy := append(busy, Interval{
		StartAt: moscowTime(t, 2026, time.June, 15, 15, 0),
		EndAt:   moscowTime(t, 2026, time.June, 15, 16, 0),
	})
	twoHours := schedule.Slots(now, 120*time.Minute, afternoonBusy)
	mondayTwoHours := slotStartsMSK(twoHours, schedule.Location(), "2026-06-15")
	assertContains(t, mondayTwoHours, "13:00")
	assertNotContains(t, mondayTwoHours, "13:30")
	assertNotContains(t, mondayTwoHours, "14:00")
	assertNotContains(t, mondayTwoHours, "14:30")
	assertNotContains(t, mondayTwoHours, "15:00")
	assertNotContains(t, mondayTwoHours, "15:30")
	assertContains(t, mondayTwoHours, "16:00")
}

func TestSlotsAvoidBusyIntervalsOnDifferentDays(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T06:00:00Z")
	busy := []Interval{
		{
			StartAt: moscowTime(t, 2026, time.June, 15, 9, 0),
			EndAt:   moscowTime(t, 2026, time.June, 15, 11, 0),
		},
		{
			StartAt: moscowTime(t, 2026, time.June, 16, 9, 0),
			EndAt:   moscowTime(t, 2026, time.June, 16, 11, 0),
		},
	}

	slots := schedule.Slots(now, 30*time.Minute, busy)
	monday := slotStartsMSK(slots, schedule.Location(), "2026-06-15")
	tuesday := slotStartsMSK(slots, schedule.Location(), "2026-06-16")
	wednesday := slotStartsMSK(slots, schedule.Location(), "2026-06-17")

	assertNotContains(t, monday, "10:30")
	assertContains(t, monday, "11:00")
	assertNotContains(t, tuesday, "10:30")
	assertContains(t, tuesday, "11:00")
	assertContains(t, wednesday, "09:00")
}

func TestSlotsAreRepresentedInUTC(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T06:00:00Z")
	slots := schedule.Slots(now, 30*time.Minute, nil)
	if len(slots) == 0 {
		t.Fatal("no slots returned")
	}

	first := slots[0]
	if first.StartAt.Location() != time.UTC || first.EndAt.Location() != time.UTC {
		t.Fatalf("slot locations = %s and %s, want UTC", first.StartAt.Location(), first.EndAt.Location())
	}
	if got, want := first.StartAt.Format(time.RFC3339), "2026-06-15T06:30:00Z"; got != want {
		t.Fatalf("first startAt = %s, want %s", got, want)
	}
	if got, want := first.EndAt.Format(time.RFC3339), "2026-06-15T07:00:00Z"; got != want {
		t.Fatalf("first endAt = %s, want %s", got, want)
	}

	// Границы окна тоже возвращаются в UTC, хотя строятся в Europe/Moscow.
	start, end := schedule.Window(now)
	if start.Location() != time.UTC || end.Location() != time.UTC {
		t.Fatalf("window locations = %s and %s, want UTC", start.Location(), end.Location())
	}
}

func slotStartsMSK(slots []Slot, location *time.Location, date string) []string {
	values := make([]string, 0, len(slots))
	for _, slot := range slots {
		local := slot.StartAt.In(location)
		if local.Format("2006-01-02") == date {
			values = append(values, local.Format("15:04"))
		}
	}
	return values
}

func assertContains(t *testing.T, values []string, want string) {
	t.Helper()
	for _, value := range values {
		if value == want {
			return
		}
	}
	t.Fatalf("%v does not contain %s", values, want)
}

func assertNotContains(t *testing.T, values []string, unwanted string) {
	t.Helper()
	for _, value := range values {
		if value == unwanted {
			t.Fatalf("%v unexpectedly contains %s", values, unwanted)
		}
	}
}

func TestSlotAvailableRechecksGridAvailabilityAndWindow(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T06:00:00Z")
	duration := 30 * time.Minute

	tests := []struct {
		name    string
		startAt string
		dur     time.Duration
		want    bool
	}{
		{name: "grid slot", startAt: "2026-06-15T06:30:00Z", dur: duration, want: true},
		{name: "last fitting slot", startAt: "2026-06-15T14:30:00Z", dur: duration, want: true},
		{name: "start equals now", startAt: "2026-06-15T06:00:00Z", dur: duration},
		{name: "past start", startAt: "2026-06-15T05:30:00Z", dur: duration},
		{name: "off grid", startAt: "2026-06-15T06:35:00Z", dur: duration},
		{name: "off grid seconds", startAt: "2026-06-15T06:30:30Z", dur: duration},
		{name: "before availability", startAt: "2026-06-15T05:30:00Z", dur: duration},
		{name: "outside availability", startAt: "2026-06-15T15:30:00Z", dur: duration},
		{name: "ends after availability", startAt: "2026-06-15T14:30:00Z", dur: 60 * time.Minute},
		{name: "weekend", startAt: "2026-06-20T06:30:00Z", dur: duration},
		{name: "outside window", startAt: "2026-06-29T06:30:00Z", dur: duration},
		{name: "empty interval", startAt: "2026-06-15T06:30:00Z", dur: 0},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			startAt := mustRFC3339(t, tt.startAt)
			endAt := startAt.Add(tt.dur)
			if got := schedule.SlotAvailable(now, startAt, endAt); got != tt.want {
				t.Fatalf("SlotAvailable(%s, %s) = %v, want %v", startAt, endAt, got, tt.want)
			}
		})
	}
}

func TestSlotAvailableAcceptsEveryComputedSlot(t *testing.T) {
	t.Parallel()

	schedule := NewSchedule(DefaultAvailability())
	now := mustRFC3339(t, "2026-06-15T06:00:00Z")
	duration := 45 * time.Minute

	for _, slot := range schedule.Slots(now, duration, nil) {
		if !schedule.SlotAvailable(now, slot.StartAt, slot.EndAt) {
			t.Fatalf("computed slot %s–%s is rejected by SlotAvailable", slot.StartAt, slot.EndAt)
		}
	}
}
