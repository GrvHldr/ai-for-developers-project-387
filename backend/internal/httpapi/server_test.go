package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/config"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi/gen"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/store"
)

func newRouter(s store.Store) http.Handler {
	api := httpapi.NewServer(s)
	router := chi.NewRouter()
	router.Route("/api", func(sub chi.Router) {
		gen.HandlerFromMux(api, sub)
	})
	return router
}

func newTestRouter(t *testing.T, workingHours config.WorkingHours) http.Handler {
	t.Helper()
	return newRouter(store.NewMemoryStore(workingHours))
}

func nineToSix() config.WorkingHours {
	return config.WorkingHours{Start: 9 * time.Hour, End: 18 * time.Hour}
}

func doRequest(t *testing.T, router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	switch v := body.(type) {
	case nil:
	case string:
		payload = []byte(v)
	default:
		var err error
		payload, err = json.Marshal(v)
		if err != nil {
			t.Fatalf("failed to encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func validInput() gen.AppointmentTypeInput {
	return gen.AppointmentTypeInput{
		Name:            "Intro call",
		Description:     "A short introduction call",
		DurationMinutes: 30,
	}
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("failed to decode response body %q: %v", rec.Body.String(), err)
	}
	return out
}

type failingCreateAppointmentTypeStore struct {
	store.Store
	err error
}

func (s failingCreateAppointmentTypeStore) CreateAppointmentType(
	context.Context,
	gen.AppointmentTypeInput,
) (gen.AppointmentType, error) {
	return gen.AppointmentType{}, s.err
}

// TestHealthz checks that the API answers liveness probes.
func TestHealthz(t *testing.T) {
	router := newTestRouter(t, nineToSix())

	rec := doRequest(t, router, http.MethodGet, "/api/healthz", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := decodeJSON[gen.HealthStatus](t, rec)
	if body.Status != "ok" {
		t.Fatalf("expected status %q, got %q", "ok", body.Status)
	}
}

func TestListAppointmentTypesStartsEmpty(t *testing.T) {
	router := newTestRouter(t, nineToSix())

	rec := doRequest(t, router, http.MethodGet, "/api/appointment-types", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("expected empty JSON array, got %q", rec.Body.String())
	}
}

func TestCreateAppointmentTypeReturnsCreatedType(t *testing.T) {
	router := newTestRouter(t, nineToSix())

	rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", validInput())

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}
	created := decodeJSON[gen.AppointmentType](t, rec)
	if created.Id == "" {
		t.Fatal("expected a non-empty id")
	}
	if strings.Contains(created.Id, "/") {
		t.Fatalf("id must not contain '/', got %q", created.Id)
	}
	if created.Name != "Intro call" || created.Description != "A short introduction call" {
		t.Errorf("unexpected fields in created type: %+v", created)
	}
	if created.DurationMinutes != 30 {
		t.Errorf("expected duration 30, got %d", created.DurationMinutes)
	}

	listRec := doRequest(t, router, http.MethodGet, "/api/appointment-types", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, listRec.Code)
	}
	listed := decodeJSON[[]gen.AppointmentType](t, listRec)
	if len(listed) != 1 || listed[0] != created {
		t.Fatalf("expected list to contain %+v, got %+v", created, listed)
	}
}

func TestCreateAppointmentTypeRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name            string
		mutate          func(*gen.AppointmentTypeInput)
		expectedMessage string
	}{
		{
			name:            "empty name",
			mutate:          func(in *gen.AppointmentTypeInput) { in.Name = "" },
			expectedMessage: "name must not be empty",
		},
		{
			name: "name too long",
			mutate: func(in *gen.AppointmentTypeInput) {
				in.Name = strings.Repeat("a", 101)
			},
			expectedMessage: "name must be at most 100 characters",
		},
		{
			name:            "whitespace description",
			mutate:          func(in *gen.AppointmentTypeInput) { in.Description = " \t " },
			expectedMessage: "description must not be empty",
		},
		{
			name: "description too long",
			mutate: func(in *gen.AppointmentTypeInput) {
				in.Description = strings.Repeat("a", 501)
			},
			expectedMessage: "description must be at most 500 characters",
		},
		{
			name:            "zero duration",
			mutate:          func(in *gen.AppointmentTypeInput) { in.DurationMinutes = 0 },
			expectedMessage: "durationMinutes must be at least 1",
		},
		{
			name:            "duration equal to working day",
			mutate:          func(in *gen.AppointmentTypeInput) { in.DurationMinutes = 540 },
			expectedMessage: "durationMinutes must be less than the working day length of 540 minutes",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := newTestRouter(t, nineToSix())
			input := validInput()
			tc.mutate(&input)

			rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", input)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
			}
			body := decodeJSON[gen.ErrorResponse](t, rec)
			if body.Message != tc.expectedMessage {
				t.Errorf("expected message %q, got %q", tc.expectedMessage, body.Message)
			}

			listRec := doRequest(t, router, http.MethodGet, "/api/appointment-types", nil)
			listed := decodeJSON[[]gen.AppointmentType](t, listRec)
			if len(listed) != 0 {
				t.Fatalf("expected invalid input not to be stored, got %+v", listed)
			}
		})
	}
}

