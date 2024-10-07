package wl

import (
	"math/rand/v2"
	"testing"
)

func BenchmarkObjmapRandom(b *testing.B) {
	const numObjects = 16384

	m := newObjmap()
	data := make([]objdata, numObjects)

	for i := range data {
		data[i] = objdata{id: uint32(i) + idClientStart}
		m.InsertAuto(Object{&data[i]})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		id := rand.Uint32N(numObjects)

		m.Delete(Object{&data[id]})
		m.InsertAuto(Object{&data[id]})
	}
}

func BenchmarkObjmapStart(b *testing.B) {
	const numObjects = 16384

	m := newObjmap()
	data := make([]objdata, numObjects)

	for i := range numObjects {
		data[i] = objdata{id: uint32(i) + idClientStart}
		m.InsertAuto(Object{&data[i]})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		m.Delete(Object{&data[0]})
		m.InsertAuto(Object{&data[0]})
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
