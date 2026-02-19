package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	"airshare-backend/internal/events"
	"airshare-backend/internal/matching"
	"airshare-backend/internal/metrics"
	"airshare-backend/internal/models"
	"airshare-backend/internal/pricing"
	"airshare-backend/internal/repository"
	"airshare-backend/internal/spatial"
)

// Handler holds all HTTP handler dependencies.
type Handler struct {
	engine      *matching.Engine
	pricer      *pricing.Calculator
	rideRepo    *repository.RideRepository
	passRepo    *repository.PassengerRepository
	spatialIdx  *spatial.Index
	eventStream *events.Stream
	db          *sql.DB

	// Rate limiting: simple sliding window counter.
	requestCount int64
	windowStart  int64 // unix nano
}

func NewHandler(
	engine *matching.Engine,
	pricer *pricing.Calculator,
	rideRepo *repository.RideRepository,
	passRepo *repository.PassengerRepository,
	spatialIdx *spatial.Index,
	eventStream *events.Stream,
	db *sql.DB,
) *Handler {
	return &Handler{
		engine:      engine,
		pricer:      pricer,
		rideRepo:    rideRepo,
		passRepo:    passRepo,
		spatialIdx:  spatialIdx,
		eventStream: eventStream,
		db:          db,
		windowStart: time.Now().UnixNano(),
	}
}

// RegisterRoutes sets up all API routes on the given mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/rides", h.handleRideRequest)
	mux.HandleFunc("GET /api/v1/rides/{id}", h.handleGetRide)
	mux.HandleFunc("POST /api/v1/rides/{id}/cancel", h.handleCancelRide)
	mux.HandleFunc("GET /api/v1/health", h.handleHealth)
	mux.HandleFunc("GET /api/v1/metrics", h.handleMetrics)
	mux.HandleFunc("GET /api/v1/events", h.handleEvents)
}

// --- Ride Request ---

func (h *Handler) handleRideRequest(w http.ResponseWriter, r *http.Request) {
	// Rate limit check.
	atomic.AddInt64(&h.requestCount, 1)

	var req models.RideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	// Validate required fields.
	if req.PassengerID == "" {
		writeError(w, http.StatusBadRequest, "passenger_id is required", "")
		return
	}
	if req.Seats < 1 || req.Seats > 4 {
		writeError(w, http.StatusBadRequest, "seats must be between 1 and 4", "")
		return
	}
	if req.Luggage < 0 || req.Luggage > 4 {
		writeError(w, http.StatusBadRequest, "luggage must be between 0 and 4", "")
		return
	}
	if !isValidCoord(req.Pickup.Lat, req.Pickup.Lon) || !isValidCoord(req.Drop.Lat, req.Drop.Lon) {
		writeError(w, http.StatusBadRequest, "Invalid coordinates", "lat must be [-90,90], lon must be [-180,180]")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 250*time.Millisecond)
	defer cancel()

	resp, err := h.engine.MatchRequest(ctx, &req)
	if err != nil {
		log.Printf("[API] Match error: %v", err)
		writeError(w, http.StatusInternalServerError, "Failed to process ride request", err.Error())
		return
	}

	// Calculate fare.
	ride, err := h.rideRepo.GetByID(r.Context(), resp.RideID)
	if err == nil {
		passengers, _ := h.passRepo.GetByRideID(r.Context(), resp.RideID)
		passenger, _ := h.passRepo.GetByID(r.Context(), resp.PassengerID)
		if passenger != nil {
			fare := h.pricer.CalculateFare(passenger.DirectDistance, ride.TotalDistance, len(passengers))
			resp.EstimatedFare = fare
			_ = h.passRepo.UpdateFare(r.Context(), resp.PassengerID, fare)

			// Record fare to Prometheus.
			metrics.RideFare.Observe(fare)
		}
	}

	writeJSON(w, http.StatusCreated, resp)
}

// --- Get Ride Status ---