func TestCreateAppointmentTypeRejectsMalformedBody(t *testing.T) {
	router := newTestRouter(t, nineToSix())

	rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", "{not json")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
	body := decodeJSON[gen.ErrorResponse](t, rec)
	if body.Message != "invalid request body" {
		t.Errorf("expected message %q, got %q", "invalid request body", body.Message)
	}
}

func TestCreateAppointmentTypeHidesUnexpectedStoreErrors(t *testing.T) {
	const internalDetail = "database connection failed: secret detail"
	router := newRouter(failingCreateAppointmentTypeStore{err: errors.New(internalDetail)})

	rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", validInput())

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusInternalServerError,
			rec.Code,
			rec.Body.String(),
		)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected JSON content type, got %q", ct)
	}
	body := decodeJSON[gen.ErrorResponse](t, rec)
	if body.Message != "internal server error" {
		t.Errorf("expected generic error message, got %q", body.Message)
	}
	if strings.Contains(rec.Body.String(), internalDetail) {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func TestCreateAppointmentTypeAcceptsBoundaryValues(t *testing.T) {
	router := newTestRouter(t, nineToSix())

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
			rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", tc.input)
			if rec.Code != http.StatusCreated {
				t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
			}
			created := decodeJSON[gen.AppointmentType](t, rec)
			if created.DurationMinutes != tc.input.DurationMinutes {
				t.Errorf("expected duration %d, got %d", tc.input.DurationMinutes, created.DurationMinutes)
			}
			if created.Name != tc.input.Name || created.Description != tc.input.Description {
				t.Errorf("unexpected created type: %+v", created)
			}
		})
	}
}

func TestCreateAppointmentTypeAllowsDuplicateNames(t *testing.T) {
	router := newTestRouter(t, nineToSix())

	for i := 0; i < 2; i++ {
		rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", validInput())
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %d: expected status %d, got %d: %s", i, http.StatusCreated, rec.Code, rec.Body.String())
		}
	}

	listRec := doRequest(t, router, http.MethodGet, "/api/appointment-types", nil)
	listed := decodeJSON[[]gen.AppointmentType](t, listRec)
	if len(listed) != 2 {
		t.Fatalf("expected 2 types with duplicate names, got %d", len(listed))
	}
	if listed[0].Id == listed[1].Id {
		t.Fatalf("expected unique ids, got %q twice", listed[0].Id)
	}
}

func createAppointmentType(t *testing.T, router http.Handler, input gen.AppointmentTypeInput) gen.AppointmentType {
	t.Helper()
	rec := doRequest(t, router, http.MethodPost, "/api/appointment-types", input)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create appointment type: expected status %d, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}
	return decodeJSON[gen.AppointmentType](t, rec)
}

func newClockedRouter(t *testing.T, workingHours config.WorkingHours, now func() time.Time) http.Handler {
	t.Helper()
	return newRouter(store.NewMemoryStore(workingHours, store.WithClock(now)))
}

func listSlotsForDate(
	t *testing.T,
	router http.Handler,
	date time.Time,
	appointmentTypeId string,
) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/dates/" + date.Format("2006-01-02") + "/slots?appointmentTypeId=" + appointmentTypeId
	return doRequest(t, router, http.MethodGet, path, nil)
}

func TestListSlotsTilesWorkingDayWithStatuses(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Deep dive",
		Description:     "Fifty minute call",
		DurationMinutes: 50,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	rec := listSlotsForDate(t, router, date, appointmentType.Id)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	slots := decodeJSON[[]gen.Slot](t, rec)
	expectedStartMinutes := []int{
		9 * 60, 9*60 + 50, 10*60 + 40, 11*60 + 30, 12*60 + 20,
		13*60 + 10, 14 * 60, 14*60 + 50, 15*60 + 40, 16*60 + 30,
	}
	if len(slots) != len(expectedStartMinutes) {
		t.Fatalf("expected %d slots, got %d: %s", len(expectedStartMinutes), len(slots), rec.Body.String())
	}

	for i, slot := range slots {
		expectedStart := date.Add(time.Duration(expectedStartMinutes[i]) * time.Minute)
		if !slot.StartsAt.Equal(expectedStart) {
			t.Errorf("slot %d: expected startsAt %s, got %s", i, expectedStart, slot.StartsAt)
		}
		if slot.StartsAt.Location() != time.UTC {
			t.Errorf("slot %d: expected UTC startsAt on the wire, got %s", i, slot.StartsAt)
		}
		if slot.DurationMinutes != 50 {
			t.Errorf("slot %d: expected duration 50, got %d", i, slot.DurationMinutes)
		}
		if slot.AppointmentTypeId != appointmentType.Id {
			t.Errorf("slot %d: expected type id %q, got %q", i, appointmentType.Id, slot.AppointmentTypeId)
		}
		if slot.Status != gen.Free {
			t.Errorf("slot %d: expected status %q, got %q", i, gen.Free, slot.Status)
		}
		expectedID := appointmentType.Id + "/" + expectedStart.UTC().Format(time.RFC3339)
		if slot.Id != expectedID {
			t.Errorf("slot %d: expected id %q, got %q", i, expectedID, slot.Id)
		}
		if i > 0 {
			prev := slots[i-1]
			prevEnd := prev.StartsAt.Add(time.Duration(prev.DurationMinutes) * time.Minute)
			if !prevEnd.Equal(slot.StartsAt) {
				t.Errorf(
					"slot %d: expected back-to-back tiling, previous ends %s, next starts %s",
					i,
					prevEnd,
					slot.StartsAt,
				)
			}
		}
	}

	last := slots[len(slots)-1]
	lastEnd := last.StartsAt.Add(time.Duration(last.DurationMinutes) * time.Minute)
	expectedLastEnd := date.Add(17*time.Hour + 20*time.Minute)
	if !lastEnd.Equal(expectedLastEnd) {
		t.Errorf("expected last slot to end at %s, got %s", expectedLastEnd, lastEnd)
	}
}

