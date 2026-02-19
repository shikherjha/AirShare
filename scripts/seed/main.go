// Package main seeds the database with sample test data.
//
// Usage:
//
//	go run scripts/seed/main.go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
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

// Sample locations around Delhi Airport (IGI).
var sampleLocations = []struct {
	Name string
	Lat  float64
	Lon  float64
}{
	{"IGI Airport T3", 28.5562, 77.1000},
	{"IGI Airport T1", 28.5665, 77.1167},
	{"Aerocity", 28.5535, 77.1200},
	{"Dwarka Sector 21", 28.5527, 77.0583},
	{"Vasant Kunj", 28.5196, 77.1591},
	{"Connaught Place", 28.6315, 77.2167},
	{"India Gate", 28.6129, 77.2295},
	{"Gurgaon Cyber Hub", 28.4949, 77.0889},
	{"Noida Sector 62", 28.6246, 77.3649},
	{"Hauz Khas", 28.5494, 77.2001},
	{"Rajouri Garden", 28.6492, 77.1211},
	{"Saket", 28.5224, 77.2107},
	{"Nehru Place", 28.5484, 77.2538},
	{"Karol Bagh", 28.6528, 77.1907},
	{"Lajpat Nagar", 28.5690, 77.2420},
}

func main() {
	baseURL := "http://localhost:8080"
	client := &http.Client{Timeout: 5 * time.Second}

	fmt.Println("========================================")
	fmt.Println("  AirShare - Seeding Sample Data")
	fmt.Println("========================================")
	fmt.Printf("  Server: %s\n", baseURL)
	fmt.Printf("  Creating 200 sample ride requests...\n\n")

	success := 0
	failed := 0

	for i := 0; i < 200; i++ {
		// Pick random pickup and drop from sample locations.
		pickupIdx := rand.Intn(len(sampleLocations))
		dropIdx := rand.Intn(len(sampleLocations))
		for dropIdx == pickupIdx {
			dropIdx = rand.Intn(len(sampleLocations))
		}

		pickup := sampleLocations[pickupIdx]
		drop := sampleLocations[dropIdx]

		// Add small random offset for variety.
		req := rideRequest{
			PassengerID: fmt.Sprintf("test-passenger-%03d", i+1),
			Pickup: location{
				Lat: pickup.Lat + (rand.Float64()-0.5)*0.005,
				Lon: pickup.Lon + (rand.Float64()-0.5)*0.005,
			},
			Drop: location{
				Lat: drop.Lat + (rand.Float64()-0.5)*0.005,
				Lon: drop.Lon + (rand.Float64()-0.5)*0.005,
			},
			Seats:   1 + rand.Intn(2),
			Luggage: rand.Intn(3),
		}

		body, _ := json.Marshal(req)
		resp, err := client.Post(baseURL+"/api/v1/rides", "application/json", bytes.NewReader(body))
		if err != nil {
			fmt.Printf("  ❌ Request %d: %v\n", i+1, err)
			failed++
			continue
		}
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			success++
			if (i+1)%20 == 0 {
				fmt.Printf("  ✅ Completed %d/200 requests\n", i+1)
			}
		} else {
			fmt.Printf("  ❌ Request %d: status %d\n", i+1, resp.StatusCode)
			failed++
		}

		// Slight delay for realism.
		time.Sleep(10 * time.Millisecond)
	}

	fmt.Println()
	fmt.Println("========================================")
	fmt.Printf("  Done! Success: %d, Failed: %d\n", success, failed)
	fmt.Println("========================================")

	// Now simulate a few cancellations.
	fmt.Println("\n  Simulating 5 cancellations...")
	// These would need actual ride IDs from the creation responses,
	// but for the seed script we demonstrate the flow.
	fmt.Println("  (Cancellation simulation requires live ride IDs)")
	fmt.Println("  Use: POST /api/v1/rides/{id}/cancel with passenger_id")
}
