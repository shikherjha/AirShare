package matching

import (
	"testing"

	"airshare-backend/internal/models"
)

// TestBuildCandidateRoute_EmptyRoute tests insertion into an empty route.
func TestBuildCandidateRoute_EmptyRoute(t *testing.T) {
	req := &models.RideRequest{
		PassengerID: "p1",
		Pickup:      models.Location{Lat: 28.5562, Lon: 77.1000},
		Drop:        models.Location{Lat: 28.6129, Lon: 77.2295},
		Seats:       1,
	}

	route := buildCandidateRoute(nil, req, 0, 1)

	if len(route) != 2 {
		t.Fatalf("expected 2 stops, got %d", len(route))
	}
	if route[0].Type != models.StopTypePickup {
		t.Errorf("first stop should be pickup, got %s", route[0].Type)
	}
	if route[1].Type != models.StopTypeDropoff {
		t.Errorf("second stop should be dropoff, got %s", route[1].Type)
	}
	if route[0].PassengerID != "p1" || route[1].PassengerID != "p1" {
		t.Error("passenger ID mismatch")
	}
}

// TestBuildCandidateRoute_InsertAtEnd tests appending to an existing route.
func TestBuildCandidateRoute_InsertAtEnd(t *testing.T) {
	existing := []models.Stop{
		{PassengerID: "p0", Type: models.StopTypePickup, Location: models.Location{Lat: 28.55, Lon: 77.10}},
		{PassengerID: "p0", Type: models.StopTypeDropoff, Location: models.Location{Lat: 28.60, Lon: 77.20}},
	}

	req := &models.RideRequest{
		PassengerID: "p1",
		Pickup:      models.Location{Lat: 28.57, Lon: 77.15},
		Drop:        models.Location{Lat: 28.62, Lon: 77.23},
		Seats:       1,
	}

	// Insert pickup at pos 2, dropoff at pos 3 (after all existing)
	route := buildCandidateRoute(existing, req, 2, 3)

	if len(route) != 4 {
		t.Fatalf("expected 4 stops, got %d", len(route))
	}
	// First two should be existing
	if route[0].PassengerID != "p0" || route[1].PassengerID != "p0" {
		t.Error("existing stops should remain")
	}
	if route[2].Type != models.StopTypePickup || route[2].PassengerID != "p1" {
		t.Error("pickup should be at position 2")
	}
	if route[3].Type != models.StopTypeDropoff || route[3].PassengerID != "p1" {
		t.Error("dropoff should be at position 3")
	}
}

// TestBuildCandidateRoute_InsertInMiddle tests interleaving stops.
func TestBuildCandidateRoute_InsertInMiddle(t *testing.T) {
	existing := []models.Stop{
		{PassengerID: "p0", Type: models.StopTypePickup, Location: models.Location{Lat: 28.55, Lon: 77.10}},
		{PassengerID: "p0", Type: models.StopTypeDropoff, Location: models.Location{Lat: 28.60, Lon: 77.20}},
	}

	req := &models.RideRequest{
		PassengerID: "p1",
		Pickup:      models.Location{Lat: 28.57, Lon: 77.15},
		Drop:        models.Location{Lat: 28.58, Lon: 77.17},
		Seats:       1,
	}

	// Insert pickup at pos 1, dropoff at pos 2 (between existing stops)
	route := buildCandidateRoute(existing, req, 1, 2)

	if len(route) != 4 {
		t.Fatalf("expected 4 stops, got %d", len(route))
	}
	if route[0].PassengerID != "p0" || route[0].Type != models.StopTypePickup {
		t.Error("pos 0 should be p0 pickup")
	}
	if route[1].PassengerID != "p1" || route[1].Type != models.StopTypePickup {
		t.Error("pos 1 should be p1 pickup")
	}
	if route[2].PassengerID != "p1" || route[2].Type != models.StopTypeDropoff {
		t.Error("pos 2 should be p1 dropoff")
	}
	if route[3].PassengerID != "p0" || route[3].Type != models.StopTypeDropoff {
		t.Error("pos 3 should be p0 dropoff")
	}
}

// TestComputeRouteDistance tests distance calculation for a route.
func TestComputeRouteDistance(t *testing.T) {
	route := []models.Stop{
		{Location: models.Location{Lat: 28.5562, Lon: 77.1000}},
		{Location: models.Location{Lat: 28.5700, Lon: 77.1500}},
		{Location: models.Location{Lat: 28.6129, Lon: 77.2295}},
	}

	d := computeRouteDistance(route)
	if d <= 0 {
		t.Errorf("expected positive distance, got %f", d)
	}
}

// TestComputeRouteDistance_Empty handles edge case.
func TestComputeRouteDistance_Empty(t *testing.T) {
	d := computeRouteDistance(nil)
	if d != 0 {
		t.Errorf("expected 0 for empty route, got %f", d)
	}
}

// TestComputePassengerDetour verifies detour calculation for a specific passenger.
func TestComputePassengerDetour(t *testing.T) {
	route := []models.Stop{
		{PassengerID: "p0", Type: models.StopTypePickup, Location: models.Location{Lat: 28.55, Lon: 77.10}},
		{PassengerID: "p1", Type: models.StopTypePickup, Location: models.Location{Lat: 28.57, Lon: 77.15}},
		{PassengerID: "p0", Type: models.StopTypeDropoff, Location: models.Location{Lat: 28.60, Lon: 77.20}},
		{PassengerID: "p1", Type: models.StopTypeDropoff, Location: models.Location{Lat: 28.62, Lon: 77.23}},
	}

	// p1's detour = distance from p1 pickup -> p0 dropoff -> p1 dropoff (riding through p0's drop)
	detour := computePassengerDetour(route, "p1")
	if detour <= 0 {
		t.Errorf("expected positive detour, got %f", detour)
	}

	// p0's detour = distance from p0 pickup -> p1 pickup -> p0 dropoff
	detour0 := computePassengerDetour(route, "p0")
	if detour0 <= 0 {
		t.Errorf("expected positive detour for p0, got %f", detour0)
	}
}

// TestComputeRouteCenter verifies center calculation.
func TestComputeRouteCenter(t *testing.T) {
	route := []models.Stop{
		{Location: models.Location{Lat: 28.00, Lon: 77.00}},
		{Location: models.Location{Lat: 29.00, Lon: 78.00}},
	}
	lat, lon := computeRouteCenter(route)
	if lat != 28.5 || lon != 77.5 {
		t.Errorf("expected (28.5, 77.5), got (%f, %f)", lat, lon)
	}
}

func TestComputeRouteCenter_Empty(t *testing.T) {
	lat, lon := computeRouteCenter(nil)
	if lat != 0 || lon != 0 {
		t.Errorf("expected (0, 0), got (%f, %f)", lat, lon)
	}
}