func TestListSlotsThirtyMinuteTypeFillsDayUntilWorkEnd(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Intro",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	rec := listSlotsForDate(t, router, date, appointmentType.Id)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	slots := decodeJSON[[]gen.Slot](t, rec)
	if len(slots) != 18 {
		t.Fatalf("expected 18 slots, got %d", len(slots))
	}
	firstStart := date.Add(9 * time.Hour)
	if !slots[0].StartsAt.Equal(firstStart) {
		t.Errorf("expected first slot at %s, got %s", firstStart, slots[0].StartsAt)
	}
	last := slots[len(slots)-1]
	lastEnd := last.StartsAt.Add(30 * time.Minute)
	workEnd := date.Add(18 * time.Hour)
	if !lastEnd.Equal(workEnd) {
		t.Errorf("expected last slot to end at %s, got %s", workEnd, lastEnd)
	}
}

func TestListSlotsOmitsPastDaysAndElapsedSlots(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Call",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})

	yesterday := time.Date(2026, time.December, 20, 0, 0, 0, 0, time.Local)
	pastRec := listSlotsForDate(t, router, yesterday, appointmentType.Id)
	if pastRec.Code != http.StatusOK {
		t.Fatalf("past day: expected status %d, got %d", http.StatusOK, pastRec.Code)
	}
	if slots := decodeJSON[[]gen.Slot](t, pastRec); len(slots) != 0 {
		t.Fatalf("expected no slots for a past day, got %d", len(slots))
	}

	today := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	todayRec := listSlotsForDate(t, router, today, appointmentType.Id)
	if todayRec.Code != http.StatusOK {
		t.Fatalf("today: expected status %d, got %d", http.StatusOK, todayRec.Code)
	}
	todaySlots := decodeJSON[[]gen.Slot](t, todayRec)
	if len(todaySlots) != 15 {
		t.Fatalf("expected 15 remaining slots today, got %d", len(todaySlots))
	}
	firstRemaining := today.Add(10*time.Hour + 30*time.Minute)
	if !todaySlots[0].StartsAt.Equal(firstRemaining) {
		t.Errorf("expected first remaining slot at %s, got %s", firstRemaining, todaySlots[0].StartsAt)
	}
}

func TestListSlotsWindowIsFourteenDaysAndShifts(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Call",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})

	lastWindowDay := time.Date(2027, time.January, 3, 0, 0, 0, 0, time.Local) // today + 13
	firstOutsideDay := lastWindowDay.AddDate(0, 0, 1)

	if rec := listSlotsForDate(t, router, lastWindowDay, appointmentType.Id); rec.Code != http.StatusOK {
		t.Fatalf("last window day: expected status %d, got %d", http.StatusOK, rec.Code)
	} else if slots := decodeJSON[[]gen.Slot](t, rec); len(slots) != 18 {
		t.Fatalf("expected 18 slots on the last window day, got %d", len(slots))
	}
	if rec := listSlotsForDate(t, router, firstOutsideDay, appointmentType.Id); rec.Code != http.StatusOK {
		t.Fatalf("outside day: expected status %d, got %d", http.StatusOK, rec.Code)
	} else if slots := decodeJSON[[]gen.Slot](t, rec); len(slots) != 0 {
		t.Fatalf("expected no slots outside the window, got %d", len(slots))
	}

	// The window shifts with time: the next day opens a new date on the right
	// and drops the previous day on the left.
	now = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.Local)
	previousToday := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	if rec := listSlotsForDate(t, router, previousToday, appointmentType.Id); rec.Code != http.StatusOK {
		t.Fatalf("previous today: expected status %d, got %d", http.StatusOK, rec.Code)
	} else if slots := decodeJSON[[]gen.Slot](t, rec); len(slots) != 0 {
		t.Fatalf("expected the previous day to leave the window after shift, got %d slots", len(slots))
	}
	if rec := listSlotsForDate(t, router, firstOutsideDay, appointmentType.Id); rec.Code != http.StatusOK {
		t.Fatalf("new window day: expected status %d, got %d", http.StatusOK, rec.Code)
	} else if slots := decodeJSON[[]gen.Slot](t, rec); len(slots) != 18 {
		t.Fatalf("expected 18 slots on the newly opened day, got %d", len(slots))
	}
}

