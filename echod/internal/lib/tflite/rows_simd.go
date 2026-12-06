//go:build arm64 || arm

package tflite

// wholeRows is whether a convolution's undilated window row is one dot product over all its taps
// (conv2D). On the devices it is a third of the calls and three times the run for the vector unit. The
// sums come out in another order, a few parts in ten million from the tap-by-tap ones, so elsewhere,
// where the golden outputs were recorded (golden_test.go), it is tap by tap as it was.
const wholeRows = true
