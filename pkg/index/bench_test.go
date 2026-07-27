package index

import (
	"path/filepath"
	"strings"
	"testing"

	"fastlsp/pkg/parser"
)

// makeLargeSymbolSet returns n symbols with distinct, predictable names.
// The first symbol's name is "Symbol_0", second is "Symbol_1", etc.
func makeLargeSymbolSet(n int) []parser.Symbol {
	syms := make([]parser.Symbol, n)
	for i := 0; i < n; i++ {
		name := "Symbol_" + strings.Repeat("x", i%20)
		syms[i] = parser.Symbol{
			PackagePath: "example.com/pkg",
			Name:        name,
			Kind:        "func",
			FilePath:    "/tmp/example.com/pkg/file.go",
			Line:        i + 1,
			Column:      1,
			Signature:   "func " + name + "()",
		}
	}
	return syms
}

// BenchmarkLookupDefinition_1000 pre-populates the DB with 1000 symbols then
// measures the latency of a lookup for a symbol that definitely exists.
func BenchmarkLookupDefinition_1000(b *testing.B) {
	dbPath := filepath.Join(b.TempDir(), "bench.db")
	store, err := NewStore(dbPath)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	syms := makeLargeSymbolSet(1000)
	if err := store.InsertPackage("example.com/pkg", "/tmp/example.com/pkg"); err != nil {
		b.Fatal(err)
	}
	if err := store.InsertSymbols("example.com/pkg", syms); err != nil {
		b.Fatal(err)
	}

	// Look up a symbol that exists (Symbol_0).
	lookupName := "Symbol_" + strings.Repeat("x", 0)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := store.LookupDefinition("example.com/pkg", lookupName)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkLookupDefinition_10000 measures lookup latency when the DB holds 10k symbols.
func BenchmarkLookupDefinition_10000(b *testing.B) {
	dbPath := filepath.Join(b.TempDir(), "bench.db")
	store, err := NewStore(dbPath)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	syms := makeLargeSymbolSet(10000)
	if err := store.InsertPackage("example.com/pkg", "/tmp/example.com/pkg"); err != nil {
		b.Fatal(err)
	}
	if err := store.InsertSymbols("example.com/pkg", syms); err != nil {
		b.Fatal(err)
	}

	lookupName := "Symbol_" + strings.Repeat("x", 0)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := store.LookupDefinition("example.com/pkg", lookupName)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkInsertSymbols_1000 measures bulk-insert throughput for 1000 symbols.
func BenchmarkInsertSymbols_1000(b *testing.B) {
	dbPath := filepath.Join(b.TempDir(), "bench.db")
	store, err := NewStore(dbPath)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	if err := store.InsertPackage("example.com/pkg", "/tmp/example.com/pkg"); err != nil {
		b.Fatal(err)
	}

	syms := makeLargeSymbolSet(1000)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := store.InsertSymbols("example.com/pkg", syms); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCountSymbols measures the overhead of a full symbol count query.
func BenchmarkCountSymbols(b *testing.B) {
	dbPath := filepath.Join(b.TempDir(), "bench.db")
	store, err := NewStore(dbPath)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	syms := makeLargeSymbolSet(5000)
	if err := store.InsertPackage("example.com/pkg", "/tmp/example.com/pkg"); err != nil {
		b.Fatal(err)
	}
	if err := store.InsertSymbols("example.com/pkg", syms); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		n, err := store.CountSymbols()
		if err != nil {
			b.Fatal(err)
		}
		if n == 0 {
			b.Fatal("expected symbols")
		}
	}
}