func TestListSlotsUnknownAppointmentTypeReturnsEmptyList(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	rec := listSlotsForDate(t, router, date, "missing-type")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if slots := decodeJSON[[]gen.Slot](t, rec); len(slots) != 0 {
		t.Fatalf("expected no slots for an unknown appointment type, got %d", len(slots))
	}
}

func listAvailableDates(
	t *testing.T,
	router http.Handler,
	from, to time.Time,
	appointmentTypeId string,
) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/available-dates?from=" + from.Format("2006-01-02") +
		"&to=" + to.Format("2006-01-02") +
		"&appointmentTypeId=" + appointmentTypeId
	return doRequest(t, router, http.MethodGet, path, nil)
}

func formatLocalDates(dates ...time.Time) []string {
	formatted := make([]string, len(dates))
	for i, date := range dates {
		formatted[i] = date.Format("2006-01-02")
	}
	return formatted
}

func windowDates(start time.Time, count int) []string {
	dates := make([]string, count)
	for i := 0; i < count; i++ {
		dates[i] = start.AddDate(0, 0, i).Format("2006-01-02")
	}
	return dates
}

func assertDatesEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("expected %d dates %v, got %d dates %v", len(want), want, len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected dates %v, got %v", want, got)
		}
	}
}

func TestListAvailableDatesWithoutAppointmentsReturnsFullWindow(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Call",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	from := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	to := time.Date(2027, time.January, 3, 0, 0, 0, 0, time.Local)

	rec := listAvailableDates(t, router, from, to, appointmentType.Id)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	got := decodeJSON[[]string](t, rec)
	assertDatesEqual(t, got, windowDates(from, 14))
}

func TestListAvailableDatesExcludesFullyBookedDays(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Call",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	from := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	to := time.Date(2027, time.January, 3, 0, 0, 0, 0, time.Local)

	// One booking on the 22nd leaves the day available.
	day22 := time.Date(2026, time.December, 22, 0, 0, 0, 0, time.Local)
	slots22 := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, day22, appointmentType.Id))
	firstBooking := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(slots22[0].Id))
	if firstBooking.Code != http.StatusOK {
		t.Fatalf("book on 22nd: expected status %d, got %d: %s", http.StatusOK, firstBooking.Code, firstBooking.Body.String())
	}

	// Book every slot on the 23rd so the day has no free slots left.
	day23 := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)
	slots23 := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, day23, appointmentType.Id))
	if len(slots23) == 0 {
		t.Fatal("expected slots on the 23rd")
	}
	for _, slot := range slots23 {
		rec := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(slot.Id))
		if rec.Code != http.StatusOK {
			t.Fatalf("book %s: expected status %d, got %d: %s", slot.Id, http.StatusOK, rec.Code, rec.Body.String())
		}
	}

	rec := listAvailableDates(t, router, from, to, appointmentType.Id)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	got := decodeJSON[[]string](t, rec)
	expected := windowDates(from, 14)
	expected = append(expected[:2], expected[3:]...) // drop the fully booked 23rd, keep partially booked 22nd
	assertDatesEqual(t, got, expected)
}

func TestListAvailableDatesClampsRangeToWindowAndShifts(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Call",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	windowStart := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	windowEnd := time.Date(2027, time.January, 3, 0, 0, 0, 0, time.Local)

	cases := []struct {
		name string
		from time.Time
		to   time.Time
		want []string
	}{
		{
			name: "wider range clips to the whole window",
			from: time.Date(2026, time.December, 19, 0, 0, 0, 0, time.Local),
			to:   time.Date(2027, time.January, 10, 0, 0, 0, 0, time.Local),
			want: windowDates(windowStart, 14),
		},
		{
			name: "range inside window is returned as is",
			from: time.Date(2026, time.December, 25, 0, 0, 0, 0, time.Local),
			to:   time.Date(2026, time.December, 27, 0, 0, 0, 0, time.Local),
			want: formatLocalDates(
				time.Date(2026, time.December, 25, 0, 0, 0, 0, time.Local),
				time.Date(2026, time.December, 26, 0, 0, 0, 0, time.Local),
				time.Date(2026, time.December, 27, 0, 0, 0, 0, time.Local),
			),
		},
		{
			name: "range ending at window end",
			from: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.Local),
			to:   time.Date(2027, time.January, 10, 0, 0, 0, 0, time.Local),
			want: formatLocalDates(
				time.Date(2027, time.January, 1, 0, 0, 0, 0, time.Local),
				time.Date(2027, time.January, 2, 0, 0, 0, 0, time.Local),
				windowEnd,
			),
		},
		{
			name: "range entirely before window is empty",
			from: time.Date(2026, time.December, 19, 0, 0, 0, 0, time.Local),
			to:   time.Date(2026, time.December, 20, 0, 0, 0, 0, time.Local),
			want: []string{},
		},
		{
			name: "range entirely after window is empty",
			from: time.Date(2027, time.January, 4, 0, 0, 0, 0, time.Local),
			to:   time.Date(2027, time.January, 10, 0, 0, 0, 0, time.Local),
			want: []string{},
		},
		{
			name: "reversed range is empty",
			from: time.Date(2026, time.December, 25, 0, 0, 0, 0, time.Local),
			to:   time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local),
			want: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := listAvailableDates(t, router, tc.from, tc.to, appointmentType.Id)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
			}
			assertDatesEqual(t, decodeJSON[[]string](t, rec), tc.want)
		})
	}

	t.Run("window shifts with time", func(t *testing.T) {
		now = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.Local)
		newStart := time.Date(2026, time.December, 22, 0, 0, 0, 0, time.Local)

		rec := listAvailableDates(
			t,
			router,
			time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local),
			time.Date(2027, time.January, 4, 0, 0, 0, 0, time.Local),
			appointmentType.Id,
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
		assertDatesEqual(t, decodeJSON[[]string](t, rec), windowDates(newStart, 14))
	})
}

