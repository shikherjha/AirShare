// Package pricing implements dynamic fare calculation for ride pooling.
//
// Formula:
//
//	fare = base_fare + (personal_distance / total_route_km) * total_cost * occupancy_discount * surge_factor
//
// Where:
//   - personal_distance = direct distance from passenger's pickup to dropoff (Haversine)
//   - total_route_km = total route distance of the shared ride
//   - total_cost = per_km_rate * total_route_km
//   - occupancy_discount = 1 - discount_rate * (num_passengers - 1)
//     e.g., 20% discount per additional passenger
//   - surge_factor = configurable multiplier (1.0 = no surge, 1.5 = 50% surge)
//
// This ensures:
//  1. Passengers who travel longer pay proportionally more.
//  2. Sharing reduces everyone's fare.
//  3. Surge pricing during peak demand.
//
// Complexity: O(1) per fare calculation.
package pricing

import (
	"airshare-backend/internal/config"
	"math"
)

// Calculator computes fares for passengers.
type Calculator struct {
	cfg config.PricingConfig
}

func NewCalculator(cfg config.PricingConfig) *Calculator {
	return &Calculator{cfg: cfg}
}

// CalculateFare computes the fare for a single passenger.
//
// Parameters:
//   - personalDistKm: direct distance from pickup to drop (Haversine)
//   - totalRouteKm: total distance of the shared route
//   - numPassengers: total passengers in the ride (including this one)
//
// Returns the fare in currency units.
func (c *Calculator) CalculateFare(personalDistKm, totalRouteKm float64, numPassengers int) float64 {
	if totalRouteKm <= 0 {
		totalRouteKm = personalDistKm
	}
	if personalDistKm <= 0 {
		return c.cfg.BaseFare
	}

	// Proportion of route used by this passenger.
	proportion := personalDistKm / totalRouteKm
	if proportion > 1.0 {
		proportion = 1.0 // can't pay more than 100%
	}

	// Total operational cost of the route.
	totalCost := c.cfg.PerKmRate * totalRouteKm

	// Occupancy discount: more passengers = cheaper per person.
	// Floor at 0.4 (maximum 60% discount with 4 passengers).
	discount := 1.0 - c.cfg.OccupancyDiscount*float64(numPassengers-1)
	if discount < 0.4 {
		discount = 0.4
	}

	fare := c.cfg.BaseFare + proportion*totalCost*discount*c.cfg.SurgeMultiplier

	// Round to 2 decimal places.
	return math.Round(fare*100) / 100
}

// RecalculateFares computes updated fares for all passengers after a route change.
// Returns a map of passengerID -> new fare.
func (c *Calculator) RecalculateFares(
	passengerDistances map[string]float64, // passengerID -> personal direct distance
	totalRouteKm float64,
	numPassengers int,
) map[string]float64 {
	fares := make(map[string]float64, len(passengerDistances))
	for pid, dist := range passengerDistances {
		fares[pid] = c.CalculateFare(dist, totalRouteKm, numPassengers)
	}
	return fares
}
