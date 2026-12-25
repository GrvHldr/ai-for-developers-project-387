// Package store defines the persistence contract of the booking service.
//
// All data lives in process memory and is lost when the server restarts.
// The skeleton ships a placeholder implementation; domain logic
// (slot generation, overlap protection) will be added in later stages.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/config"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi/gen"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	maxAppointmentTypeNameLength        = 100
	maxAppointmentTypeDescriptionLength = 500
	bookingWindowDays                   = 14
)

// Option customizes the in-memory store during construction.
type Option func(*memoryStore)

// WithClock overrides the store clock, which is useful in tests.
func WithClock(now func() time.Time) Option {
	return func(s *memoryStore) {
		if now != nil {
			s.now = now
		}
	}
}

// ErrSlotUnavailable is returned when a requested slot cannot be booked
// because it is unknown, stale, out of the booking window, or already taken.
var ErrSlotUnavailable = errors.New("slot unavailable")

// ValidationError reports invalid input that the caller should reject.
type ValidationError struct {
	// Message is a human-readable description of the validation failure.
	Message string
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	return e.Message
}

// Store defines the persistence contract of the booking service.
type Store interface {
	// ListAppointmentTypes returns all appointment types.
	ListAppointmentTypes(ctx context.Context) ([]gen.AppointmentType, error)
	// ListSlots returns all slots of the day for the given date and appointment type.
	ListSlots(ctx context.Context, date openapi_types.Date, appointmentTypeId string) ([]gen.Slot, error)
	// ListAvailableDates returns dates in the range with at least one free slot.
	ListAvailableDates(ctx context.Context, from, to openapi_types.Date, appointmentTypeId string) ([]openapi_types.Date, error)
	// ListAppointments returns booked appointments, optionally only those that
	// start strictly after the current store time.
	ListAppointments(ctx context.Context, upcomingOnly bool) ([]gen.Appointment, error)
	// CreateAppointmentType stores a new appointment type.
	CreateAppointmentType(ctx context.Context, input gen.AppointmentTypeInput) (gen.AppointmentType, error)
	// CreateBooking reserves a slot and records the resulting appointment.
	CreateBooking(ctx context.Context, input gen.BookingInput) (gen.Appointment, error)
}

// memoryStore is the in-memory implementation of Store.
type memoryStore struct {
	mu               sync.RWMutex
	workingHours     config.WorkingHours
	appointmentTypes []gen.AppointmentType
	appointments     []gen.Appointment
	now              func() time.Time
}

// NewMemoryStore creates an empty in-memory store with the given working hours.
func NewMemoryStore(workingHours config.WorkingHours, opts ...Option) Store {
	s := &memoryStore{
		workingHours:     workingHours,
		appointmentTypes: []gen.AppointmentType{},
		appointments:     []gen.Appointment{},
		now:              time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ListAppointmentTypes returns all appointment types.
func (s *memoryStore) ListAppointmentTypes(_ context.Context) ([]gen.AppointmentType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	types := make([]gen.AppointmentType, len(s.appointmentTypes))
	copy(types, s.appointmentTypes)
	return types, nil
}

// ListSlots returns all slots tiling the working day for the given date and
// appointment type, each marked as free or taken.
func (s *memoryStore) ListSlots(
	_ context.Context,
	date openapi_types.Date,
	appointmentTypeId string,
) ([]gen.Slot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	day := localDay(date)
	now := s.now()
	if !isDateInWindow(day, now) {
		return []gen.Slot{}, nil
	}

	appointmentType, ok := s.findAppointmentTypeLocked(appointmentTypeId)
	if !ok {
		return []gen.Slot{}, nil
	}

	duration := time.Duration(appointmentType.DurationMinutes) * time.Minute
	slots := []gen.Slot{}
	for _, start := range s.slotStartsLocked(appointmentType, day) {
		if !start.After(now) {
			continue
		}
		status := gen.Free
		if s.isTakenLocked(start, duration) {
			status = gen.Taken
		}
		slots = append(slots, gen.Slot{
			Id:                slotID(appointmentType.Id, start),
			AppointmentTypeId: appointmentType.Id,
			StartsAt:          start.UTC(),
			DurationMinutes:   appointmentType.DurationMinutes,
			Status:            status,
		})
	}
	return slots, nil
}

// ListAvailableDates returns dates in the requested range, clipped to the
// booking window, that have at least one future free slot.
func (s *memoryStore) ListAvailableDates(
	_ context.Context,
	from, to openapi_types.Date,
	appointmentTypeId string,
) ([]openapi_types.Date, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	dates := []openapi_types.Date{}
	appointmentType, ok := s.findAppointmentTypeLocked(appointmentTypeId)
	if !ok {
		return dates, nil
	}

	now := s.now()
	windowStart, windowEnd := windowBounds(now)

	rangeStart := localDay(from)
	if rangeStart.Before(windowStart) {
		rangeStart = windowStart
	}
	rangeEnd := localDay(to)
	if rangeEnd.After(windowEnd) {
		rangeEnd = windowEnd
	}
	if rangeEnd.Before(rangeStart) {
		return dates, nil
	}

	duration := time.Duration(appointmentType.DurationMinutes) * time.Minute
	for day := rangeStart; !day.After(rangeEnd); day = day.AddDate(0, 0, 1) {
		for _, slotStart := range s.slotStartsLocked(appointmentType, day) {
			if slotStart.After(now) && !s.isTakenLocked(slotStart, duration) {
				dates = append(dates, openapi_types.Date{Time: day})
				break
			}
		}
	}
	return dates, nil
}

func localDay(date openapi_types.Date) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.Local)
}

