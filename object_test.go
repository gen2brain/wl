package wl

import (
	"math/rand/v2"
	"testing"
)

const numObjects = 16384

// makeIdmap makes an idmap with numObjects object entries beginning with an ID
// equal to start.
func makeIdmap(start uint32) (idmap, []*objdata) {
	m := newIdmap()
	data := make([]*objdata, numObjects)
	for i := range numObjects {
		data[i] = &objdata{id: uint32(i) + start}
		m.InsertAuto(data[i])
	}

	return m, data
}

func BenchmarkIdmapRandom(b *testing.B) {
	m, data := makeIdmap(idClientStart)

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		id := rand.Uint32N(numObjects)

		m.Remove(data[id])
		data[id] = &objdata{id: id}
		m.InsertAuto(data[id])
	}
}

func BenchmarkIdmapStart(b *testing.B) {
	m, data := makeIdmap(idClientStart)

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		m.Remove(data[0])
		data[0] = &objdata{id: idClientStart}
		m.InsertAuto(data[0])
	}
}

func TestIdmapInsertGet(t *testing.T) {
	tc := []struct {
		name  string
		id    uint32
		flags objflags
		nil   bool
	}{
		{"ClientFree", idClientStart, flagFree, true},
		{"ClientInert", idClientStart, flagInert, false},
		{"ClientLive", idClientStart, 0, false},
		{"ServerFree", idServerStart, flagFree, true},
		{"ServerInert", idServerStart, flagInert, false},
		{"ServerLive", idServerStart, 0, false},
	}

	for _, tc := range tc {
		t.Run(tc.name, func(t *testing.T) {
			m := newIdmap()
			data := &objdata{id: tc.id, flags: tc.flags}

			if err := m.InsertAt(data, tc.id); err != nil {
				t.Fatal(err)
			}
			entry := m.Get(tc.id)

			if (entry == nil) != tc.nil {
				t.Fatalf("expected (entry == nil) to equal %t, got %t", entry == nil, tc.nil)
			}
		})
	}
}

func TestIsNull(t *testing.T) {
	nonNull := Object{&objdata{}}
	null := Object{}

	if IsNull(nonNull) {
		t.Fatal("non-null object considered null")
	}
	if !IsNull(null) {
		t.Fatal("null object considered non-null")
	}
}
