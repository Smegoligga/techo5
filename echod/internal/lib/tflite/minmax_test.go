package tflite

import (
	"math"
	"testing"
)

// fmax32 and fmin32 are the builtin max and min bit for bit, NaN and the zeros' signs included.
func TestFmaxFminAreTheBuiltins(t *testing.T) {
	nan := float32(math.NaN())
	negz := float32(math.Copysign(0, -1))
	inf := float32(math.Inf(1))
	vals := []float32{0, negz, 1, -1, 0.5, -2.25, inf, -inf, nan, 3e38, -1e-38}
	for _, x := range vals {
		for _, y := range vals {
			if g, w := fmax32(x, y), max(x, y); math.Float32bits(g) != math.Float32bits(w) && !(g != g && w != w) {
				t.Errorf("fmax32(%v, %v) = %v, max says %v", x, y, g, w)
			}
			if g, w := fmin32(x, y), min(x, y); math.Float32bits(g) != math.Float32bits(w) && !(g != g && w != w) {
				t.Errorf("fmin32(%v, %v) = %v, min says %v", x, y, g, w)
			}
		}
	}
}

// The loops of their own give what the per-element function gives, for a number and for a tensor
// of the same length on the other side.
func TestElementwiseFastAgrees(t *testing.T) {
	ops := map[binOp]func(a, b float32) float32{
		binAdd: func(a, b float32) float32 { return a + b },
		binMul: func(a, b float32) float32 { return a * b },
		binMax: func(a, b float32) float32 { return max(a, b) },
		binMin: func(a, b float32) float32 { return min(a, b) },
	}
	a := []float32{-3, -0.5, 0, 0.25, 7, float32(math.Copysign(0, -1))}
	b := []float32{1, -1, 2, 0, -7, 0}
	for op, f := range ops {
		for _, bb := range [][]float32{b, {0.5}} {
			y := make([]float32, len(a))
			if !elementwiseFast(op, a, bb, y) {
				t.Fatalf("op %d declined", op)
			}
			for i := range a {
				w := f(a[i], bb[min(i, len(bb)-1)])
				if math.Float32bits(y[i]) != math.Float32bits(w) {
					t.Errorf("op %d at %d: %v, want %v", op, i, y[i], w)
				}
			}
		}
	}
	if elementwiseFast(binAdd, a, b[:2], make([]float32, len(a))) {
		t.Error("took a broadcast it has no loop for")
	}
	if elementwiseFast(binOther, a, b, make([]float32, len(a))) {
		t.Error("took an operation it has no loop for")
	}
}
