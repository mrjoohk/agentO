package semeval

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-12 }

func TestPMaxMargin(t *testing.T) {
	// Design appendix A.4: n=4, p_max=0.9.
	if got := PMaxMargin([]float64{0.9, 0.05, 0.03, 0.02}); !near(got, 0.65/0.75) {
		t.Fatalf("A.4 fixture: %v", got)
	}
	// Measured (L03): the provider's own confidence for this distribution.
	if got := PMaxMargin([]float64{2.484976024172466e-05, 0.9987853899558186, 0.0011897602839397654}); !near(got, 0.9981780849337278) {
		t.Fatalf("measured choice: %v", got)
	}
	if got := PMaxMargin([]float64{0.5, 0.5}); got != 0 {
		t.Fatalf("uniform: %v", got)
	}
	// The documented entropy form gives 0.9163 for this distribution and
	// the model page prints 0.918; this definition gives 0.976.
	if got := PMaxMargin([]float64{0.984, 0.011, 0.005}); !near(got, 0.976) {
		t.Fatalf("model page distribution: %v", got)
	}
}

func TestArgmaxDistance(t *testing.T) {
	// Measured (L03), four levels.
	p := []float64{0.9966962800065019, 0.00014590292396351852, 0.002973663220590367, 0.0001841538489443253}
	if got := ArgmaxDistance(p, 0); !near(got, 0.9933543090880228) {
		t.Fatalf("measured score: %v", got)
	}
	// A uniform distribution is 0 at its middle for every number of levels,
	// and all the mass on one level is 1.
	for n := 2; n <= 10; n++ {
		u := make([]float64, n)
		one := make([]float64, n)
		for i := range u {
			u[i] = 1 / float64(n)
		}
		one[n-1] = 1
		if got := ArgmaxDistance(u, n/2); math.Abs(got) > 1e-12 {
			t.Fatalf("uniform over %d levels: %v", n, got)
		}
		if got := ArgmaxDistance(one, n-1); got != 1 {
			t.Fatalf("certain over %d levels: %v", n, got)
		}
	}
	// Never below zero.
	if got := ArgmaxDistance([]float64{0.34, 0, 0.33, 0.33}, 0); got != 0 {
		t.Fatalf("spread far from the top level: %v", got)
	}
}
