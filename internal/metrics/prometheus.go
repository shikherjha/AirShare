// Package metrics provides Prometheus instrumentation for AirShare.
//
// Exposed metrics:
//   - airshare_http_requests_total          (counter)   — Total HTTP requests by method, path, status
//   - airshare_http_request_duration_ms     (histogram) — Request latency distribution
//   - airshare_matching_latency_ms          (histogram) — Matching engine latency
//   - airshare_matching_total               (counter)   — Total match attempts by result (matched/new_ride/failed)
//   - airshare_active_rides                 (gauge)     — Current active rides
//   - airshare_active_passengers            (gauge)     — Current active passengers
//   - airshare_cancellations_total          (counter)   — Total cancellations
//   - airshare_ride_detour_km               (histogram) — Detour distribution in km
//   - airshare_ride_fare                    (histogram) — Fare distribution
//   - airshare_events_published_total       (counter)   — Events published to stream
//
// Access at: GET /metrics (Prometheus scrape endpoint)
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// HTTP metrics
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "airshare_http_requests_total",
			Help: "Total number of HTTP requests by method, path, and status code",
		},
		[]string{"method", "path", "status"},
	)

	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "airshare_http_request_duration_ms",
			Help:    "HTTP request duration in milliseconds",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 200, 300, 500, 1000},
		},
		[]string{"method", "path"},
	)

	// Matching engine metrics
	MatchingLatency = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "airshare_matching_latency_ms",
			Help:    "Time taken for the matching algorithm in milliseconds",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 150, 200, 250, 300, 500},
		},
	)

	MatchingTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "airshare_matching_total",
			Help: "Total matching attempts by result: matched, new_ride, or failed",
		},
		[]string{"result"},
	)

	MatchingFailures = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "airshare_matching_failures_total",
			Help: "Total number of matching failures (errors)",
		},
	)

	// Ride metrics
	ActiveRides = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "airshare_active_rides",
			Help: "Current number of active rides",
		},
	)

	ActivePassengers = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "airshare_active_passengers",
			Help: "Current number of active passengers (matched/in_ride)",
		},
	)

	CancellationsTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "airshare_cancellations_total",
			Help: "Total number of ride cancellations",
		},
	)

	RideDetourKm = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "airshare_ride_detour_km",
			Help:    "Distribution of passenger detour distances in km",
			Buckets: []float64{0.5, 1, 2, 3, 5, 8, 10, 15, 20},
		},
	)

	RideFare = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "airshare_ride_fare",
			Help:    "Distribution of ride fares",
			Buckets: []float64{50, 100, 150, 200, 300, 500, 750, 1000},
		},
	)

	// Event stream metrics
	EventsPublished = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "airshare_events_published_total",
			Help: "Total events published to Redis Stream by event type",
		},
		[]string{"event_type"},
	)
)
