package database

import (
	"database/sql"
	"fmt"
	"log"

	"airshare-backend/internal/config"

	_ "github.com/lib/pq"
)

// New creates a new database connection pool.
func New(cfg config.DatabaseConfig) (*sql.DB, error) {
	db, err := sql.Open("postgres", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	log.Println("[DB] Connected to PostgreSQL")
	return db, nil
}

// RunMigrations creates all required tables if they don't exist.
// In production, use a migration tool like golang-migrate.
func RunMigrations(db *sql.DB) error {
	schema := `
	-- Rides table: each row = one shared cab
	CREATE TABLE IF NOT EXISTS rides (
		id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		status        VARCHAR(20) NOT NULL DEFAULT 'active',
		seats_used    INT NOT NULL DEFAULT 0,
		seats_capacity INT NOT NULL DEFAULT 4,
		luggage_used  INT NOT NULL DEFAULT 0,
		luggage_max   INT NOT NULL DEFAULT 4,
		route         JSONB NOT NULL DEFAULT '[]',
		center_lat    DOUBLE PRECISION NOT NULL DEFAULT 0,
		center_lon    DOUBLE PRECISION NOT NULL DEFAULT 0,
		total_distance DOUBLE PRECISION NOT NULL DEFAULT 0,
		created_at    TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
		updated_at    TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);

	-- Index on status for filtering active rides
	CREATE INDEX IF NOT EXISTS idx_rides_status ON rides(status);

	-- Composite index for spatial queries on active rides
	CREATE INDEX IF NOT EXISTS idx_rides_active_location ON rides(status, center_lat, center_lon)
		WHERE status = 'active';

	-- Passengers table: each row = one booking
	CREATE TABLE IF NOT EXISTS passengers (
		id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		ride_id         UUID REFERENCES rides(id),
		pickup_lat      DOUBLE PRECISION NOT NULL,
		pickup_lon      DOUBLE PRECISION NOT NULL,
		drop_lat        DOUBLE PRECISION NOT NULL,
		drop_lon        DOUBLE PRECISION NOT NULL,
		seats           INT NOT NULL DEFAULT 1,
		luggage         INT NOT NULL DEFAULT 0,
		max_detour_km   DOUBLE PRECISION NOT NULL DEFAULT 5.0,
		status          VARCHAR(20) NOT NULL DEFAULT 'waiting',
		fare            DOUBLE PRECISION NOT NULL DEFAULT 0,
		direct_distance DOUBLE PRECISION NOT NULL DEFAULT 0,
		request_time    TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);

	-- Index on ride_id for joins
	CREATE INDEX IF NOT EXISTS idx_passengers_ride_id ON passengers(ride_id);

	-- Index on status for filtering
	CREATE INDEX IF NOT EXISTS idx_passengers_status ON passengers(status);

	-- Metrics table: stores system-wide counters (optional, for dashboard)
	CREATE TABLE IF NOT EXISTS metrics (
		id              SERIAL PRIMARY KEY,
		total_requests  BIGINT NOT NULL DEFAULT 0,
		total_matches   BIGINT NOT NULL DEFAULT 0,
		total_cancels   BIGINT NOT NULL DEFAULT 0,
		total_new_rides BIGINT NOT NULL DEFAULT 0,
		updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);

	-- Seed metrics row if not exists
	INSERT INTO metrics (id, total_requests, total_matches, total_cancels, total_new_rides)
	VALUES (1, 0, 0, 0, 0)
	ON CONFLICT (id) DO NOTHING;
	`

	_, err := db.Exec(schema)
	if err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	log.Println("[DB] Migrations completed successfully")
	return nil
}
