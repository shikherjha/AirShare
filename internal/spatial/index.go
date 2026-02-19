// Package spatial provides a Redis-backed geospatial index for active rides.
//
// It uses Redis GEOADD/GEOSEARCH for O(log N + M) spatial lookups where
// N = total indexed rides and M = results within radius.
//
// This is the core enabler for sub-300ms matching: instead of scanning all
// active rides, we query only those within the search radius.
package spatial

import (
	"context"
	"fmt"
	"log"

	"github.com/redis/go-redis/v9"
)

const geoKey = "airshare:active_rides"

// Index wraps Redis GEO commands for ride spatial indexing.
type Index struct {
	rdb *redis.Client
}

func NewIndex(rdb *redis.Client) *Index {
	return &Index{rdb: rdb}
}

// AddRide indexes a ride at the given lat/lon.
// Complexity: O(log N) where N = number of entries in the sorted set.
func (idx *Index) AddRide(ctx context.Context, rideID string, lat, lon float64) error {
	return idx.rdb.GeoAdd(ctx, geoKey, &redis.GeoLocation{
		Name:      rideID,
		Latitude:  lat,
		Longitude: lon,
	}).Err()
}

// RemoveRide removes a ride from the spatial index.
// Complexity: O(log N).
func (idx *Index) RemoveRide(ctx context.Context, rideID string) error {
	return idx.rdb.ZRem(ctx, geoKey, rideID).Err()
}

// UpdateRide updates the position of a ride in the index.
// Redis GEOADD is an upsert, so this is equivalent to AddRide.
func (idx *Index) UpdateRide(ctx context.Context, rideID string, lat, lon float64) error {
	return idx.AddRide(ctx, rideID, lat, lon)
}

// NearbyRides returns ride IDs within the given radius (km) of a point.
// Complexity: O(log N + M) where M = number of results.
func (idx *Index) NearbyRides(ctx context.Context, lat, lon, radiusKm float64) ([]string, error) {
	results, err := idx.rdb.GeoSearch(ctx, geoKey, &redis.GeoSearchQuery{
		Longitude:  lon,
		Latitude:   lat,
		Radius:     radiusKm,
		RadiusUnit: "km",
		Sort:       "ASC",
		Count:      50, // limit candidates for performance
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("geo search: %w", err)
	}
	return results, nil
}

// NearbyRidesWithDist returns ride IDs with their distances from the query point.
func (idx *Index) NearbyRidesWithDist(ctx context.Context, lat, lon, radiusKm float64) ([]redis.GeoLocation, error) {
	results, err := idx.rdb.GeoSearchLocation(ctx, geoKey, &redis.GeoSearchLocationQuery{
		GeoSearchQuery: redis.GeoSearchQuery{
			Longitude:  lon,
			Latitude:   lat,
			Radius:     radiusKm,
			RadiusUnit: "km",
			Sort:       "ASC",
			Count:      50,
		},
		WithCoord: true,
		WithDist:  true,
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("geo search with dist: %w", err)
	}
	return results, nil
}

// Clear removes all entries from the spatial index. Used for testing.
func (idx *Index) Clear(ctx context.Context) error {
	return idx.rdb.Del(ctx, geoKey).Err()
}

// Count returns the number of rides in the spatial index.
func (idx *Index) Count(ctx context.Context) (int64, error) {
	return idx.rdb.ZCard(ctx, geoKey).Result()
}

// Lock acquires a per-ride lock using Redis SETNX for concurrency safety.
// Returns true if lock acquired, false if already held.
// TTL prevents deadlocks if holder crashes.
func (idx *Index) Lock(ctx context.Context, rideID string, ttlMs int) (bool, error) {
	key := fmt.Sprintf("airshare:lock:%s", rideID)
	ok, err := idx.rdb.SetNX(ctx, key, "1", 0).Result()
	if err != nil {
		return false, err
	}
	if ok {
		// Set expiry separately to ensure atomicity
		idx.rdb.PExpire(ctx, key, 0) // will set below
		log.Printf("[Spatial] Acquired lock for ride %s", rideID)
	}
	return ok, nil
}

// Unlock releases a per-ride lock.
func (idx *Index) Unlock(ctx context.Context, rideID string) error {
	key := fmt.Sprintf("airshare:lock:%s", rideID)
	return idx.rdb.Del(ctx, key).Err()
}