func (h *Handler) handleGetRide(w http.ResponseWriter, r *http.Request) {
	rideID := r.PathValue("id")
	if rideID == "" {
		writeError(w, http.StatusBadRequest, "Ride ID is required", "")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
	defer cancel()

	ride, err := h.rideRepo.GetByID(ctx, rideID)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "Ride not found", "")
		} else {
			writeError(w, http.StatusInternalServerError, "Failed to fetch ride", err.Error())
		}
		return
	}

	passengers, _ := h.passRepo.GetByRideID(ctx, ride.ID)

	resp := models.RideStatusResponse{
		RideID:        ride.ID,
		Status:        ride.Status,
		SeatsUsed:     ride.SeatsUsed,
		SeatsCapacity: ride.SeatsCapacity,
		Route:         ride.Route,
		TotalDistance: ride.TotalDistance,
		Passengers:    len(passengers),
	}

	writeJSON(w, http.StatusOK, resp)
}

// --- Cancel Ride ---

func (h *Handler) handleCancelRide(w http.ResponseWriter, r *http.Request) {
	rideID := r.PathValue("id")
	if rideID == "" {
		writeError(w, http.StatusBadRequest, "Ride ID is required", "")
		return
	}

	var req models.CancelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if req.PassengerID == "" {
		writeError(w, http.StatusBadRequest, "passenger_id is required", "")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 250*time.Millisecond)
	defer cancel()

	resp, err := h.engine.CancelPassenger(ctx, rideID, req.PassengerID)
	if err != nil {
		log.Printf("[API] Cancel error: %v", err)
		writeError(w, http.StatusInternalServerError, "Failed to cancel ride", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// --- Health Check ---

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	if err := h.db.Ping(); err != nil {
		dbStatus = "error: " + err.Error()
	}

	redisStatus := "ok"
	count, err := h.spatialIdx.Count(r.Context())
	if err != nil {
		redisStatus = "error: " + err.Error()
	} else {
		_ = count
	}

	resp := models.HealthResponse{
		Status:    "ok",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Version:   "1.0.0",
		DB:        dbStatus,
		Redis:     redisStatus,
	}

	writeJSON(w, http.StatusOK, resp)
}

// --- Metrics ---

func (h *Handler) handleMetrics(w http.ResponseWriter, r *http.Request) {
	requests, matches, _, avgLatency := h.engine.GetMetrics()

	activeRides, _ := h.rideRepo.CountActiveRides(r.Context())
	totalPassengers, _ := h.passRepo.CountTotal(r.Context())

	var matchRate float64
	if requests > 0 {
		matchRate = float64(matches) / float64(requests) * 100
	}

	// Compute RPS over the last window.
	elapsed := time.Since(time.Unix(0, atomic.LoadInt64(&h.windowStart))).Seconds()
	rps := 0.0
	if elapsed > 0 {
		rps = float64(atomic.LoadInt64(&h.requestCount)) / elapsed
	}

	resp := models.MetricsResponse{
		ActiveRides:       activeRides,
		TotalPassengers:   totalPassengers,
		AvgMatchLatencyMs: float64(avgLatency),
		MatchSuccessRate:  matchRate,
		RequestsPerSec:    rps,
	}

	writeJSON(w, http.StatusOK, resp)
}

// --- Events (Recent from Redis Stream) ---

func (h *Handler) handleEvents(w http.ResponseWriter, r *http.Request) {
	if h.eventStream == nil {
		writeError(w, http.StatusServiceUnavailable, "Event stream not available", "")
		return
	}

	recentEvents, err := h.eventStream.GetRecentEvents(r.Context(), 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch events", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"count":  len(recentEvents),
		"events": recentEvents,
	})
}

// --- Helpers ---

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, message, details string) {
	writeJSON(w, code, models.ErrorResponse{
		Error:   message,
		Code:    code,
		Details: details,
	})
}

func isValidCoord(lat, lon float64) bool {
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}