func TestListAvailableDatesExcludesPastDaysAndElapsedToday(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Call",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	from := time.Date(2026, time.December, 19, 0, 0, 0, 0, time.Local)
	to := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	rec := listAvailableDates(t, router, from, to, appointmentType.Id)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	assertDatesEqual(t, decodeJSON[[]string](t, rec), formatLocalDates(
		time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local),
		time.Date(2026, time.December, 22, 0, 0, 0, 0, time.Local),
		time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local),
	))

	// Once every slot of today has started, today is no longer available.
	now = time.Date(2026, time.December, 21, 18, 30, 0, 0, time.Local)
	rec = listAvailableDates(t, router, from, to, appointmentType.Id)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	assertDatesEqual(t, decodeJSON[[]string](t, rec), formatLocalDates(
		time.Date(2026, time.December, 22, 0, 0, 0, 0, time.Local),
		time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local),
	))
}

func TestListAvailableDatesUnknownAppointmentTypeReturnsEmptyList(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	from := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	to := time.Date(2027, time.January, 3, 0, 0, 0, 0, time.Local)

	rec := listAvailableDates(t, router, from, to, "missing-type")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("expected empty JSON array, got %q", rec.Body.String())
	}
}

type failingListAvailableDatesStore struct {
	store.Store
	err error
}

func (s failingListAvailableDatesStore) ListAvailableDates(
	context.Context,
	openapi_types.Date,
	openapi_types.Date,
	string,
) ([]openapi_types.Date, error) {
	return nil, s.err
}

func TestListAvailableDatesHidesUnexpectedStoreErrors(t *testing.T) {
	const internalDetail = "database connection failed: secret detail"
	router := newRouter(failingListAvailableDatesStore{err: errors.New(internalDetail)})

	rec := doRequest(
		t,
		router,
		http.MethodGet,
		"/api/available-dates?from=2026-12-21&to=2027-01-03&appointmentTypeId=type-1",
		nil,
	)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusInternalServerError,
			rec.Code,
			rec.Body.String(),
		)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected JSON content type, got %q", ct)
	}
	body := decodeJSON[gen.ErrorResponse](t, rec)
	if body.Message != "internal server error" {
		t.Errorf("expected generic error message, got %q", body.Message)
	}
	if strings.Contains(rec.Body.String(), internalDetail) {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func bookingInput(slotID string) gen.BookingInput {
	return gen.BookingInput{
		SlotId:     slotID,
		GuestName:  "Иван Петров",
		GuestEmail: "ivan@example.com",
	}
}

func TestCreateBookingCreatesAppointmentAndMarksTileTaken(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Consultation",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	slotsRec := listSlotsForDate(t, router, date, appointmentType.Id)
	if slotsRec.Code != http.StatusOK {
		t.Fatalf("list slots: expected status %d, got %d", http.StatusOK, slotsRec.Code)
	}
	slots := decodeJSON[[]gen.Slot](t, slotsRec)
	chosen := slots[2] // 10:00
	if chosen.Status != gen.Free {
		t.Fatalf("expected chosen slot to be free, got %q", chosen.Status)
	}

	rec := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(chosen.Id))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	appointment := decodeJSON[gen.Appointment](t, rec)
	if appointment.Id == "" {
		t.Fatal("expected a non-empty appointment id")
	}
	if appointment.AppointmentTypeId != appointmentType.Id {
		t.Errorf("expected type id %q, got %q", appointmentType.Id, appointment.AppointmentTypeId)
	}
	if !appointment.StartsAt.Equal(chosen.StartsAt) {
		t.Errorf("expected startsAt %s, got %s", chosen.StartsAt, appointment.StartsAt)
	}
	if appointment.DurationMinutes != appointmentType.DurationMinutes {
		t.Errorf("expected duration %d, got %d", appointmentType.DurationMinutes, appointment.DurationMinutes)
	}
	if appointment.GuestName != "Иван Петров" || appointment.GuestEmail != "ivan@example.com" {
		t.Errorf("unexpected guest details: %+v", appointment)
	}
	if !appointment.CreatedAt.Equal(now.UTC()) {
		t.Errorf("expected createdAt %s, got %s", now.UTC(), appointment.CreatedAt)
	}

	appointmentsRec := doRequest(t, router, http.MethodGet, "/api/appointments", nil)
	if appointmentsRec.Code != http.StatusOK {
		t.Fatalf("list appointments: expected status %d, got %d", http.StatusOK, appointmentsRec.Code)
	}
	appointments := decodeJSON[[]gen.Appointment](t, appointmentsRec)
	if len(appointments) != 1 || appointments[0] != appointment {
		t.Fatalf("expected appointments to contain %+v, got %+v", appointment, appointments)
	}

	afterRec := listSlotsForDate(t, router, date, appointmentType.Id)
	after := decodeJSON[[]gen.Slot](t, afterRec)
	if after[2].Status != gen.Taken {
		t.Errorf("expected booked tile to be taken, got %q", after[2].Status)
	}
	if after[1].Status != gen.Free || after[3].Status != gen.Free {
		t.Errorf("expected neighboring tiles to stay free, got %q and %q", after[1].Status, after[3].Status)
	}
}

