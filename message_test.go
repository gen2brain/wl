package wl

import (
	"math"
	"testing"
)

func TestFixedRoundtrip(t *testing.T) {
	values := []float64{
		0, 1, -1, 256, -256, math.MaxInt32 / 256, math.MinInt32 / 256,
	}

	for _, value := range values {
		value /= 256.0
		wm := NewMessage(0)
		wm.WriteFixed(value)

		rm := newMessageFrom(wm.buf[:wm.bufPtr], nil)
		rvalue, err := rm.ReadFixed()
		if err != nil {
			t.Fatalf("failed to read float: %s", err)
		}
		if value != rvalue {
			t.Fatalf("expected %f, got %f", value, rvalue)
		}
	}
}
