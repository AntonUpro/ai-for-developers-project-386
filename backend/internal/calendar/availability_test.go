package calendar

import (
	"testing"
	"time"
)

func TestDefaultAvailability(t *testing.T) {
	t.Parallel()

	availability := DefaultAvailability()
	for _, day := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday} {
		interval, ok := availability.IntervalFor(day)
		if !ok {
			t.Fatalf("%s is not available", day)
		}
		if interval.Start != 9*60 || interval.End != 18*60 {
			t.Fatalf("%s interval = %#v, want 09:00-18:00", day, interval)
		}
	}
	for _, day := range []time.Weekday{time.Saturday, time.Sunday} {
		if _, ok := availability.IntervalFor(day); ok {
			t.Fatalf("%s must be a day off", day)
		}
	}
}

func TestLoadAvailabilityEmptyUsesDefault(t *testing.T) {
	t.Parallel()

	availability, err := LoadAvailability("   ")
	if err != nil {
		t.Fatalf("LoadAvailability() error = %v", err)
	}
	interval, ok := availability.IntervalFor(time.Monday)
	if !ok || interval.Start != 9*60 || interval.End != 18*60 {
		t.Fatalf("monday interval = %#v (ok=%v), want 09:00-18:00", interval, ok)
	}
}

func TestParseAvailabilityValid(t *testing.T) {
	t.Parallel()

	availability, err := ParseAvailability([]byte(`{
		"monday": {"start": "10:00", "end": "12:30"},
		"sunday": {"start": "00:00", "end": "24:00"},
		"saturday": {"start": "09:15", "end": "10:00"}
	}`))
	if err != nil {
		t.Fatalf("ParseAvailability() error = %v", err)
	}

	monday, ok := availability.IntervalFor(time.Monday)
	if !ok || monday.Start != 10*60 || monday.End != 12*60+30 {
		t.Fatalf("monday interval = %#v (ok=%v)", monday, ok)
	}
	sunday, ok := availability.IntervalFor(time.Sunday)
	if !ok || sunday.Start != 0 || sunday.End != 24*60 {
		t.Fatalf("sunday interval = %#v (ok=%v)", sunday, ok)
	}
	saturday, ok := availability.IntervalFor(time.Saturday)
	if !ok || saturday.Start != 9*60+15 || saturday.End != 10*60 {
		t.Fatalf("saturday interval = %#v (ok=%v)", saturday, ok)
	}
	if _, ok := availability.IntervalFor(time.Tuesday); ok {
		t.Fatal("tuesday must be a day off")
	}
}

func TestParseAvailabilityInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
	}{
		{name: "malformed JSON", raw: `{"monday":`},
		{name: "array instead of object", raw: `[]`},
		{name: "null", raw: `null`},
		{name: "unknown weekday", raw: `{"funday": {"start": "09:00", "end": "18:00"}}`},
		{name: "uppercase weekday", raw: `{"Monday": {"start": "09:00", "end": "18:00"}}`},
		{name: "unknown field", raw: `{"monday": {"start": "09:00", "end": "18:00", "break": "12:00"}}`},
		{name: "multiple intervals", raw: `{"monday": [{"start": "09:00", "end": "12:00"}, {"start": "13:00", "end": "18:00"}]}`},
		{name: "missing start", raw: `{"monday": {"end": "18:00"}}`},
		{name: "missing end", raw: `{"monday": {"start": "09:00"}}`},
		{name: "short hour", raw: `{"monday": {"start": "9:00", "end": "18:00"}}`},
		{name: "out of range minutes", raw: `{"monday": {"start": "09:60", "end": "18:00"}}`},
		{name: "out of range hour", raw: `{"monday": {"start": "09:00", "end": "25:00"}}`},
		{name: "equal start and end", raw: `{"monday": {"start": "09:00", "end": "09:00"}}`},
		{name: "end before start", raw: `{"monday": {"start": "18:00", "end": "09:00"}}`},
		{name: "overnight interval", raw: `{"monday": {"start": "22:00", "end": "02:00"}}`},
		{name: "trailing data", raw: `{"monday": {"start": "09:00", "end": "18:00"}} {}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseAvailability([]byte(tt.raw)); err == nil {
				t.Fatalf("ParseAvailability(%s) error = nil, want error", tt.raw)
			}
		})
	}
}