func (s *memoryStore) findAppointmentTypeLocked(id string) (gen.AppointmentType, bool) {
	for _, appointmentType := range s.appointmentTypes {
		if appointmentType.Id == id {
			return appointmentType, true
		}
	}
	return gen.AppointmentType{}, false
}

// slotStartsLocked derives the working-day grid for an appointment type:
// tiles laid back to back from the working day start, omitting any tile that
// would end after the working day end.
func (s *memoryStore) slotStartsLocked(appointmentType gen.AppointmentType, day time.Time) []time.Time {
	duration := time.Duration(appointmentType.DurationMinutes) * time.Minute
	workStart := day.Add(s.workingHours.Start)
	workEnd := day.Add(s.workingHours.End)

	starts := []time.Time{}
	for start := workStart; !start.Add(duration).After(workEnd); start = start.Add(duration) {
		starts = append(starts, start)
	}
	return starts
}

// isTakenLocked reports whether [start, end) strictly intersects any
// appointment, regardless of appointment type. Touching boundaries are allowed.
func (s *memoryStore) isTakenLocked(start time.Time, duration time.Duration) bool {
	end := start.Add(duration)
	for _, appointment := range s.appointments {
		appointmentStart := appointment.StartsAt
		appointmentEnd := appointmentStart.Add(
			time.Duration(appointment.DurationMinutes) * time.Minute,
		)
		if appointmentStart.Before(end) && start.Before(appointmentEnd) {
			return true
		}
	}
	return false
}

// windowBounds returns the inclusive local-calendar bounds of the booking
// window containing now: today through today + 13 days.
func windowBounds(now time.Time) (start, end time.Time) {
	start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	end = start.AddDate(0, 0, bookingWindowDays-1)
	return start, end
}

func isDateInWindow(day, now time.Time) bool {
	windowStart, windowEnd := windowBounds(now)
	return !day.Before(windowStart) && !day.After(windowEnd)
}

func slotID(appointmentTypeId string, start time.Time) string {
	return appointmentTypeId + "/" + start.UTC().Format(time.RFC3339)
}

// decodeSlotID parses a canonical slot id produced by slotID. It accepts only
// the exact canonical UTC RFC 3339 form.
func decodeSlotID(id string) (string, time.Time, bool) {
	appointmentTypeId, rawStart, found := strings.Cut(id, "/")
	if !found || appointmentTypeId == "" || rawStart == "" {
		return "", time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339, rawStart)
	if err != nil {
		return "", time.Time{}, false
	}
	start := parsed.UTC()
	if rawStart != start.Format(time.RFC3339) {
		return "", time.Time{}, false
	}
	return appointmentTypeId, start, true
}

