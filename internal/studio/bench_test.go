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
	b.Cleanup(s.Close)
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

// IDs are generated per import, even for two replays of the same fixture.
func benchTarget(b *testing.B, s *Store, kind string) string {
	b.Helper()
	for _, id := range s.cacheLog.order {
		if s.cacheLog.versions[id][0].Kind == kind {
			return id
		}
	}
	b.Skipf("benchmark project has no %s", kind)
	return ""
}

func BenchmarkCheckout(b *testing.B) {
	s := benchStore(b)
	target := benchTarget(b, s, "screenplay")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := s.Run(M{"op": "checkout", "target": target})
		if r["ok"] != true {
			b.Fatal(r)
		}
	}
}

func BenchmarkFind(b *testing.B) {
	s := benchStore(b)
	doc, err := s.db.Admin().Get(benchTarget(b, s, "block"))
	if err != nil {
		b.Fatal(err)
	}
	key := str(doc["data"].(M), "key")
	if key == "" {
		b.Skip("benchmark block has no key")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := s.Run(M{"op": "find", "query": M{"collection": "blocks", "filter": M{"key": key}}})
		if r["ok"] != true {
			b.Fatal(r)
		}
	}
}

// Isolate event decoding from scanning and file I/O. Both cases check the
// entire archive, as required when an unrelated working file has changed.
func BenchmarkLedgerReplay(b *testing.B) {
	st := benchStore(b)
	view, err := st.db.Worktree()
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		prior *ledger
	}{{"full", nil}, {"verified_prefix", st.cacheLog}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s := &session{view: view, actual: st.cacheActual}
				s.loadAfter(tc.prior, st.cacheHead)
				if s.seq != st.cacheSeq || len(s.log.events) != st.cacheSeq+1 {
					b.Fatal("unexpected history")
				}
			}
		})
	}
}