func TestAppointmentIncludesTypeNameInCreateBookingAndList(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Консультация",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)
	slots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, appointmentType.Id))

	rec := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(slots[0].Id))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	created := decodeJSON[gen.Appointment](t, rec)
	if created.AppointmentTypeName != "Консультация" {
		t.Errorf("expected appointmentTypeName %q, got %q", "Консультация", created.AppointmentTypeName)
	}

	listRec := doRequest(t, router, http.MethodGet, "/api/appointments", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list appointments: expected status %d, got %d", http.StatusOK, listRec.Code)
	}
	listed := decodeJSON[[]gen.Appointment](t, listRec)
	if len(listed) != 1 || listed[0].AppointmentTypeName != "Консультация" {
		t.Fatalf("expected listed appointment with type name, got %+v", listed)
	}
}

func TestListAppointmentsFiltersUpcomingByServerClock(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Consultation",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)
	slots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, appointmentType.Id))
	for _, slot := range []gen.Slot{slots[0], slots[2]} {
		rec := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(slot.Id))
		if rec.Code != http.StatusOK {
			t.Fatalf("book %s: expected status %d, got %d: %s", slot.Id, http.StatusOK, rec.Code, rec.Body.String())
		}
	}

	list := func(path string) []gen.Appointment {
		t.Helper()
		rec := doRequest(t, router, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected status %d, got %d: %s", path, http.StatusOK, rec.Code, rec.Body.String())
		}
		return decodeJSON[[]gen.Appointment](t, rec)
	}

	if got := list("/api/appointments"); len(got) != 2 {
		t.Fatalf("expected all appointments without query, got %d", len(got))
	}
	if got := list("/api/appointments?upcoming=false"); len(got) != 2 {
		t.Fatalf("expected all appointments with upcoming=false, got %d", len(got))
	}

	// At 09:00 the 09:00 appointment has just started and is no longer
	// upcoming, while the 10:00 one is still strictly in the future.
	now = time.Date(2026, time.December, 23, 9, 0, 0, 0, time.Local)
	upcoming := list("/api/appointments?upcoming=true")
	if len(upcoming) != 1 {
		t.Fatalf("expected 1 upcoming appointment, got %d: %+v", len(upcoming), upcoming)
	}
	if !upcoming[0].StartsAt.Equal(slots[2].StartsAt) {
		t.Errorf("expected upcoming appointment at %s, got %s", slots[2].StartsAt, upcoming[0].StartsAt)
	}
	if got := list("/api/appointments"); len(got) != 2 {
		t.Fatalf("expected all appointments after time passed, got %d", len(got))
	}

	// At 10:00 the last appointment starts exactly now and must be excluded.
	now = time.Date(2026, time.December, 23, 10, 0, 0, 0, time.Local)
	if got := list("/api/appointments?upcoming=true"); len(got) != 0 {
		t.Fatalf("expected no upcoming appointments at exact start time, got %+v", got)
	}
}

func TestCreateBookingRejectsRebookingWithSlotUnavailable(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Consultation",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)
	slots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, appointmentType.Id))
	slotID := slots[0].Id

	first := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(slotID))
	if first.Code != http.StatusOK {
		t.Fatalf("first booking: expected status %d, got %d: %s", http.StatusOK, first.Code, first.Body.String())
	}

	second := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(slotID))
	if second.Code != http.StatusConflict {
		t.Fatalf("second booking: expected status %d, got %d: %s", http.StatusConflict, second.Code, second.Body.String())
	}
	body := decodeJSON[gen.SlotUnavailableError](t, second)
	if body.Code != gen.SlotUnavailable {
		t.Errorf("expected code %q, got %q", gen.SlotUnavailable, body.Code)
	}

	listRec := doRequest(t, router, http.MethodGet, "/api/appointments", nil)
	appointments := decodeJSON[[]gen.Appointment](t, listRec)
	if len(appointments) != 1 {
		t.Fatalf("expected exactly one appointment, got %d", len(appointments))
	}
}

