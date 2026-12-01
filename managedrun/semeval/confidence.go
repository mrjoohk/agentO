package semeval

import "math"

// Confidence definitions observed for nimble:9b-q4_K_M on Ollama 0.40.19
// (design 10.5, measurement L03). They are checked, never used to compute a
// value the provider did not give. Another server version or model digest
// needs the check repeated.
const (
	DefPMaxMargin     = "pmax-margin-v1"
	DefArgmaxDistance = "argmax-distance-v1"
)

// PMaxMargin is pmax-margin-v1, the Choice confidence: (p_max − 1/n)/(1 − 1/n).
// It needs at least two probabilities.
func PMaxMargin(p []float64) float64 {
	n := float64(len(p))
	m := p[0]
	for _, v := range p[1:] {
		m = math.Max(m, v)
	}
	return (m - 1/n) / (1 - 1/n)
}

// ArgmaxDistance is argmax-distance-v1, the Score confidence, taken at the
// most probable level k: max(0, 1 − n·Σ pᵢ·|i − k| / ⌊n²/4⌋). The divisor
// ⌊n²/4⌋/n is the smallest expected distance of a uniform distribution.
func ArgmaxDistance(p []float64, k int) float64 {
	n := len(p)
	var d float64
	for i, v := range p {
		d += v * math.Abs(float64(i-k))
	}
	return math.Max(0, 1-float64(n)*d/float64(n*n/4))
}

// argmaxSet returns the indices that share the highest value.
func argmaxSet(p []float64) []int {
	m := p[0]
	for _, v := range p[1:] {
		m = math.Max(m, v)
	}
	var out []int
	for i, v := range p {
		if v == m {
			out = append(out, i)
		}
	}
	return out
}
