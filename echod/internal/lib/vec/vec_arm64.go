//go:build arm64 && !noasm

package vec

// An empty slice never reaches the assembly, because taking the address of the first element of one
// panics. The reslice is what the Go implementations do too, and is what raises the same panic when
// the second slice is short.

// Dot is the sum of a[i]*b[i].
func Dot(a, b []float32) float32 {
	if len(a) == 0 {
		return 0
	}
	b = b[:len(a)]
	return dotNEON(&a[0], &b[0], len(a))
}

// AXPY adds gain*x[i] to dst[i].
func AXPY(dst []float32, gain float32, x []float32) {
	if len(x) == 0 {
		return
	}
	dst = dst[:len(x)]
	axpyNEON(&dst[0], &x[0], len(x), gain)
}

// Dot4 is Dot of x with each of the four rows of w that start stride apart. Here four Dots: the NEON
// kernel already keeps the load unit busy, and this way the sums are the ones Dot gives, bit for bit.
func Dot4(x, w []float32, stride int) (s0, s1, s2, s3 float32) {
	if len(x) == 0 {
		return
	}
	n := len(x)
	_ = w[3*stride+n-1]
	return dotNEON(&x[0], &w[0], n), dotNEON(&x[0], &w[stride], n),
		dotNEON(&x[0], &w[2*stride], n), dotNEON(&x[0], &w[3*stride], n)
}

//go:noescape
func dotNEON(a, b *float32, n int) float32

//go:noescape
func axpyNEON(dst, x *float32, n int, gain float32)
