package wl

import (
	"math/rand/v2"
	"testing"
)

// benchmarkObjCount contains the number of objects to insert into the map
// for benchmarking.
const benchmarkObjCount = 16384

// checkMap checks, beginning from start, that an object with each ID exists and
// is equal to the corresponding object in data.
func checkMap(t *testing.T, m *idmap, data []*objdata, start uint32) {
	for i, data := range data {
		if entry := m.Get(uint32(i) + start); data != entry {
			t.Fatalf(
				"expected map[%d] = %p, got %p",
				uint32(i)+start, data, entry,
			)
		}

		if data.id != uint32(i)+start {
			t.Fatalf(
				"expected map[%d].id = %d, got %d",
				uint32(i)+start, uint32(i)+start, data.id,
			)
		}
	}
}

// makeIdmap makes an idmap with numObjects object entries beginning with an ID
// equal to start.
func makeIdmap(start uint32) (idmap, []*objdata) {
	m := newIdmap()
	data := make([]*objdata, benchmarkObjCount)
	for i := range benchmarkObjCount {
		data[i] = &objdata{id: uint32(i) + start}
		m.InsertAuto(data[i])
	}

	return m, data
}

func BenchmarkIdmapRandom(b *testing.B) {
	m, data := makeIdmap(idClientStart)

	b.ResetTimer()
	for i := 0; i < b.N; i += 1 {
		id := rand.Uint32N(benchmarkObjCount)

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

func TestIdmapClientHalf(t *testing.T) {
	const numEntries = 16

	m := newIdmap()
	data := make([]*objdata, numEntries)

	for i := range uint32(len(data)) {
		data[i] = &objdata{}
	}

	// Insert 16 entries into the client map and check that they all exist.
	for i := range uint32(numEntries) {
		if err := m.InsertAuto(data[i]); err != nil {
			t.Fatal(err)
		}
	}
	checkMap(t, &m, data, idClientStart)

	// Remove and replace half of the entries to test that the freelist works.
	for i := uint32(0); i < numEntries; i += 2 {
		if err := m.Remove(data[i]); err != nil {
			t.Fatal(err)
		}
		data[i] = nil
	}
	for i := uint32(0); i < numEntries; i += 2 {
		entry := &objdata{}
		if err := m.InsertAuto(entry); err != nil {
			t.Fatal(err)
		}
		data[entry.id-idClientStart] = entry
	}
	checkMap(t, &m, data, idClientStart)
}

func TestIdmapServerHalf(t *testing.T) {
	const numEntries = 16

	m := newIdmap()
	data := make([]*objdata, numEntries)

	for i := range uint32(len(data)) {
		data[i] = &objdata{id: i + idServerStart}
	}

	// Insert 16 entries into the server map and check that they all exist.
	for i := range uint32(numEntries) {
		if err := m.InsertAt(data[i], i+idServerStart); err != nil {
			t.Fatal(err)
		}
	}
	checkMap(t, &m, data, idServerStart)
}

func TestIdmapGetFlags(t *testing.T) {
	tc := []struct {
		name  string
		flags objflags
		nil   bool
	}{
		{"Free", flagFree, true},
		{"Inert", flagInert, false},
		{"Live", 0, false},
	}

	for _, tc := range tc {
		t.Run(tc.name, func(t *testing.T) {
			m := newIdmap()
			data := &objdata{id: idClientStart, flags: tc.flags}

			m.client.data = []*objdata{data}
			entry := m.Get(idClientStart)

			if (entry == nil) != tc.nil {
				t.Fatalf("expected (entry == nil) to equal %t, got %t", entry == nil, tc.nil)
			}
		})
	}
}

func TestIdmapOverwrite(t *testing.T) {
	m := newIdmap()
	data := &objdata{id: idServerStart}

	if err := m.InsertAt(data, idServerStart); err != nil {
		t.Fatal(err)
	}
	if err := m.InsertAt(data, idServerStart); err == nil {
		t.Fatalf("expected err != nil, got nil")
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