func TestCreateBookingRejectsOverlapAndAllowsTouchingAcrossTypes(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	thirty := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Thirty",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	fifteen := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Fifteen",
		Description:     "Fifteen minute call",
		DurationMinutes: 15,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	thirtySlots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, thirty.Id))
	// 09:00-09:30 booked with a 30 minute type.
	first := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(thirtySlots[0].Id))
	if first.Code != http.StatusOK {
		t.Fatalf("first booking: expected status %d, got %d: %s", http.StatusOK, first.Code, first.Body.String())
	}

	fifteenSlots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, fifteen.Id))
	// 09:00-09:15 and 09:15-09:30 overlap and are taken; 09:30-09:45 touches the end.
	if fifteenSlots[0].Status != gen.Taken || fifteenSlots[1].Status != gen.Taken {
		t.Errorf("expected overlapping tiles to be taken, got %q, %q", fifteenSlots[0].Status, fifteenSlots[1].Status)
	}
	if fifteenSlots[2].Status != gen.Free {
		t.Errorf("expected touching tile to stay free, got %q", fifteenSlots[2].Status)
	}
	if fifteenSlots[3].Status != gen.Free {
		t.Errorf("expected tile after the overlapping range to stay free, got %q", fifteenSlots[3].Status)
	}

	overlap := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(fifteenSlots[1].Id))
	if overlap.Code != http.StatusConflict {
		t.Fatalf("overlap booking: expected status %d, got %d: %s", http.StatusConflict, overlap.Code, overlap.Body.String())
	}
	if body := decodeJSON[gen.SlotUnavailableError](t, overlap); body.Code != gen.SlotUnavailable {
		t.Errorf("expected code %q, got %q", gen.SlotUnavailable, body.Code)
	}

	touching := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(fifteenSlots[2].Id))
	if touching.Code != http.StatusOK {
		t.Fatalf("touching booking: expected status %d, got %d: %s", http.StatusOK, touching.Code, touching.Body.String())
	}
}

func TestCreateBookingRejectsPartialOverlapBetweenDifferentDurations(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)

	setup := func(t *testing.T) (http.Handler, gen.AppointmentType, gen.AppointmentType) {
		t.Helper()
		router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
		sixty := createAppointmentType(t, router, gen.AppointmentTypeInput{
			Name:            "Sixty",
			Description:     "Sixty minute call",
			DurationMinutes: 60,
		})
		thirty := createAppointmentType(t, router, gen.AppointmentTypeInput{
			Name:            "Thirty",
			Description:     "Thirty minute call",
			DurationMinutes: 30,
		})
		return router, sixty, thirty
	}

	t.Run("sixty minute appointment blocks thirty minute slot at 10:30", func(t *testing.T) {
		router, sixty, thirty := setup(t)
		sixtySlots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, sixty.Id))
		// 10:00-11:00.
		booked := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(sixtySlots[1].Id))
		if booked.Code != http.StatusOK {
			t.Fatalf("booking 60-minute slot: expected status %d, got %d: %s", http.StatusOK, booked.Code, booked.Body.String())
		}

		thirtySlots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, thirty.Id))
		// 09:30-10:00 touches the start, 10:30-11:00 overlaps 10:00-11:00, 11:00-11:30 touches the end.
		if thirtySlots[1].Status != gen.Free {
			t.Errorf("expected slot before booking to stay free, got %q", thirtySlots[1].Status)
		}
		if thirtySlots[3].Status != gen.Taken {
			t.Errorf("expected 10:30-11:00 slot to be taken, got %q", thirtySlots[3].Status)
		}
		if thirtySlots[4].Status != gen.Free {
			t.Errorf("expected slot after booking to stay free, got %q", thirtySlots[4].Status)
		}

		conflict := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(thirtySlots[3].Id))
		if conflict.Code != http.StatusConflict {
			t.Fatalf("booking overlapping 30-minute slot: expected status %d, got %d: %s", http.StatusConflict, conflict.Code, conflict.Body.String())
		}
		if body := decodeJSON[gen.SlotUnavailableError](t, conflict); body.Code != gen.SlotUnavailable {
			t.Errorf("expected code %q, got %q", gen.SlotUnavailable, body.Code)
		}
	})

	t.Run("thirty minute appointment at 10:30 blocks sixty minute slot at 10:00", func(t *testing.T) {
		router, sixty, thirty := setup(t)
		thirtySlots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, thirty.Id))
		// 10:30-11:00.
		booked := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(thirtySlots[3].Id))
		if booked.Code != http.StatusOK {
			t.Fatalf("booking 30-minute slot: expected status %d, got %d: %s", http.StatusOK, booked.Code, booked.Body.String())
		}

		sixtySlots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, sixty.Id))
		// 10:00-11:00 overlaps 10:30-11:00; 09:00-10:00 touches the start and 11:00-12:00 touches the end.
		if sixtySlots[0].Status != gen.Free {
			t.Errorf("expected slot before booking to stay free, got %q", sixtySlots[0].Status)
		}
		if sixtySlots[1].Status != gen.Taken {
			t.Errorf("expected 10:00-11:00 slot to be taken, got %q", sixtySlots[1].Status)
		}
		if sixtySlots[2].Status != gen.Free {
			t.Errorf("expected slot after booking to stay free, got %q", sixtySlots[2].Status)
		}

		conflict := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(sixtySlots[1].Id))
		if conflict.Code != http.StatusConflict {
			t.Fatalf("booking overlapping 60-minute slot: expected status %d, got %d: %s", http.StatusConflict, conflict.Code, conflict.Body.String())
		}
		if body := decodeJSON[gen.SlotUnavailableError](t, conflict); body.Code != gen.SlotUnavailable {
			t.Errorf("expected code %q, got %q", gen.SlotUnavailable, body.Code)
		}
	})
}

