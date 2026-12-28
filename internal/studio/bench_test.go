package studio

import (
	"os"
	"testing"
)

func benchStore(b *testing.B) *Store {
	dir := os.Getenv("STUDIO_BENCH_PROJECT")
	if dir == "" {
		b.Skip("STUDIO_BENCH_PROJECT not set")
	}
	s := Open(dir)
	// Warm: first Run opens DocDB and builds the index.
	r := s.Run(M{"op": "catalog", "kind": "screenplay"})
	if r["ok"] != true {
		b.Fatalf("warm catalog: %v", r)
	}
	return s
}

func BenchmarkCatalog(b *testing.B) {
	s := benchStore(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := s.Run(M{"op": "catalog", "kind": "screenplay"})
		if r["ok"] != true {
			b.Fatal(r)
		}
	}
}

func BenchmarkCheckout(b *testing.B) {
	s := benchStore(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := s.Run(M{"op": "checkout", "target": "7f20a7ce23962c211f6151e4"})
		if r["ok"] != true {
			b.Fatal(r)
		}
	}
}

func BenchmarkFind(b *testing.B) {
	s := benchStore(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := s.Run(M{"op": "find", "query": M{"collection": "blocks", "filter": M{"key": "b109"}}})
		if r["ok"] != true {
			b.Fatal(r)
		}
	}
}
