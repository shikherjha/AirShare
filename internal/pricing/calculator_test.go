package pricing

import (
	"math"
	"testing"

	"airshare-backend/internal/config"
)

func newTestCalculator() *Calculator {
	return NewCalculator(config.PricingConfig{
		BaseFare:          50.0,
		PerKmRate:         15.0,
		OccupancyDiscount: 0.20,
		SurgeMultiplier:   1.0,
	})
}

func TestCalculateFare_SinglePassenger(t *testing.T) {
	c := newTestCalculator()
	// 10 km ride, 1 passenger, route = 10 km
	fare := c.CalculateFare(10.0, 10.0, 1)

	// fare = 50 + (10/10) * (15*10) * 1.0 * 1.0 = 50 + 150 = 200
	expected := 200.0
	if math.Abs(fare-expected) > 0.01 {
		t.Errorf("expected %.2f, got %.2f", expected, fare)
	}
}

func TestCalculateFare_TwoPassengers(t *testing.T) {
	c := newTestCalculator()
	// 10 km personal, 15 km total route, 2 passengers
	fare := c.CalculateFare(10.0, 15.0, 2)

	// proportion = 10/15 = 0.6667
	// totalCost = 15 * 15 = 225
	// discount = 1 - 0.20*(2-1) = 0.80
	// fare = 50 + 0.6667 * 225 * 0.80 * 1.0 = 50 + 120 = 170
	expected := 50.0 + (10.0/15.0)*225.0*0.80*1.0

	if math.Abs(fare-expected) > 0.01 {
		t.Errorf("expected %.2f, got %.2f", expected, fare)
	}
}

func TestCalculateFare_WithSurge(t *testing.T) {
	c := NewCalculator(config.PricingConfig{
		BaseFare:          50.0,
		PerKmRate:         15.0,
		OccupancyDiscount: 0.20,
		SurgeMultiplier:   1.5,
	})

	fare := c.CalculateFare(10.0, 10.0, 1)

	// fare = 50 + (10/10) * (15*10) * 1.0 * 1.5 = 50 + 225 = 275
	expected := 275.0
	if math.Abs(fare-expected) > 0.01 {
		t.Errorf("expected %.2f, got %.2f", expected, fare)
	}
}

func TestCalculateFare_MaxDiscount(t *testing.T) {
	c := newTestCalculator()
	// 4 passengers: discount = 1 - 0.20*3 = 0.40 (minimum floor)
	fare := c.CalculateFare(10.0, 10.0, 4)

	// fare = 50 + 1.0 * 150 * 0.40 * 1.0 = 50 + 60 = 110
	expected := 110.0
	if math.Abs(fare-expected) > 0.01 {
		t.Errorf("expected %.2f, got %.2f", expected, fare)
	}
}

func TestCalculateFare_ZeroDistance(t *testing.T) {
	c := newTestCalculator()
	fare := c.CalculateFare(0, 10.0, 1)
	if fare != c.cfg.BaseFare {
		t.Errorf("expected base fare %.2f for zero distance, got %.2f", c.cfg.BaseFare, fare)
	}
}

func TestRecalculateFares(t *testing.T) {
	c := newTestCalculator()
	distances := map[string]float64{
		"p1": 5.0,
		"p2": 8.0,
	}

	fares := c.RecalculateFares(distances, 12.0, 2)

	if len(fares) != 2 {
		t.Fatalf("expected 2 fares, got %d", len(fares))
	}
	if fares["p1"] <= 0 || fares["p2"] <= 0 {
		t.Error("all fares should be positive")
	}
	if fares["p2"] <= fares["p1"] {
		t.Error("p2 (longer distance) should pay more than p1")
	}
}

func BenchmarkCalculateFare(b *testing.B) {
	c := newTestCalculator()
	for i := 0; i < b.N; i++ {
		c.CalculateFare(10.0, 15.0, 3)
	}
}
