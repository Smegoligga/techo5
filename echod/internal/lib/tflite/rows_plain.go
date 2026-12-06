//go:build !arm64 && !arm

package tflite

// wholeRows: see rows_simd.go.
const wholeRows = false
