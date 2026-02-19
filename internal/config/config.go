package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration.
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Matching MatchingConfig
	Pricing  PricingConfig
}

type ServerConfig struct {
	Port         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type MatchingConfig struct {
	SearchRadiusKm   float64 // radius to search for candidate rides
	MaxSeatsPerRide  int     // max passengers per shared ride
	MaxLuggagePerRide int    // max luggage units per ride
	MaxDetourPercent float64 // max allowed detour as % of direct distance
	MaxStopsPerRide  int     // max pickup+dropoff stops per ride
}

type PricingConfig struct {
	BaseFare          float64 // base fare in currency
	PerKmRate         float64 // per km rate
	OccupancyDiscount float64 // discount factor per additional passenger (e.g., 0.20 = 20%)
	SurgeMultiplier   float64 // current surge pricing multiplier
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		Server: ServerConfig{
			Port:         getEnv("SERVER_PORT", "8080"),
			ReadTimeout:  time.Duration(getEnvInt("SERVER_READ_TIMEOUT_MS", 5000)) * time.Millisecond,
			WriteTimeout: time.Duration(getEnvInt("SERVER_WRITE_TIMEOUT_MS", 10000)) * time.Millisecond,
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "airshare"),
			Password: getEnv("DB_PASSWORD", "password"),
			DBName:   getEnv("DB_NAME", "airshare_db"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getEnvInt("REDIS_DB", 0),
		},
		Matching: MatchingConfig{
			SearchRadiusKm:    getEnvFloat("MATCHING_SEARCH_RADIUS_KM", 3.0),
			MaxSeatsPerRide:   getEnvInt("MATCHING_MAX_SEATS", 4),
			MaxLuggagePerRide: getEnvInt("MATCHING_MAX_LUGGAGE", 4),
			MaxDetourPercent:  getEnvFloat("MATCHING_MAX_DETOUR_PERCENT", 40.0),
			MaxStopsPerRide:   getEnvInt("MATCHING_MAX_STOPS", 8),
		},
		Pricing: PricingConfig{
			BaseFare:          getEnvFloat("PRICING_BASE_FARE", 50.0),
			PerKmRate:         getEnvFloat("PRICING_PER_KM_RATE", 15.0),
			OccupancyDiscount: getEnvFloat("PRICING_OCCUPANCY_DISCOUNT", 0.20),
			SurgeMultiplier:   getEnvFloat("PRICING_SURGE_MULTIPLIER", 1.0),
		},
	}
}

// DSN returns the PostgreSQL connection string.
func (d DatabaseConfig) DSN() string {
	return "host=" + d.Host +
		" port=" + d.Port +
		" user=" + d.User +
		" password=" + d.Password +
		" dbname=" + d.DBName +
		" sslmode=" + d.SSLMode
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}
