# AirShare — Smart Airport Ride Pooling Backend

A high-performance backend system in **Go** that groups airport passengers into shared cabs while optimizing routes, respecting constraints, and providing dynamic pricing.

> **Frontend coming soon** — see `/frontend` directory.

---

## Table of Contents

- [Architecture Overview](#architecture-overview)
- [Algorithm Design](#algorithm-design)
- [Tech Stack](#tech-stack)
- [Database Schema](#database-schema)
- [Concurrency Strategy](#concurrency-strategy)
- [Dynamic Pricing](#dynamic-pricing)
- [API Documentation](#api-documentation)
- [Event-Driven Architecture](#event-driven-architecture-redis-streams)
- [Prometheus Observability](#prometheus-observability)
- [Setup & Run](#setup--run)
- [Testing](#testing)
- [Load Testing](#load-testing)
- [Project Structure](#project-structure)
- [Assumptions](#assumptions)

---

## Architecture Overview

### High-Level Architecture

![Architecture Overview (High-Level)](architecture.png)

### Ride Matching — Sequence Diagram

```mermaid
sequenceDiagram
    autonumber
    participant P as 🟦 Passenger Client
    participant MW as 🟩 Middleware Stack
    participant API as 🟩 API Handler
    participant ME as 🟩 Matching Engine
    participant R_GEO as 🟧 Redis GEO Index
    participant R_STREAM as 🟧 Redis Stream
    participant DB as 🟫 PostgreSQL
    participant PROM as 📊 Prometheus

    note over P, PROM: 🎯 Target: p95 < 300ms | 100+ RPS | Concurrent-safe

    P->>MW: POST /api/v1/rides {pickup, drop, seats, luggage}
    activate MW
    MW->>MW: Rate Limit (Token Bucket 150 RPS)
    MW->>MW: Record request start (Prometheus counter)
    MW->>API: Forward request
    activate API

    API->>API: Validate payload (coords, seats 1-4, luggage 0-4)
    API->>API: Set context timeout = 250ms

    API->>ME: MatchRequest(ctx, request)
    activate ME

    note right of ME: Phase 1: Candidate Discovery (Lock-Free)

    ME->>R_STREAM: XADD "ride.requested" event
    ME->>ME: Haversine(pickup → drop) = directDist
    ME->>ME: maxDetour = max(directDist × 40%, 2km)

    ME->>R_GEO: GEOSEARCH BYRADIUS(pickup, 3km, ASC, COUNT 50)
    R_GEO-->>ME: Nearby ride IDs [R1, R2, ..., RM]

    loop For each candidate ride Ri (M ≤ 50)
        ME->>DB: SELECT ride Ri (status, route, capacity)
        DB-->>ME: Ride state + JSONB route
        ME->>ME: Check: seats + luggage + stops ≤ limits
        ME->>DB: SELECT passengers of Ri
        DB-->>ME: Existing passengers with detour limits

        loop For pickup_pos i in [0, k], dropoff_pos j in [i+1, k+1]
            ME->>ME: Build candidate route (insert pickup@i, drop@j)
            ME->>ME: Haversine: compute new total distance
            ME->>ME: Check new passenger detour ≤ maxDetour
            ME->>ME: Check ALL existing passenger detours ≤ their limits
            ME->>ME: Track minimum addedDistance insertion
        end
    end

    ME->>ME: Select best candidate (min added distance)

    alt ✅ Valid candidate found — Pool into existing ride
        note right of ME: Phase 2: Critical Section (Per-Ride Mutex)
        rect rgb(255, 243, 224)
            note right of ME: 🔐 sync.Mutex per ride (sync.Map lookup)
            ME->>ME: Acquire per-ride Mutex (getRideLock)
            ME->>DB: Re-fetch ride (double-check pattern)
            DB-->>ME: Fresh ride state
            ME->>ME: Re-validate: status=active, seats, luggage
            alt Re-validation passes
                ME->>DB: UPDATE ride (new route, seats, luggage, distance)
                ME->>DB: INSERT passenger (status=matched)
                ME->>R_GEO: GEOADD updated center (lat, lon)
                ME->>R_STREAM: XADD "ride.matched" event
                ME->>PROM: Observe(matching_latency, detour_km)
                PROM-->>ME: ✓
                ME->>ME: Release Mutex
            else Re-validation fails (concurrent modification)
                ME->>ME: Release Mutex → fallback to create new ride
            end
        end
    else ❌ No valid candidate — Create new ride
        ME->>DB: INSERT new ride (route=[pickup, drop])
        ME->>DB: INSERT passenger (status=matched)
        ME->>R_GEO: GEOADD ride center
        ME->>R_STREAM: XADD "ride.created" event
        ME->>PROM: Inc(active_rides), Observe(matching_latency)
        PROM-->>ME: ✓
    end

    ME-->>API: RideResponse {ride_id, passenger_id, detour, stops}
    deactivate ME

    note right of API: Phase 3: Pricing (post-match)

    API->>DB: Fetch ride + all passengers
    DB-->>API: Ride distance, passenger count
    API->>API: fare = base + (personal/total) × cost × discount × surge
    API->>DB: UPDATE passenger SET fare = calculated
    API->>PROM: Observe(ride_fare)

    API-->>MW: 200 OK {ride_id, fare, shared_with, detour}
    deactivate API
    MW->>PROM: Observe(http_request_duration, http_requests_total)
    MW-->>P: JSON Response
    deactivate MW

    note over R_STREAM: 🔄 Background: Worker goroutine consumes via XREADGROUP
```

### Design Patterns Used
- **Repository Pattern**: Separates data access from business logic
- **Event-Driven Architecture**: Redis Streams for decoupled ride lifecycle events
- **Dependency Injection**: All services wired in `main.go`
- **Strategy Pattern**: Distance calculation is pluggable (Haversine / OSRM / Google)
- **Middleware Chain**: Composable HTTP middleware (logging, CORS, Prometheus, rate limiting)
- **Double-Check Locking**: Re-validate constraints after acquiring per-ride lock
- **Observer Pattern**: Prometheus metrics observe system behavior without coupling

---

## Algorithm Design

### Problem Classification
This is a **Dynamic Dial-a-Ride Problem (DARP)** — NP-hard. Exact solutions are infeasible at scale, so we use a **Greedy Insertion Heuristic** inspired by production systems (Uber Pool, Ola Share).

### Greedy Insertion Heuristic

```
For each new ride request:
  1. SPATIAL QUERY: Find active rides within 3km radius     → O(log N + M)
  2. For each candidate ride (M ≈ 10-50):
     For each pickup position i in [0, k]:                   → O(k)
       For each dropoff position j in [i+1, k+1]:            → O(k)
         a. Build candidate route with new stops              → O(k)
         b. Check capacity (seats + luggage)                  → O(1)
         c. Check detour for ALL passengers                   → O(k × P)
         d. Compute added distance                            → O(k)
         e. Track minimum-cost valid insertion
  3. If valid insertion found → assign to ride
  4. Else → create new ride
```

### Complexity Analysis

| Operation | Complexity | Notes |
|-----------|-----------|-------|
| Spatial query (Redis GEO) | O(log N + M) | N = total rides, M = results |
| Insertion evaluation | O(M × k² × k) | k = stops/ride (≤ 8) |
| Distance (Haversine) | O(1) | No network call |
| **Total per request** | **O(log N + M × k³)** | **< 50ms in practice** |

Where: N ≈ 10,000, M ≤ 50, k ≤ 8 → effectively constant-time.

### Why Not Exact Optimization?
- DARP is NP-hard; exact solving for 10k users would exceed 300ms
- Greedy heuristic achieves ~90% of optimal with O(ms) latency
- Good enough for airport pooling (short distances, limited stops)

---

## Tech Stack

| Component | Technology | Rationale |
|-----------|-----------|-----------|
| Language | **Go 1.26** | Native concurrency (goroutines), low latency, no GIL |
| Database | **PostgreSQL 15** | ACID, JSONB for routes, production-grade |
| Cache/Index | **Redis 7** | GEO commands for spatial indexing, O(log N) |
| Event Bus | **Redis Streams** | Ordered log, consumer groups, same Redis instance |
| Monitoring | **Prometheus** | Histograms, counters, gauges; scrapes `/metrics` |
| HTTP | **net/http** (stdlib) | Zero dependencies, Go 1.22+ routing |
| Distance | **Haversine** | O(1), no network dependency. Swappable to OSRM/Google |
| Container | **Docker Compose** | Postgres + Redis + Prometheus in one command |

> **Production upgrade path**: Redis Streams → Apache Kafka for cross-datacenter replay and higher throughput. Add Grafana dashboards on top of Prometheus.

---

## Database Schema

### `rides` table
| Column | Type | Notes |
|--------|------|-------|
| id | UUID (PK) | Auto-generated |
| status | VARCHAR(20) | `active`, `completed`, `cancelled` |
| seats_used | INT | Current seat count |
| seats_capacity | INT | Max seats (default 4) |
| luggage_used | INT | Current luggage count |
| luggage_max | INT | Max luggage (default 4) |
| route | JSONB | Ordered list of stops |
| center_lat / center_lon | DOUBLE | Route center for spatial indexing |
| total_distance | DOUBLE | Current route distance (km) |
| created_at / updated_at | TIMESTAMPTZ | Audit timestamps |

**Indexes**:
- `idx_rides_status` — Filter active rides
- `idx_rides_active_location` — Partial composite index on `(status, center_lat, center_lon)` WHERE `status = 'active'`

### `passengers` table
| Column | Type | Notes |
|--------|------|-------|
| id | UUID (PK) | Auto-generated |
| ride_id | UUID (FK) | References `rides.id` |
| pickup_lat / pickup_lon | DOUBLE | Pickup coordinates |
| drop_lat / drop_lon | DOUBLE | Drop coordinates |
| seats | INT | Seats requested |
| luggage | INT | Luggage units |
| max_detour_km | DOUBLE | Computed max acceptable detour |
| status | VARCHAR(20) | `waiting`, `matched`, `picked_up`, `dropped`, `cancelled` |
| fare | DOUBLE | Computed fare |
| direct_distance | DOUBLE | Direct pickup→drop distance |

**Indexes**: `idx_passengers_ride_id`, `idx_passengers_status`

### `metrics` table
Singleton row for system-wide counters (total requests, matches, cancels).

---

## Concurrency Strategy

### Per-Ride Mutex Locking
```go
// sync.Map stores per-ride mutexes
func (e *Engine) getRideLock(rideID string) *sync.Mutex {
    val, _ := e.rideLocks.LoadOrStore(rideID, &sync.Mutex{})
    return val.(*sync.Mutex)
}
```

**Why this works**:
1. Multiple requests for *different* rides execute in parallel (no contention)
2. Multiple requests for the *same* ride are serialized (prevents double-booking)
3. **Double-check pattern**: Re-validate constraints after acquiring lock
4. No global lock → horizontal scalability

### Race Condition Prevention
- **Problem**: Two concurrent requests try to add passengers to the same ride
- **Solution**: Acquire per-ride mutex → re-fetch ride state → re-validate constraints → update
- **If re-validation fails**: Fallback to creating a new ride

### Rate Limiting
Token-bucket rate limiter at 150 RPS (buffer above the 100 RPS requirement).

### Atomic Metrics
Uses `sync/atomic` for lock-free metric counters.

---

## Dynamic Pricing

### Formula
```
fare = base_fare + (personal_distance / total_route_km) × total_cost × occupancy_discount × surge
```

| Parameter | Default | Description |
|-----------|---------|-------------|
| `base_fare` | ₹50 | Minimum fare |
| `per_km_rate` | ₹15/km | Cost per kilometer |
| `occupancy_discount` | 20% per passenger | More sharing = cheaper |
| `surge_multiplier` | 1.0× | Configurable peak pricing |

### Examples
| Scenario | Direct Dist | Route | Passengers | Surge | Fare |
|----------|------------|-------|-----------|-------|------|
| Solo ride, 10km | 10km | 10km | 1 | 1.0× | ₹200 |
| Shared, 10km personal | 10km | 15km | 2 | 1.0× | ₹170 |
| Peak hour solo | 10km | 10km | 1 | 1.5× | ₹275 |
| 4-rider, 10km | 10km | 10km | 4 | 1.0× | ₹110 |

---

## API Documentation

### Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/v1/rides` | Request a ride (match or create) |
| `GET` | `/api/v1/rides/{id}` | Get ride status and route |
| `POST` | `/api/v1/rides/{id}/cancel` | Cancel a passenger |
| `GET` | `/api/v1/health` | Health check (DB + Redis) |
| `GET` | `/api/v1/metrics` | System performance metrics (JSON) |
| `GET` | `/api/v1/events` | Recent events from Redis Stream |
| `GET` | `/metrics` | **Prometheus** scrape endpoint |

### Swagger UI
After starting the server: **http://localhost:8080/docs/**

### Sample Requests

**Request a ride:**
```bash
curl -X POST http://localhost:8080/api/v1/rides \
  -H "Content-Type: application/json" \
  -d '{
    "passenger_id": "passenger-001",
    "pickup": {"lat": 28.5562, "lon": 77.1000},
    "drop": {"lat": 28.6129, "lon": 77.2295},
    "seats": 1,
    "luggage": 1
  }'
```

**Get ride status:**
```bash
curl http://localhost:8080/api/v1/rides/{ride_id}
```

**Cancel a passenger:**
```bash
curl -X POST http://localhost:8080/api/v1/rides/{ride_id}/cancel \
  -H "Content-Type: application/json" \
  -d '{"passenger_id": "passenger-001"}'
```

---

## Setup & Run

### Prerequisites
- **Go 1.22+**
- **Docker** & **Docker Compose**

### Quick Start

```bash
# 1. Clone the repository
git clone <repo-url>
cd AirShare

# 2. Start Postgres, Redis, and Prometheus
docker-compose up -d

# 3. Run the server
go run cmd/api/main.go

# 4. (Optional) Seed sample data
go run scripts/seed/main.go

# 5. (Optional) Run load test
go run scripts/loadtest/main.go -n 1000 -c 100

# 6. View Prometheus dashboard
# Open http://localhost:9090 → query 'airshare_matching_latency_ms'
```

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SERVER_PORT` | 8080 | HTTP server port |
| `DB_HOST` | localhost | PostgreSQL host |
| `DB_PORT` | 5432 | PostgreSQL port |
| `DB_USER` | airshare | PostgreSQL user |
| `DB_PASSWORD` | password | PostgreSQL password |
| `DB_NAME` | airshare_db | Database name |
| `REDIS_ADDR` | localhost:6379 | Redis address |
| `MATCHING_SEARCH_RADIUS_KM` | 3.0 | Spatial search radius |
| `MATCHING_MAX_SEATS` | 4 | Max passengers per ride |
| `MATCHING_MAX_DETOUR_PERCENT` | 40.0 | Max detour as % of direct |
| `PRICING_BASE_FARE` | 50.0 | Base fare (₹) |
| `PRICING_SURGE_MULTIPLIER` | 1.0 | Surge pricing multiplier |

---

## Testing

```bash
# Run all unit tests
go test ./... -v

# Run with race detector (validates concurrency safety)
go test ./... -race

# Run benchmarks
go test ./pkg/geo -bench=. -benchmem
go test ./internal/pricing -bench=. -benchmem
```

---

## Load Testing

```bash
# Default: 1000 requests, 100 concurrent
go run scripts/loadtest/main.go

# Custom:
go run scripts/loadtest/main.go -n 10000 -c 100 -url http://localhost:8080
```

**Expected output:**
```
========================================
  LOAD TEST RESULTS
========================================
  RPS:           ~150+ req/s
  P95 latency:   <300ms
  ✅ P95 < 300ms: PASS
  ✅ RPS >= 100: PASS
========================================
```

---

## Project Structure

```
AirShare/
├── cmd/
│   └── api/
│       └── main.go              # Entry point: wires everything together
├── internal/
│   ├── api/
│   │   ├── handlers.go          # HTTP route handlers
│   │   └── middleware.go         # Logging, CORS, Prometheus MW, rate limiting
│   ├── config/
│   │   └── config.go            # Environment-based configuration
│   ├── database/
│   │   ├── database.go          # PostgreSQL connection + migrations
│   │   └── redis.go             # Redis connection
│   ├── events/
│   │   └── stream.go            # ★ Redis Streams event bus (publish/consume)
│   ├── matching/
│   │   ├── engine.go            # Greedy Insertion Heuristic (core)
│   │   └── engine_test.go       # Unit tests for matching logic
│   ├── metrics/
│   │   └── prometheus.go        # ★ Prometheus counters, histograms, gauges
│   ├── models/
│   │   └── models.go            # Domain models + DTOs
│   ├── pricing/
│   │   ├── calculator.go        # Dynamic pricing engine
│   │   └── calculator_test.go   # Pricing tests
│   ├── repository/
│   │   ├── ride_repo.go         # PostgreSQL ride CRUD
│   │   └── passenger_repo.go    # PostgreSQL passenger CRUD
│   └── spatial/
│       └── index.go             # Redis GEO spatial index
├── pkg/
│   └── geo/
│       ├── haversine.go         # Haversine distance formula
│       └── haversine_test.go    # Distance tests + benchmarks
├── scripts/
│   ├── loadtest/
│   │   └── main.go              # Load testing tool
│   └── seed/
│       └── main.go              # Sample data seeder
├── docs/
│   ├── openapi.yaml             # OpenAPI 3.0 specification
│   └── index.html               # Swagger UI
├── frontend/
│   └── README.md                # Frontend coming soon
├── docker-compose.yml           # Postgres + Redis + Prometheus
├── prometheus.yml               # ★ Prometheus scrape config
├── go.mod
├── go.sum
└── README.md                    # This file
```

---

## Assumptions

1. **Airport context**: All rides originate from or go to airport areas. Distances are short (< 50km), making Haversine sufficiently accurate.
2. **Cab supply**: Cabs are assumed available. The system focuses on *passenger grouping*, not driver assignment.
3. **Luggage**: Modeled as integer units (0-4). Each unit represents one standard bag.
4. **Detour tolerance**: Computed as a percentage of direct distance (default 40%), with a minimum of 2km.
5. **Stateless matching**: Each request is independently matched. No batch optimization window is used for simplicity.
6. **Single airport**: No multi-airport sharding. Can be added by partitioning by `airport_id`.
7. **No authentication**: Auth is omitted for the assignment scope. In production, use JWT/OAuth2.

---

## Event-Driven Architecture (Redis Streams)

Every ride lifecycle transition emits an event to `airshare:events` Redis Stream:

| Event | Trigger | Data |
|-------|---------|------|
| `ride.requested` | New ride request received | Pickup/drop coords, seats, luggage |
| `ride.matched` | Passenger pooled into existing ride | Added distance, total distance, seats used |
| `ride.created` | New ride created (no match) | Direct distance, seats, luggage |
| `ride.cancelled` | Passenger cancellation | Fare refund, remaining stops |
| `ride.completed` | Ride finished | (Future) |

**Consumer group**: `airshare-workers` with background worker goroutine.

**View recent events**: `GET /api/v1/events` returns last 50 events.

---

## Prometheus Observability

**Scrape endpoint**: `GET /metrics` (Prometheus format)

| Metric | Type | Description |
|--------|------|-------------|
| `airshare_http_requests_total` | Counter | HTTP requests by method/path/status |
| `airshare_http_request_duration_ms` | Histogram | HTTP latency distribution |
| `airshare_matching_latency_ms` | Histogram | Matching engine latency (buckets: 1-500ms) |
| `airshare_matching_total` | Counter | Match results: `matched` / `new_ride` / `failed` |
| `airshare_matching_failures_total` | Counter | Total matching errors |
| `airshare_active_rides` | Gauge | Current active ride count |
| `airshare_cancellations_total` | Counter | Total cancellations |
| `airshare_ride_detour_km` | Histogram | Detour distance distribution |
| `airshare_ride_fare` | Histogram | Fare distribution |
| `airshare_events_published_total` | Counter | Events published by type |

**Prometheus UI**: http://localhost:9090 (after `docker-compose up -d`)

**Example queries**:
```promql
# P95 matching latency
histogram_quantile(0.95, rate(airshare_matching_latency_ms_bucket[5m]))

# Match success rate
rate(airshare_matching_total{result="matched"}[5m]) /
  rate(airshare_matching_total[5m]) * 100

# Requests per second
rate(airshare_http_requests_total[1m])
```

---

## Production Enhancements (Not Implemented)

- **OSRM/Google Distance Matrix**: Replace Haversine for road-network accuracy
- **Apache Kafka**: Replace Redis Streams for cross-datacenter replay and higher throughput
- **Grafana dashboards**: On top of Prometheus for visual monitoring
- **Redis distributed locks** (Redlock): For multi-instance deployment
- **H3 hexagonal indexing**: For more efficient spatial bucketing
- **2-opt local search**: Post-insertion route optimization (5-10% improvement)
- **WebSocket notifications**: Real-time ride updates to passengers
- **Authentication + authorization**: JWT-based user identity
