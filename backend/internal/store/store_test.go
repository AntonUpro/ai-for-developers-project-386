package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/testdb"
)

func TestEventTypesConstraints(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	ctx := context.Background()

	tests := []struct {
		name        string
		id          string
		eventName   string
		description any
		duration    int32
		wantError   string
	}{
		{name: "valid", id: "consultation-30", eventName: "Консультация", description: "Описание", duration: 30},
		{name: "valid minimal", id: "min-5", eventName: "Минимум", description: nil, duration: 5},
		{name: "valid max duration", id: "max-480", eventName: "Максимум", description: nil, duration: 480},
		{name: "invalid id uppercase", id: "Consultation", eventName: "Name", duration: 30, wantError: "event_types_id_format"},
		{name: "invalid id double hyphen", id: "a--b", eventName: "Name", duration: 30, wantError: "event_types_id_format"},
		{name: "invalid id trailing hyphen", id: "a-", eventName: "Name", duration: 30, wantError: "event_types_id_format"},
		{name: "invalid id too long", id: strings.Repeat("a", 65), eventName: "Name", duration: 30, wantError: "event_types_id_length"},
		{name: "invalid empty name", id: "empty-name", eventName: "", duration: 30, wantError: "event_types_name_length"},
		{name: "invalid untrimmed name", id: "untrimmed-name", eventName: " Name", duration: 30, wantError: "event_types_name_normalized"},
		{name: "invalid long name", id: "long-name", eventName: strings.Repeat("я", 101), duration: 30, wantError: "event_types_name_length"},
		{name: "invalid empty description", id: "empty-description", eventName: "Name", description: "", duration: 30, wantError: "event_types_description_length"},
		{name: "invalid untrimmed description", id: "untrimmed-description", eventName: "Name", description: " Описание", duration: 30, wantError: "event_types_description_normalized"},
		{name: "invalid long description", id: "long-description", eventName: "Name", description: strings.Repeat("я", 1001), duration: 30, wantError: "event_types_description_length"},
		{name: "invalid duration below range", id: "duration-low", eventName: "Name", duration: 0, wantError: "event_types_duration_range"},
		{name: "invalid duration above range", id: "duration-high", eventName: "Name", duration: 481, wantError: "event_types_duration_range"},
		{name: "invalid duration step", id: "duration-step", eventName: "Name", duration: 6, wantError: "event_types_duration_step"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `
				INSERT INTO event_types (id, name, description, duration_minutes)
				VALUES ($1, $2, $3, $4)
			`, tt.id, tt.eventName, tt.description, tt.duration)

			if tt.wantError == "" {
				if err != nil {
					t.Fatalf("insert valid event type: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("insert succeeded, want constraint error %s", tt.wantError)
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("error = %v, want constraint %s", err, tt.wantError)
			}
		})
	}
}

func TestListEventTypesSortsByNameThenId(t *testing.T) {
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

	items, err := store.New(pool).ListEventTypes(ctx)
	if err != nil {
		t.Fatalf("ListEventTypes() error = %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}

	gotIDs := []string{items[0].ID, items[1].ID, items[2].ID}
	wantIDs := []string{"alpha-30", "beta-15", "zulu-30"}
	for i := range wantIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Fatalf("ids = %v, want %v", gotIDs, wantIDs)
		}
	}
	if !items[0].Description.Valid || items[0].Description.String != "Описание" {
		t.Fatalf("first description = %#v, want Описание", items[0].Description)
	}
	if items[1].Description.Valid {
		t.Fatalf("second description = %#v, want NULL", items[1].Description)
	}
}
