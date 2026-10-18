package wire

import (
	"math"
	"slices"
	"testing"
)

func TestPadLength(t *testing.T) {
	for i := range 16 {
		for j := 1; j <= 3; j++ {
			got := padLength(uint32(i*4 + j))
			expect := uint32((i + 1) * 4)

			if expect != got {
				t.Fatalf("expected %d, got %d", expect, got)
			}
		}

		expect := uint32(i * 4)
		got := padLength(expect)
		if expect != got {
			t.Fatalf("expected %d, got %d", expect, got)
		}
	}
}

func TestFixedRoundtrip(t *testing.T) {
	values := []float64{0, 1, -1, 2, -2, math.MaxInt32 / 256.0, math.MinInt32 / 256.0}

	for _, val := range values {
		fixed := fixedToUint(val)
		got := uintToFixed(fixed)

		if val != got {
			t.Fatalf("expected %f, got %f", val, got)
		}
	}
}

func TestMessageRoundtrip(t *testing.T) {
	s := func(s string) *string { return &s }
	messages := [][]any{
		{},
		{math.MaxUint32, uint32(1234)},
		{math.MinInt32, math.MaxInt32},
		{float64(0.0), float64(394857.5), float64(math.MinInt32 / 256.0)},
		{s("abcdef1234"), (*string)(nil)},
		{[]byte(nil), []byte("12\x00\x01\x0234")},
		{uint32(0), math.MaxInt32, float64(123456.75), s("xyz12"), (*string)(nil), []byte("a\x00bcd\x00e"), []byte(nil)},
	}

	for i, args := range messages {
		b := Builder{}
		b.Start()
		for _, arg := range args {
			switch arg := arg.(type) {
			case uint32:
				b.WriteUint(arg)
			case int32:
				b.WriteInt(arg)
			case float64:
				b.WriteFixed(arg)
			case *string:
				b.WriteString(arg)
			case []byte:
				b.WriteArray(arg)
			}
		}
		msg, err := b.Message(uint32(i), uint16(i+1), nil)
		if err != nil {
			t.Fatalf("build message: %s", err)
		}

		h := msg.ReadHeader()
		if h.Id() != uint32(i) {
			t.Fatalf("expected id = %d, got %d", i, h.Id())
		}
		if h.Op() != uint16(i+1) {
			t.Fatalf("expected op = %d, got %d", i+1, h.Op())
		}

		for _, arg := range args {
			switch arg := arg.(type) {
			case uint32:
				got := msg.ReadUint()
				if arg != got {
					t.Fatalf("expected %d, got %d", arg, got)
				}
			case int32:
				got := msg.ReadInt()
				if arg != got {
					t.Fatalf("expected %d, got %d", arg, got)
				}
			case float64:
				got := msg.ReadFixed()
				if arg != got {
					t.Fatalf("expected %f, got %f", arg, got)
				}
			case *string:
				got, err := msg.ReadString()
				if err != nil {
					t.Fatalf("read string: %s", err)
				}
				if arg != got && *arg != *got {
					t.Fatalf("expected %q, got %q", *arg, *got)
				}
			case []byte:
				got, err := msg.ReadArray()
				if err != nil {
					t.Fatalf("read array: %s", err)
				}
				if !slices.Equal(arg, got) {
					t.Fatalf("expected %v, got %v", arg, got)
				}
			}
		}
	}
}
