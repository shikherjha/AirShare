package geo

import (
	"math"
	"testing"
)

func TestHaversine_SamePoint(t *testing.T) {
	d := Haversine(28.5562, 77.1000, 28.5562, 77.1000)
	if d != 0 {
		t.Errorf("expected 0 for same point, got %f", d)
	}
}

func TestHaversine_KnownDistance(t *testing.T) {
	// Delhi Airport (DEL) to India Gate: ~14 km
	d := Haversine(28.5562, 77.1000, 28.6129, 77.2295)
	if math.Abs(d-14.0) > 2.0 {
		t.Errorf("expected ~14 km, got %f km", d)
	}
}

func TestHaversine_ShortDistance(t *testing.T) {
	// Two nearby points (~1 km apart)
	d := Haversine(28.5562, 77.1000, 28.5652, 77.1000)
	if d < 0.5 || d > 2.0 {
		t.Errorf("expected ~1 km, got %f km", d)
	}
}

func TestRouteDistance_Empty(t *testing.T) {
	d := RouteDistance(nil, nil)
	if d != 0 {
		t.Errorf("expected 0 for empty route, got %f", d)
	}
}

func TestRouteDistance_SinglePoint(t *testing.T) {
	d := RouteDistance([]float64{28.5562}, []float64{77.1000})
	if d != 0 {
		t.Errorf("expected 0 for single point, got %f", d)
	}
}

func TestRouteDistance_TwoPoints(t *testing.T) {
	d := RouteDistance(
		[]float64{28.5562, 28.6129},
		[]float64{77.1000, 77.2295},
	)
	expected := Haversine(28.5562, 77.1000, 28.6129, 77.2295)
	if math.Abs(d-expected) > 0.001 {
		t.Errorf("expected %f, got %f", expected, d)
	}
}

func TestRouteDistance_ThreePoints(t *testing.T) {
	lats := []float64{28.5562, 28.5700, 28.6129}
	lons := []float64{77.1000, 77.1500, 77.2295}

	d := RouteDistance(lats, lons)
	expected := Haversine(lats[0], lons[0], lats[1], lons[1]) +
		Haversine(lats[1], lons[1], lats[2], lons[2])

	if math.Abs(d-expected) > 0.001 {
		t.Errorf("expected %f, got %f", expected, d)
	}
}

func BenchmarkHaversine(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Haversine(28.5562, 77.1000, 28.6129, 77.2295)
	}
}
