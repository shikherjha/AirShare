// Package geo provides geographic distance calculation utilities.
//
// Complexity Analysis:
//   - Haversine: O(1) time and space per call.
//   - RouteDistance: O(n) where n = number of stops.
//
// For production, Haversine can be swapped with OSRM/Google Distance Matrix
// for road-network accuracy. Haversine is sufficient for airport pooling
// where distances are short and straight-line approximation is acceptable.
package geo

import "math"

const earthRadiusKm = 6371.0

// Haversine computes the great-circle distance (km) between two lat/lon points.
// Time complexity: O(1). Space complexity: O(1).
func Haversine(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*
			math.Sin(dLon/2)*math.Sin(dLon/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

func toRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

// RouteDistance computes total distance of a sequence of lat/lon pairs.
// Time complexity: O(n) where n = len(lats).
func RouteDistance(lats, lons []float64) float64 {
	if len(lats) < 2 {
		return 0
	}
	total := 0.0
	for i := 1; i < len(lats); i++ {
		total += Haversine(lats[i-1], lons[i-1], lats[i], lons[i])
	}
	return total
}