func TestCreateBookingConcurrentSameSlotHasOneWinner(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Consultation",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})
	date := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)
	slots := decodeJSON[[]gen.Slot](t, listSlotsForDate(t, router, date, appointmentType.Id))
	slotID := slots[0].Id

	const attempts = 8
	payload, err := json.Marshal(bookingInput(slotID))
	if err != nil {
		t.Fatalf("failed to encode request body: %v", err)
	}

	type result struct {
		code int
		body string
	}
	results := make(chan result, attempts)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPost, "/api/bookings", bytes.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			results <- result{code: rec.Code, body: rec.Body.String()}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	conflicts := 0
	for res := range results {
		switch res.code {
		case http.StatusOK:
			successes++
		case http.StatusConflict:
			conflicts++
			var body gen.SlotUnavailableError
			if err := json.Unmarshal([]byte(res.body), &body); err != nil {
				t.Errorf("failed to decode conflict body %q: %v", res.body, err)
			} else if body.Code != gen.SlotUnavailable {
				t.Errorf("expected code %q, got %q", gen.SlotUnavailable, body.Code)
			}
		default:
			t.Errorf("unexpected status %d: %s", res.code, res.body)
		}
	}
	if successes != 1 || conflicts != attempts-1 {
		t.Fatalf("expected 1 success and %d conflicts, got %d successes and %d conflicts", attempts-1, successes, conflicts)
	}

	listRec := doRequest(t, router, http.MethodGet, "/api/appointments", nil)
	appointments := decodeJSON[[]gen.Appointment](t, listRec)
	if len(appointments) != 1 {
		t.Fatalf("expected exactly one appointment, got %d", len(appointments))
	}
}

func TestCreateBookingRejectsSlotsOutsideCurrentGridOrWindow(t *testing.T) {
	now := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.Local)
	router := newClockedRouter(t, nineToSix(), func() time.Time { return now })
	appointmentType := createAppointmentType(t, router, gen.AppointmentTypeInput{
		Name:            "Consultation",
		Description:     "Thirty minute call",
		DurationMinutes: 30,
	})

	localStart := func(date time.Time, hour, minute int) time.Time {
		return date.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	inWindowDay := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.Local)
	today := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)
	outOfWindowDay := time.Date(2027, time.January, 4, 0, 0, 0, 0, time.Local)
	pastDay := time.Date(2026, time.December, 20, 0, 0, 0, 0, time.Local)
	canonical := func(start time.Time) string {
		return appointmentType.Id + "/" + start.UTC().Format(time.RFC3339)
	}

	cases := []struct {
		name   string
		slotID string
	}{
		{name: "malformed id", slotID: "not-a-slot"},
		{name: "unknown appointment type", slotID: "missing-type/2026-12-23T07:00:00Z"},
		{
			name:   "not on the derived grid",
			slotID: canonical(localStart(inWindowDay, 9, 17)),
		},
		{
			name:   "outside booking window",
			slotID: canonical(localStart(outOfWindowDay, 9, 0)),
		},
		{
			name:   "past day",
			slotID: canonical(localStart(pastDay, 9, 0)),
		},
		{
			name:   "already started today",
			slotID: canonical(localStart(today, 9, 0)),
		},
		{
			name:   "non-canonical offset form",
			slotID: appointmentType.Id + "/" + localStart(inWindowDay, 10, 0).UTC().Format("2006-01-02T15:04:05+00:00"),
		},
		{
			name:   "lowercase z",
			slotID: appointmentType.Id + "/" + strings.TrimSuffix(localStart(inWindowDay, 10, 0).UTC().Format(time.RFC3339), "Z") + "z",
		},
		{
			name:   "fractional seconds",
			slotID: appointmentType.Id + "/" + localStart(inWindowDay, 10, 0).UTC().Format("2006-01-02T15:04:05.000Z"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(t, router, http.MethodPost, "/api/bookings", bookingInput(tc.slotID))
			if rec.Code != http.StatusConflict {
				t.Fatalf("expected status %d, got %d: %s", http.StatusConflict, rec.Code, rec.Body.String())
			}
			body := decodeJSON[gen.SlotUnavailableError](t, rec)
			if body.Code != gen.SlotUnavailable {
				t.Errorf("expected code %q, got %q", gen.SlotUnavailable, body.Code)
			}
		})
	}

	listRec := doRequest(t, router, http.MethodGet, "/api/appointments", nil)
	if appointments := decodeJSON[[]gen.Appointment](t, listRec); len(appointments) != 0 {
		t.Fatalf("expected no appointments after rejected bookings, got %d", len(appointments))
	}
}
