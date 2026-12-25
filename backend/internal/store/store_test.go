package store_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/config"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi/gen"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/store"
)

func nineToSix() config.WorkingHours {
	return config.WorkingHours{Start: 9 * time.Hour, End: 18 * time.Hour}
}

func validInput() gen.AppointmentTypeInput {
	return gen.AppointmentTypeInput{
		Name:            "Intro call",
		Description:     "A short introduction call",
		DurationMinutes: 30,
	}
}

func TestCreateAppointmentTypePersistsType(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(nineToSix())

	created, err := s.CreateAppointmentType(ctx, validInput())
	if err != nil {
		t.Fatalf("CreateAppointmentType returned error: %v", err)
	}

	if created.Id == "" {
		t.Fatal("expected a non-empty id")
	}
	if strings.Contains(created.Id, "/") {
		t.Fatalf("id must not contain '/', got %q", created.Id)
	}
	if created.Name != "Intro call" || created.Description != "A short introduction call" {
		t.Errorf("unexpected stored fields: %+v", created)
	}
	if created.DurationMinutes != 30 {
		t.Errorf("expected duration 30, got %d", created.DurationMinutes)
	}

	types, err := s.ListAppointmentTypes(ctx)
	if err != nil {
		t.Fatalf("ListAppointmentTypes returned error: %v", err)
	}
	if len(types) != 1 || types[0] != created {
		t.Fatalf("expected persisted type %+v, got %+v", created, types)
	}
}

func TestListAppointmentTypesStartsEmpty(t *testing.T) {
	types, err := store.NewMemoryStore(nineToSix()).ListAppointmentTypes(context.Background())
	if err != nil {
		t.Fatalf("ListAppointmentTypes returned error: %v", err)
	}
	if len(types) != 0 {
		t.Fatalf("expected an empty list, got %+v", types)
	}
}

func TestCreateAppointmentTypeAssignsUniqueIDs(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(nineToSix())

	first, err := s.CreateAppointmentType(ctx, validInput())
	if err != nil {
		t.Fatalf("first create failed: %v", err)
	}
	second, err := s.CreateAppointmentType(ctx, validInput())
	if err != nil {
		t.Fatalf("second create failed: %v", err)
	}

	if first.Id == second.Id {
		t.Fatalf("expected unique ids, got %q twice", first.Id)
	}
	for _, id := range []string{first.Id, second.Id} {
		if strings.Contains(id, "/") {
			t.Fatalf("id must not contain '/', got %q", id)
		}
	}
}

func TestCreateAppointmentTypeAllowsDuplicateNamesAndManyTypes(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(nineToSix())

	for i := 0; i < 50; i++ {
		if _, err := s.CreateAppointmentType(ctx, validInput()); err != nil {
			t.Fatalf("create %d failed: %v", i, err)
		}
	}

	types, err := s.ListAppointmentTypes(ctx)
	if err != nil {
		t.Fatalf("ListAppointmentTypes returned error: %v", err)
	}
	if len(types) != 50 {
		t.Fatalf("expected 50 types, got %d", len(types))
	}
}

func TestCreateAppointmentTypeValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*gen.AppointmentTypeInput)
	}{
		{name: "empty name", mutate: func(in *gen.AppointmentTypeInput) { in.Name = "" }},
		{name: "whitespace name", mutate: func(in *gen.AppointmentTypeInput) { in.Name = "   " }},
		{name: "name too long", mutate: func(in *gen.AppointmentTypeInput) { in.Name = strings.Repeat("a", 101) }},
		{name: "empty description", mutate: func(in *gen.AppointmentTypeInput) { in.Description = "" }},
		{name: "whitespace description", mutate: func(in *gen.AppointmentTypeInput) { in.Description = " \t " }},
		{name: "description too long", mutate: func(in *gen.AppointmentTypeInput) {
			in.Description = strings.Repeat("a", 501)
		}},
		{name: "zero duration", mutate: func(in *gen.AppointmentTypeInput) { in.DurationMinutes = 0 }},
		{name: "negative duration", mutate: func(in *gen.AppointmentTypeInput) { in.DurationMinutes = -15 }},
		{name: "duration equal to working day", mutate: func(in *gen.AppointmentTypeInput) {
			in.DurationMinutes = 9 * 60
		}},
		{name: "duration longer than working day", mutate: func(in *gen.AppointmentTypeInput) {
			in.DurationMinutes = 10 * 60
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := validInput()
			tc.mutate(&input)
			s := store.NewMemoryStore(nineToSix())

			_, err := s.CreateAppointmentType(context.Background(), input)
			if err == nil {
				t.Fatal("expected a validation error, got nil")
			}
			var validationErr *store.ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected *store.ValidationError, got %T: %v", err, err)
			}
			if validationErr.Message == "" {
				t.Fatal("expected a non-empty error message")
			}
			types, listErr := s.ListAppointmentTypes(context.Background())
			if listErr != nil {
				t.Fatalf("ListAppointmentTypes returned error: %v", listErr)
			}
			if len(types) != 0 {
				t.Fatalf("expected invalid input not to be stored, got %+v", types)
			}
		})
	}
}

func TestCreateAppointmentTypeAcceptsLimits(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(nineToSix())

	cases := []struct {
		name  string
		input gen.AppointmentTypeInput
	}{
		{
			name: "minimum duration",
			input: gen.AppointmentTypeInput{
				Name:            "Quick chat",
				Description:     "One minute call",
				DurationMinutes: 1,
			},
		},
		{
			name: "maximum name, description and duration",
			input: gen.AppointmentTypeInput{
				Name:            strings.Repeat("я", 100),
				Description:     strings.Repeat("я", 500),
				DurationMinutes: 539,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.CreateAppointmentType(ctx, tc.input); err != nil {
				t.Fatalf("expected boundary values to be accepted, got %v", err)
			}
		})
	}
}

func TestCreateAppointmentTypeUsesConfiguredWorkingHours(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(config.WorkingHours{
		Start: 10 * time.Hour,
		End:   12 * time.Hour,
	})

	input := validInput()
	input.DurationMinutes = 120
	if _, err := s.CreateAppointmentType(ctx, input); err == nil {
		t.Fatal("expected duration equal to the configured working day to be rejected")
	}
	input.DurationMinutes = 119
	if _, err := s.CreateAppointmentType(ctx, input); err != nil {
		t.Fatalf("expected duration shorter than the working day to be accepted, got %v", err)
	}
}

func TestListAppointmentTypesReturnsCopy(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(nineToSix())
	created, err := s.CreateAppointmentType(ctx, validInput())
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	types, err := s.ListAppointmentTypes(ctx)
	if err != nil {
		t.Fatalf("ListAppointmentTypes returned error: %v", err)
	}
	types[0].Name = "mutated"

	again, err := s.ListAppointmentTypes(ctx)
	if err != nil {
		t.Fatalf("ListAppointmentTypes returned error: %v", err)
	}
	if again[0].Name != created.Name {
		t.Fatalf("expected store to be isolated from caller mutation, got %q", again[0].Name)
	}
}

func TestConcurrentCreateAndList(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore(nineToSix())

	const writers = 20
	const perWriter = 10
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				input := validInput()
				input.Name = fmt.Sprintf("Type %d-%d", w, i)
				if _, err := s.CreateAppointmentType(ctx, input); err != nil {
					t.Errorf("create failed: %v", err)
				}
			}
		}(w)
	}
	for r := 0; r < 10; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := s.ListAppointmentTypes(ctx); err != nil {
					t.Errorf("list failed: %v", err)
				}
			}
		}()
	}
	wg.Wait()

	types, err := s.ListAppointmentTypes(ctx)
	if err != nil {
		t.Fatalf("ListAppointmentTypes returned error: %v", err)
	}
	if len(types) != writers*perWriter {
		t.Fatalf("expected %d types, got %d", writers*perWriter, len(types))
	}
}
