//go:build (!arm64 && !arm) || noasm

package vec

// Built for anything but arm64, and for arm64 with the noasm tag — which exists so the same benchmarks
// can be run against both implementations on the hardware that matters, rather than against the one
// this happens to be compiled for.

// Dot is the sum of a[i]*b[i].
func Dot(a, b []float32) float32 { return dotGo(a, b) }

// AXPY adds gain*x[i] to dst[i].
func AXPY(dst []float32, gain float32, x []float32) { axpyGo(dst, gain, x) }

// Dot4 is Dot of x with each of the four rows of w that start stride apart (dot4Go).
func Dot4(x, w []float32, stride int) (s0, s1, s2, s3 float32) { return dot4Go(x, w, stride) }
