package main

import (
	"context"
	"log"
	"net/http"

	"airshare-backend/internal/api"
	"airshare-backend/internal/config"
	"airshare-backend/internal/database"
	"airshare-backend/internal/events"
	"airshare-backend/internal/matching"
	"airshare-backend/internal/pricing"
	"airshare-backend/internal/repository"
	"airshare-backend/internal/spatial"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	log.Println("========================================")
	log.Println("  AirShare - Smart Airport Ride Pooling")
	log.Println("========================================")

	// 1. Load configuration.
	cfg := config.Load()
	log.Printf("[Config] Server port: %s", cfg.Server.Port)

	// 2. Connect to PostgreSQL.
	db, err := database.New(cfg.Database)
	if err != nil {
		log.Fatalf("[FATAL] Database connection failed: %v", err)
	}
	defer db.Close()

	// 3. Run migrations.
	if err := database.RunMigrations(db); err != nil {
		log.Fatalf("[FATAL] Migration failed: %v", err)
	}

	// 4. Connect to Redis.
	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		log.Fatalf("[FATAL] Redis connection failed: %v", err)
	}
	defer rdb.Close()

	// 5. Initialize repositories.
	rideRepo := repository.NewRideRepository(db)
	passRepo := repository.NewPassengerRepository(db)

	// 6. Initialize spatial index.
	spatialIdx := spatial.NewIndex(rdb)

	// 7. Initialize Redis Streams event bus.
	eventStream := events.NewStream(rdb)
	ctx := context.Background()
	if err := eventStream.Init(ctx); err != nil {
		log.Printf("[WARN] Event stream init failed (non-fatal): %v", err)
	}

	// Start event worker (background goroutine consuming events).
	workerCtx, workerCancel := context.WithCancel(ctx)
	defer workerCancel()
	eventStream.StartWorker(workerCtx, "worker-1")

	// 8. Initialize matching engine with event stream.
	engine := matching.NewEngine(cfg.Matching, rideRepo, passRepo, spatialIdx, eventStream, db)

	// 9. Initialize pricing calculator.
	pricer := pricing.NewCalculator(cfg.Pricing)

	// 10. Set up HTTP handlers.
	handler := api.NewHandler(engine, pricer, rideRepo, passRepo, spatialIdx, eventStream, db)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// 11. Register Prometheus metrics endpoint.
	mux.Handle("GET /metrics", promhttp.Handler())

	// 12. Apply middleware stack.
	rateLimiter := api.NewRateLimiter(150) // 150 RPS limit (buffer above 100 req)
	var finalHandler http.Handler = mux
	finalHandler = api.RateLimitMiddleware(rateLimiter)(finalHandler)
	finalHandler = api.PrometheusMiddleware(finalHandler)
	finalHandler = api.CORSMiddleware(finalHandler)
	finalHandler = api.LoggingMiddleware(finalHandler)

	// Serve Swagger UI static files.
	mux.Handle("GET /docs/", http.StripPrefix("/docs/", http.FileServer(http.Dir("docs"))))

	// 13. Start server.
	server := &http.Server{
		Addr:         ":" + cfg.Server.Port,
		Handler:      finalHandler,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	log.Printf("[Server] Starting on http://localhost:%s", cfg.Server.Port)
	log.Println("[Server] Endpoints:")
	log.Println("  POST /api/v1/rides          - Request a ride")
	log.Println("  GET  /api/v1/rides/{id}     - Get ride status")
	log.Println("  POST /api/v1/rides/{id}/cancel - Cancel a ride")
	log.Println("  GET  /api/v1/health         - Health check")
	log.Println("  GET  /api/v1/metrics        - System metrics (JSON)")
	log.Println("  GET  /api/v1/events         - Recent events (Redis Stream)")
	log.Println("  GET  /metrics               - Prometheus metrics (scrape)")
	log.Println("  GET  /docs/                 - Swagger UI")
	log.Println("========================================")

	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("[FATAL] Server failed: %v", err)
	}
}
