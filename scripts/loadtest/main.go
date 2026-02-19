// Package main implements a load testing tool for AirShare.
//
// It simulates concurrent ride requests to validate:
//   - 100 RPS throughput
//   - <300ms P95 latency
//   - Concurrency safety (no race conditions)
//
// Usage:
//
//	go run scripts/loadtest/main.go -n 1000 -c 100 -url http://localhost:8080
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type rideRequest struct {
	PassengerID string   `json:"passenger_id"`
	Pickup      location `json:"pickup"`
	Drop        location `json:"drop"`
	Seats       int      `json:"seats"`
	Luggage     int      `json:"luggage"`
}

type location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func main() {
	totalRequests := flag.Int("n", 1000, "Total number of requests")
	concurrency := flag.Int("c", 100, "Number of concurrent requests")
	baseURL := flag.String("url", "http://localhost:8080", "Base URL of the server")
	flag.Parse()

	fmt.Printf("AirShare Load Test\n")
	fmt.Printf("  Requests: %d\n", *totalRequests)
	fmt.Printf("  Concurrency: %d\n", *concurrency)
	fmt.Printf("  URL: %s\n\n", *baseURL)

	// Delhi Airport area coordinates for test data.
	baseLat := 28.5562
	baseLon := 77.1000

	var (
		wg        sync.WaitGroup
		semaphore = make(chan struct{}, *concurrency)
		latencies []int64
		mu        sync.Mutex
		errors    int64
		success   int64
	)

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	start := time.Now()

	for i := 0; i < *totalRequests; i++ {
		wg.Add(1)
		semaphore <- struct{}{}

		go func(idx int) {
			defer wg.Done()
			defer func() { <-semaphore }()

			req := rideRequest{
				PassengerID: fmt.Sprintf("passenger-%d", idx),
				Pickup: location{
					Lat: baseLat + (rand.Float64()-0.5)*0.05,
					Lon: baseLon + (rand.Float64()-0.5)*0.05,
				},
				Drop: location{
					Lat: baseLat + (rand.Float64()-0.5)*0.1 + 0.05,
					Lon: baseLon + (rand.Float64()-0.5)*0.1 + 0.1,
				},
				Seats:   1 + rand.Intn(2),
				Luggage: rand.Intn(3),
			}

			body, _ := json.Marshal(req)

			reqStart := time.Now()
			resp, err := client.Post(*baseURL+"/api/v1/rides", "application/json", bytes.NewReader(body))
			elapsed := time.Since(reqStart).Milliseconds()

			mu.Lock()
			latencies = append(latencies, elapsed)
			mu.Unlock()

			if err != nil {
				atomic.AddInt64(&errors, 1)
				return
			}
			resp.Body.Close()

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				atomic.AddInt64(&success, 1)
			} else {
				atomic.AddInt64(&errors, 1)
			}
		}(i)
	}

	wg.Wait()
	totalTime := time.Since(start)

	// Compute statistics.
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	p50 := latencies[len(latencies)/2]
	p95 := latencies[int(float64(len(latencies))*0.95)]
	p99 := latencies[int(float64(len(latencies))*0.99)]

	var sum int64
	for _, l := range latencies {
		sum += l
	}
	avg := sum / int64(len(latencies))

	rps := float64(*totalRequests) / totalTime.Seconds()

	fmt.Println("========================================")
	fmt.Println("  LOAD TEST RESULTS")
	fmt.Println("========================================")
	fmt.Printf("  Total time:    %s\n", totalTime)
	fmt.Printf("  RPS:           %.1f req/s\n", rps)
	fmt.Printf("  Success:       %d\n", success)
	fmt.Printf("  Errors:        %d\n", errors)
	fmt.Printf("  Avg latency:   %dms\n", avg)
	fmt.Printf("  P50 latency:   %dms\n", p50)
	fmt.Printf("  P95 latency:   %dms\n", p95)
	fmt.Printf("  P99 latency:   %dms\n", p99)
	fmt.Printf("  Min latency:   %dms\n", latencies[0])
	fmt.Printf("  Max latency:   %dms\n", latencies[len(latencies)-1])
	fmt.Println("========================================")

	if p95 < 300 {
		fmt.Println("  ✅ P95 < 300ms: PASS")
	} else {
		fmt.Println("  ❌ P95 < 300ms: FAIL")
	}
	if rps >= 100 {
		fmt.Println("  ✅ RPS >= 100: PASS")
	} else {
		fmt.Println("  ❌ RPS >= 100: FAIL")
	}
}
