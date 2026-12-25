// Package httpapi implements the HTTP handlers of the booking API
// on top of the server interface generated from the OpenAPI contract.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi/gen"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/store"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Server implements the generated API contract.
//
// All operations are wired to the in-memory store.
type Server struct {
	store store.Store
}

// NewServer creates an API server backed by the given store.
func NewServer(s store.Store) *Server {
	return &Server{store: s}
}

// Healthz reports server liveness.
func (s *Server) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, gen.HealthStatus{Status: "ok"})
}

// ListAppointmentTypes returns all appointment types.
func (s *Server) ListAppointmentTypes(w http.ResponseWriter, r *http.Request) {
	types, err := s.store.ListAppointmentTypes(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, types)
}

// ListSlots returns all slots of the day with their statuses.
func (s *Server) ListSlots(w http.ResponseWriter, r *http.Request, date openapi_types.Date, params gen.ListSlotsParams) {
	slots, err := s.store.ListSlots(r.Context(), date, params.AppointmentTypeId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, slots)
}

// ListAvailableDates returns dates in the range with at least one free slot.
func (s *Server) ListAvailableDates(
	w http.ResponseWriter,
	r *http.Request,
	params gen.ListAvailableDatesParams,
) {
	dates, err := s.store.ListAvailableDates(
		r.Context(),
		params.From,
		params.To,
		params.AppointmentTypeId,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, gen.ErrorResponse{Message: "internal server error"})
		return
	}
	writeJSON(w, http.StatusOK, dates)
}

// ListAppointments returns booked appointments, optionally only upcoming ones.
func (s *Server) ListAppointments(
	w http.ResponseWriter,
	r *http.Request,
	params gen.ListAppointmentsParams,
) {
	upcomingOnly := params.Upcoming != nil && *params.Upcoming
	appointments, err := s.store.ListAppointments(r.Context(), upcomingOnly)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, appointments)
}

// CreateAppointmentType validates and stores a new appointment type.
func (s *Server) CreateAppointmentType(w http.ResponseWriter, r *http.Request) {
	var input gen.AppointmentTypeInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, gen.ErrorResponse{Message: "invalid request body"})
		return
	}

	appointmentType, err := s.store.CreateAppointmentType(r.Context(), input)
	if err != nil {
		var validationErr *store.ValidationError
		if errors.As(err, &validationErr) {
			writeJSON(w, http.StatusBadRequest, gen.ErrorResponse{Message: validationErr.Message})
			return
		}
		writeJSON(w, http.StatusInternalServerError, gen.ErrorResponse{Message: "internal server error"})
		return
	}

	writeJSON(w, http.StatusCreated, appointmentType)
}

// CreateBooking reserves a free slot and returns the created appointment.
func (s *Server) CreateBooking(w http.ResponseWriter, r *http.Request) {
	var input gen.BookingInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, gen.ErrorResponse{Message: "invalid request body"})
		return
	}

	appointment, err := s.store.CreateBooking(r.Context(), input)
	if err != nil {
		if errors.Is(err, store.ErrSlotUnavailable) {
			writeJSON(w, http.StatusConflict, gen.SlotUnavailableError{
				Code:    gen.SlotUnavailable,
				Message: "slot is no longer available",
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, gen.ErrorResponse{Message: "internal server error"})
		return
	}

	writeJSON(w, http.StatusOK, appointment)
}

// writeJSON serializes v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The header is already sent, so there is nothing left to do
	// but drop the encoding error.
	_ = json.NewEncoder(w).Encode(v)
}
