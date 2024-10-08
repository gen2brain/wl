package wl

import (
	"math/rand/v2"
	"testing"
)

func BenchmarkObjmapRandom(b *testing.B) {
	const numObjects = 16384

	m := newIdmap()
	data := make([]*objdata, numObjects)

	for i := range data {
		data[i] = &objdata{id: uint32(i) + idClientStart}
		m.InsertAuto(data[i])
	}

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		id := rand.Uint32N(numObjects)

		m.Remove(data[id])
		data[id] = &objdata{id: id}
		m.InsertAuto(data[id])
	}
}

func BenchmarkObjmapStart(b *testing.B) {
	const numObjects = 16384

	m := newIdmap()
	data := make([]*objdata, numObjects)

	for i := range numObjects {
		data[i] = &objdata{id: uint32(i) + idClientStart}
		m.InsertAuto(data[i])
	}

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		m.Remove(data[0])
		data[0] = &objdata{id: idClientStart}
		m.InsertAuto(data[0])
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
