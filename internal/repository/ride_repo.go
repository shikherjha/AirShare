package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"airshare-backend/internal/models"
)

// RideRepository handles ride persistence in PostgreSQL.
type RideRepository struct {
	db *sql.DB
}

func NewRideRepository(db *sql.DB) *RideRepository {
	return &RideRepository{db: db}
}

// Create inserts a new ride and returns its generated ID.
func (r *RideRepository) Create(ctx context.Context, ride *models.Ride) error {
	routeJSON, err := json.Marshal(ride.Route)
	if err != nil {
		return fmt.Errorf("marshal route: %w", err)
	}

	query := `
		INSERT INTO rides (status, seats_used, seats_capacity, luggage_used, luggage_max,
						   route, center_lat, center_lon, total_distance)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`

	return r.db.QueryRowContext(ctx, query,
		ride.Status, ride.SeatsUsed, ride.SeatsCapacity,
		ride.LuggageUsed, ride.LuggageMax,
		routeJSON, ride.CenterLat, ride.CenterLon, ride.TotalDistance,
	).Scan(&ride.ID, &ride.CreatedAt, &ride.UpdatedAt)
}

// GetByID fetches a ride by ID.
func (r *RideRepository) GetByID(ctx context.Context, id string) (*models.Ride, error) {
	query := `
		SELECT id, status, seats_used, seats_capacity, luggage_used, luggage_max,
			   route, center_lat, center_lon, total_distance, created_at, updated_at
		FROM rides WHERE id = $1`

	ride := &models.Ride{}
	var routeJSON []byte
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&ride.ID, &ride.Status, &ride.SeatsUsed, &ride.SeatsCapacity,
		&ride.LuggageUsed, &ride.LuggageMax,
		&routeJSON, &ride.CenterLat, &ride.CenterLon,
		&ride.TotalDistance, &ride.CreatedAt, &ride.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(routeJSON, &ride.Route); err != nil {
		return nil, fmt.Errorf("unmarshal route: %w", err)
	}
	return ride, nil
}

// Update persists changes to a ride (route, seats, distance, etc.).
func (r *RideRepository) Update(ctx context.Context, ride *models.Ride) error {
	routeJSON, err := json.Marshal(ride.Route)
	if err != nil {
		return fmt.Errorf("marshal route: %w", err)
	}

	query := `
		UPDATE rides
		SET status = $1, seats_used = $2, luggage_used = $3,
			route = $4, center_lat = $5, center_lon = $6,
			total_distance = $7, updated_at = NOW()
		WHERE id = $8`

	_, err = r.db.ExecContext(ctx, query,
		ride.Status, ride.SeatsUsed, ride.LuggageUsed,
		routeJSON, ride.CenterLat, ride.CenterLon,
		ride.TotalDistance, ride.ID,
	)
	return err
}

// GetActiveRides retrieves all rides with status 'active'.
// For large-scale, this should be replaced with a spatial query.
func (r *RideRepository) GetActiveRides(ctx context.Context) ([]*models.Ride, error) {
	query := `
		SELECT id, status, seats_used, seats_capacity, luggage_used, luggage_max,
			   route, center_lat, center_lon, total_distance, created_at, updated_at
		FROM rides
		WHERE status = 'active'
		ORDER BY created_at DESC
		LIMIT 500`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rides []*models.Ride
	for rows.Next() {
		ride := &models.Ride{}
		var routeJSON []byte
		if err := rows.Scan(
			&ride.ID, &ride.Status, &ride.SeatsUsed, &ride.SeatsCapacity,
			&ride.LuggageUsed, &ride.LuggageMax,
			&routeJSON, &ride.CenterLat, &ride.CenterLon,
			&ride.TotalDistance, &ride.CreatedAt, &ride.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(routeJSON, &ride.Route); err != nil {
			return nil, fmt.Errorf("unmarshal route: %w", err)
		}
		rides = append(rides, ride)
	}
	return rides, rows.Err()
}

// CountActiveRides returns how many rides are currently active.
func (r *RideRepository) CountActiveRides(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rides WHERE status = 'active'`).Scan(&count)
	return count, err
}

// GetRidesByTimeRange fetches rides created in a time range (for metrics).
func (r *RideRepository) GetRidesByTimeRange(ctx context.Context, start, end time.Time) ([]*models.Ride, error) {
	query := `
		SELECT id, status, seats_used, seats_capacity, luggage_used, luggage_max,
			   route, center_lat, center_lon, total_distance, created_at, updated_at
		FROM rides
		WHERE created_at BETWEEN $1 AND $2
		ORDER BY created_at DESC`

	rows, err := r.db.QueryContext(ctx, query, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rides []*models.Ride
	for rows.Next() {
		ride := &models.Ride{}
		var routeJSON []byte
		if err := rows.Scan(
			&ride.ID, &ride.Status, &ride.SeatsUsed, &ride.SeatsCapacity,
			&ride.LuggageUsed, &ride.LuggageMax,
			&routeJSON, &ride.CenterLat, &ride.CenterLon,
			&ride.TotalDistance, &ride.CreatedAt, &ride.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(routeJSON, &ride.Route); err != nil {
			return nil, fmt.Errorf("unmarshal route: %w", err)
		}
		rides = append(rides, ride)
	}
	return rides, rows.Err()
}