// ListAppointments returns booked appointments. When upcomingOnly is true,
// only appointments that start strictly after the current store time are
// returned.
func (s *memoryStore) ListAppointments(_ context.Context, upcomingOnly bool) ([]gen.Appointment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !upcomingOnly {
		appointments := make([]gen.Appointment, len(s.appointments))
		copy(appointments, s.appointments)
		return appointments, nil
	}

	now := s.now()
	appointments := make([]gen.Appointment, 0, len(s.appointments))
	for _, appointment := range s.appointments {
		if appointment.StartsAt.After(now) {
			appointments = append(appointments, appointment)
		}
	}
	return appointments, nil
}

// CreateAppointmentType validates and stores a new appointment type.
func (s *memoryStore) CreateAppointmentType(_ context.Context, input gen.AppointmentTypeInput) (gen.AppointmentType, error) {
	if err := validateAppointmentTypeInput(input, s.workingHours); err != nil {
		return gen.AppointmentType{}, err
	}

	appointmentType := gen.AppointmentType{
		Id:              uuid.NewString(),
		Name:            input.Name,
		Description:     input.Description,
		DurationMinutes: input.DurationMinutes,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.appointmentTypes = append(s.appointmentTypes, appointmentType)
	return appointmentType, nil
}

// CreateBooking reserves a slot and records the resulting appointment.
//
// The whole derive-validate-create sequence runs under the store write lock,
// so concurrent bookings for the same slot have exactly one winner. Every
// rejection (unknown, stale, out of window, or taken slot) returns
// ErrSlotUnavailable.
func (s *memoryStore) CreateBooking(_ context.Context, input gen.BookingInput) (gen.Appointment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	appointmentTypeId, start, ok := decodeSlotID(input.SlotId)
	if !ok {
		return gen.Appointment{}, ErrSlotUnavailable
	}
	appointmentType, ok := s.findAppointmentTypeLocked(appointmentTypeId)
	if !ok {
		return gen.Appointment{}, ErrSlotUnavailable
	}

	now := s.now()
	localStart := start.In(time.Local)
	day := time.Date(localStart.Year(), localStart.Month(), localStart.Day(), 0, 0, 0, 0, time.Local)
	if !isDateInWindow(day, now) {
		return gen.Appointment{}, ErrSlotUnavailable
	}

	onGrid := false
	for _, gridStart := range s.slotStartsLocked(appointmentType, day) {
		if gridStart.Equal(start) {
			onGrid = true
			break
		}
	}
	if !onGrid || !start.After(now) {
		return gen.Appointment{}, ErrSlotUnavailable
	}

	duration := time.Duration(appointmentType.DurationMinutes) * time.Minute
	if s.isTakenLocked(start, duration) {
		return gen.Appointment{}, ErrSlotUnavailable
	}

	appointment := gen.Appointment{
		Id:                  uuid.NewString(),
		AppointmentTypeId:   appointmentType.Id,
		AppointmentTypeName: appointmentType.Name,
		CreatedAt:           now.UTC(),
		StartsAt:            start.UTC(),
		DurationMinutes:     appointmentType.DurationMinutes,
		GuestName:           input.GuestName,
		GuestEmail:          input.GuestEmail,
	}
	s.appointments = append(s.appointments, appointment)
	return appointment, nil
}

func validateAppointmentTypeInput(input gen.AppointmentTypeInput, workingHours config.WorkingHours) error {
	if strings.TrimSpace(input.Name) == "" {
		return &ValidationError{Message: "name must not be empty"}
	}
	if utf8.RuneCountInString(input.Name) > maxAppointmentTypeNameLength {
		return &ValidationError{
			Message: fmt.Sprintf("name must be at most %d characters", maxAppointmentTypeNameLength),
		}
	}
	if strings.TrimSpace(input.Description) == "" {
		return &ValidationError{Message: "description must not be empty"}
	}
	if utf8.RuneCountInString(input.Description) > maxAppointmentTypeDescriptionLength {
		return &ValidationError{
			Message: fmt.Sprintf(
				"description must be at most %d characters",
				maxAppointmentTypeDescriptionLength,
			),
		}
	}
	if input.DurationMinutes < 1 {
		return &ValidationError{Message: "durationMinutes must be at least 1"}
	}
	workingDayMinutes := int(workingHours.Duration() / time.Minute)
	if int(input.DurationMinutes) >= workingDayMinutes {
		return &ValidationError{
			Message: fmt.Sprintf(
				"durationMinutes must be less than the working day length of %d minutes",
				workingDayMinutes,
			),
		}
	}
	return nil
}
