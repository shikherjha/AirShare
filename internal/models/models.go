package models

import (
	"time"
)

// --- Enums ---

type RideStatus string

const (
	RideStatusActive    RideStatus = "active"
	RideStatusCompleted RideStatus = "completed"
	RideStatusCancelled RideStatus = "cancelled"
)

type PassengerStatus string

const (
	PassengerStatusWaiting   PassengerStatus = "waiting"
	PassengerStatusMatched   PassengerStatus = "matched"
	PassengerStatusPickedUp  PassengerStatus = "picked_up"
	PassengerStatusDropped   PassengerStatus = "dropped"
	PassengerStatusCancelled PassengerStatus = "cancelled"
)

type StopType string

const (
	StopTypePickup  StopType = "pickup"
	StopTypeDropoff StopType = "dropoff"
)

// --- Core Domain Models ---

// Location represents a geographic coordinate.
type Location struct {
	Lat float64 `json:"lat" db:"lat"`
	Lon float64 `json:"lon" db:"lon"`
}

// Stop represents a single stop in a ride's route.
type Stop struct {
	PassengerID string   `json:"passenger_id"`
	Type        StopType `json:"type"` // "pickup" or "dropoff"
	Location    Location `json:"location"`
}

// Ride represents a shared cab ride.
type Ride struct {
	ID            string     `json:"id" db:"id"`
	Status        RideStatus `json:"status" db:"status"`
	SeatsUsed     int        `json:"seats_used" db:"seats_used"`
	SeatsCapacity int        `json:"seats_capacity" db:"seats_capacity"`
	LuggageUsed   int        `json:"luggage_used" db:"luggage_used"`
	LuggageMax    int        `json:"luggage_max" db:"luggage_max"`
	Route         []Stop     `json:"route"` // ordered list of stops
	CenterLat     float64    `json:"center_lat" db:"center_lat"` // average lat for spatial indexing
	CenterLon     float64    `json:"center_lon" db:"center_lon"` // average lon for spatial indexing
	TotalDistance float64    `json:"total_distance" db:"total_distance"` // current route distance in km
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at" db:"updated_at"`
}

// Passenger represents a passenger in the system.
type Passenger struct {
	ID            string          `json:"id" db:"id"`
	RideID        *string         `json:"ride_id,omitempty" db:"ride_id"`
	PickupLat     float64         `json:"pickup_lat" db:"pickup_lat"`
	PickupLon     float64         `json:"pickup_lon" db:"pickup_lon"`
	DropLat       float64         `json:"drop_lat" db:"drop_lat"`
	DropLon       float64         `json:"drop_lon" db:"drop_lon"`
	Seats         int             `json:"seats" db:"seats"`
	Luggage       int             `json:"luggage" db:"luggage"`
	MaxDetourKm   float64         `json:"max_detour_km" db:"max_detour_km"` // absolute max detour in km
	Status        PassengerStatus `json:"status" db:"status"`
	Fare          float64         `json:"fare" db:"fare"`
	DirectDistance float64        `json:"direct_distance" db:"direct_distance"` // direct pickup->drop distance
	RequestTime   time.Time       `json:"request_time" db:"request_time"`
}

// --- API Request/Response DTOs ---

// RideRequest is the payload for requesting a ride.
type RideRequest struct {
	PassengerID string   `json:"passenger_id" binding:"required"`
	Pickup      Location `json:"pickup" binding:"required"`
	Drop        Location `json:"drop" binding:"required"`
	Seats       int      `json:"seats" binding:"required,min=1,max=4"`
	Luggage     int      `json:"luggage" binding:"min=0,max=4"`
}

// RideResponse is returned after a ride is requested.
type RideResponse struct {
	RideID          string  `json:"ride_id"`
	PassengerID     string  `json:"passenger_id"`
	Status          string  `json:"status"`
	EstimatedFare   float64 `json:"estimated_fare"`
	SharedWith      int     `json:"shared_with"` // number of other passengers
	EstimatedDetour float64 `json:"estimated_detour_km"`
	TotalStops      int     `json:"total_stops"`
}

// RideStatusResponse is returned for ride status queries.
type RideStatusResponse struct {
	RideID        string     `json:"ride_id"`
	Status        RideStatus `json:"status"`
	SeatsUsed     int        `json:"seats_used"`
	SeatsCapacity int        `json:"seats_capacity"`
	Route         []Stop     `json:"route"`
	TotalDistance float64    `json:"total_distance_km"`
	Passengers    int        `json:"passengers"`
}

// CancelRequest is the payload for cancelling a ride.
type CancelRequest struct {
	PassengerID string `json:"passenger_id" binding:"required"`
}

// CancelResponse is returned after a cancellation.
type CancelResponse struct {
	RideID      string `json:"ride_id"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	FareRefund  float64 `json:"fare_refund"`
}

// ErrorResponse is a standard error payload.
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    int    `json:"code"`
	Details string `json:"details,omitempty"`
}

// HealthResponse for health check endpoint.
type HealthResponse struct {
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
	Version   string `json:"version"`
	DB        string `json:"db"`
	Redis     string `json:"redis"`
}

// MetricsResponse for metrics endpoint.
type MetricsResponse struct {
	ActiveRides       int     `json:"active_rides"`
	TotalPassengers   int     `json:"total_passengers"`
	AvgMatchLatencyMs float64 `json:"avg_match_latency_ms"`
	MatchSuccessRate  float64 `json:"match_success_rate"`
	CancellationCount int     `json:"cancellation_count"`
	RequestsPerSec    float64 `json:"requests_per_sec"`
}
