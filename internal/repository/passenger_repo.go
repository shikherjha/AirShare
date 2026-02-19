package repository

import (
	"context"
	"database/sql"
	"fmt"

	"airshare-backend/internal/models"
)

// PassengerRepository handles passenger persistence in PostgreSQL.
type PassengerRepository struct {
	db *sql.DB
}

func NewPassengerRepository(db *sql.DB) *PassengerRepository {
	return &PassengerRepository{db: db}
}

// Create inserts a new passenger record.
func (r *PassengerRepository) Create(ctx context.Context, p *models.Passenger) error {
	query := `
		INSERT INTO passengers (ride_id, pickup_lat, pickup_lon, drop_lat, drop_lon,
								seats, luggage, max_detour_km, status, fare, direct_distance)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, request_time`

	return r.db.QueryRowContext(ctx, query,
		p.RideID, p.PickupLat, p.PickupLon, p.DropLat, p.DropLon,
		p.Seats, p.Luggage, p.MaxDetourKm, p.Status, p.Fare, p.DirectDistance,
	).Scan(&p.ID, &p.RequestTime)
}

// GetByID fetches a passenger by ID.
func (r *PassengerRepository) GetByID(ctx context.Context, id string) (*models.Passenger, error) {
	query := `
		SELECT id, ride_id, pickup_lat, pickup_lon, drop_lat, drop_lon,
			   seats, luggage, max_detour_km, status, fare, direct_distance, request_time
		FROM passengers WHERE id = $1`

	p := &models.Passenger{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&p.ID, &p.RideID, &p.PickupLat, &p.PickupLon, &p.DropLat, &p.DropLon,
		&p.Seats, &p.Luggage, &p.MaxDetourKm, &p.Status, &p.Fare, &p.DirectDistance,
		&p.RequestTime,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// UpdateStatus updates a passenger's status and optionally their ride assignment.
func (r *PassengerRepository) UpdateStatus(ctx context.Context, id string, status models.PassengerStatus, rideID *string) error {
	query := `UPDATE passengers SET status = $1, ride_id = $2 WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, status, rideID, id)
	return err
}

// UpdateFare updates the fare for a passenger.
func (r *PassengerRepository) UpdateFare(ctx context.Context, id string, fare float64) error {
	query := `UPDATE passengers SET fare = $1 WHERE id = $2`
	_, err := r.db.ExecContext(ctx, query, fare, id)
	return err
}

// GetByRideID fetches all passengers assigned to a ride.
func (r *PassengerRepository) GetByRideID(ctx context.Context, rideID string) ([]*models.Passenger, error) {
	query := `
		SELECT id, ride_id, pickup_lat, pickup_lon, drop_lat, drop_lon,
			   seats, luggage, max_detour_km, status, fare, direct_distance, request_time
		FROM passengers
		WHERE ride_id = $1 AND status NOT IN ('cancelled', 'dropped')`

	rows, err := r.db.QueryContext(ctx, query, rideID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var passengers []*models.Passenger
	for rows.Next() {
		p := &models.Passenger{}
		if err := rows.Scan(
			&p.ID, &p.RideID, &p.PickupLat, &p.PickupLon, &p.DropLat, &p.DropLon,
			&p.Seats, &p.Luggage, &p.MaxDetourKm, &p.Status, &p.Fare, &p.DirectDistance,
			&p.RequestTime,
		); err != nil {
			return nil, err
		}
		passengers = append(passengers, p)
	}
	return passengers, rows.Err()
}

// CountByStatus counts passengers in a given status.
func (r *PassengerRepository) CountByStatus(ctx context.Context, status models.PassengerStatus) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM passengers WHERE status = $1`, status).Scan(&count)
	return count, err
}

// CountTotal counts all passengers.
func (r *PassengerRepository) CountTotal(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM passengers`).Scan(&count)
	return count, err
}

// IncrementMetric atomically increments a metric counter.
func IncrementMetric(db *sql.DB, column string) error {
	query := fmt.Sprintf(`UPDATE metrics SET %s = %s + 1, updated_at = NOW() WHERE id = 1`, column, column)
	_, err := db.Exec(query)
	return err
}
