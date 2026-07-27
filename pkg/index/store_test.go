package index

import (
	"os"
	"path/filepath"
	"testing"

	"fastlsp/pkg/parser"
)

func tempStore(t *testing.T) (*Store, func()) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store, func() {
		store.Close()
	}
}

func TestNewStore(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "s.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	// Verify schema was created
	var count int
	err = store.db.QueryRow("SELECT COUNT(*) FROM packages").Scan(&count)
	if err != nil {
		t.Errorf("packages table: %v", err)
	}
	err = store.db.QueryRow("SELECT COUNT(*) FROM symbols").Scan(&count)
	if err != nil {
		t.Errorf("symbols table: %v", err)
	}
}

func TestInsertPackage_PackageID(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	err := store.InsertPackage("example.com/foo", "/tmp/foo")
	if err != nil {
		t.Fatalf("InsertPackage: %v", err)
	}

	id, err := store.PackageID("example.com/foo")
	if err != nil {
		t.Fatalf("PackageID: %v", err)
	}
	if id <= 0 {
		t.Errorf("expected positive id, got %d", id)
	}

	// Idempotent
	err = store.InsertPackage("example.com/foo", "/tmp/foo")
	if err != nil {
		t.Fatalf("InsertPackage again: %v", err)
	}
	id2, _ := store.PackageID("example.com/foo")
	if id != id2 {
		t.Errorf("id changed: %d vs %d", id, id2)
	}
}

func TestInsertPackage_NotFound(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	_, err := store.PackageID("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent package")
	}
}

func TestInsertSymbols_LookupDefinition(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	store.InsertPackage("example.com/p", "/tmp/p")

	syms := []parser.Symbol{
		{Name: "ExportedFunc", Kind: "func", FilePath: "/tmp/p/f.go", Line: 10, Column: 5, Signature: "func ExportedFunc()"},
		{Name: "ExportedType", Kind: "type", FilePath: "/tmp/p/t.go", Line: 20, Column: 1},
	}
	err := store.InsertSymbols("example.com/p", syms)
	if err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}

	result, err := store.LookupDefinition("example.com/p", "ExportedFunc")
	if err != nil {
		t.Fatalf("LookupDefinition: %v", err)
	}
	if result.Name != "ExportedFunc" {
		t.Errorf("name: got %s", result.Name)
	}
	if result.Line != 10 {
		t.Errorf("line: got %d", result.Line)
	}
	if result.Column != 5 {
		t.Errorf("col: got %d", result.Column)
	}
	if result.Signature != "func ExportedFunc()" {
		t.Errorf("signature: got %q", result.Signature)
	}
}

func TestInsertSymbols_NotFound(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	_, err := store.LookupDefinition("example.com/none", "NoSuch")
	if err == nil {
		t.Error("expected error for nonexistent symbol")
	}
}

func TestInsertSymbols_EmptySlice(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	store.InsertPackage("example.com/p", "/tmp/p")

	err := store.InsertSymbols("example.com/p", []parser.Symbol{})
	if err != nil {
		t.Fatalf("InsertSymbols empty: %v", err)
	}
}

func TestLookupSymbolAny(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	store.InsertPackage("example.com/a", "/tmp/a")
	store.InsertPackage("example.com/b", "/tmp/b")

	store.InsertSymbols("example.com/a", []parser.Symbol{
		{Name: "Shared", Kind: "func", FilePath: "/tmp/a/a.go", Line: 1, Column: 1},
	})
	store.InsertSymbols("example.com/b", []parser.Symbol{
		{Name: "Shared", Kind: "func", FilePath: "/tmp/b/b.go", Line: 5, Column: 3},
	})

	results, err := store.LookupSymbolAny("Shared")
	if err != nil {
		t.Fatalf("LookupSymbolAny: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}
}

func TestLookupSymbolAny_NotFound(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	results, err := store.LookupSymbolAny("NoExist")
	if err != nil {
		t.Fatalf("LookupSymbolAny error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestLookupSymbolAny_Limit(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	store.InsertPackage("example.com/p", "/tmp/p")

	// Insert 100 symbols with same name
	var syms []parser.Symbol
	for i := range 100 {
		syms = append(syms, parser.Symbol{
			Name: "SameName", Kind: "func",
			FilePath: filepath.Join("/tmp", "f.go"),
			Line: i + 1, Column: 1,
		})
	}
	store.InsertSymbols("example.com/p", syms)

	results, _ := store.LookupSymbolAny("SameName")
	if len(results) > 50 {
		t.Errorf("expected at most 50 (LIMIT 50), got %d", len(results))
	}
}

func TestInsertSymbols_MultiplePackages(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	store.InsertPackage("example.com/a", "/tmp/a")
	store.InsertPackage("example.com/b", "/tmp/b")

	store.InsertSymbols("example.com/a", []parser.Symbol{
		{Name: "FuncA", Kind: "func", FilePath: "/tmp/a/f.go", Line: 1, Column: 1},
	})
	store.InsertSymbols("example.com/b", []parser.Symbol{
		{Name: "FuncB", Kind: "func", FilePath: "/tmp/b/f.go", Line: 2, Column: 2},
	})

	a, _ := store.LookupDefinition("example.com/a", "FuncA")
	b, _ := store.LookupDefinition("example.com/b", "FuncB")

	if a.FilePath != "/tmp/a/f.go" {
		t.Errorf("a.FilePath: got %s", a.FilePath)
	}
	if b.FilePath != "/tmp/b/f.go" {
		t.Errorf("b.FilePath: got %s", b.FilePath)
	}
}

func TestResolveImportFromAST(t *testing.T) {
	// Basic alias resolution
	src := `package p
import myfmt "fmt"
import "io"
`
	node, _, err := parser.ParseContent(src)
	if err != nil {
		t.Fatal(err)
	}

	result := ResolveImportFromAST(node, "myfmt")
	if result != "fmt" {
		t.Errorf("myfmt → fmt: got %q", result)
	}

	result = ResolveImportFromAST(node, "io")
	if result != "io" {
		t.Errorf("io → io: got %q", result)
	}

	result = ResolveImportFromAST(node, "nonexistent")
	if result != "" {
		t.Errorf("nonexistent → empty: got %q", result)
	}
}

func TestInsertSymbols_KindVariants(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	store.InsertPackage("example.com/kinds", "/tmp/kinds")

	syms := []parser.Symbol{
		{Name: "MyConst", Kind: "const", FilePath: "/tmp/kinds/c.go", Line: 1, Column: 1},
		{Name: "MyVar", Kind: "var", FilePath: "/tmp/kinds/v.go", Line: 2, Column: 1},
		{Name: "MyType", Kind: "type", FilePath: "/tmp/kinds/t.go", Line: 3, Column: 1},
		{Name: "MyFunc", Kind: "func", FilePath: "/tmp/kinds/f.go", Line: 4, Column: 1},
	}
	err := store.InsertSymbols("example.com/p", syms)
	if err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}

	for _, want := range []struct{ name, kind string }{
		{"MyConst", "const"},
		{"MyVar", "var"},
		{"MyType", "type"},
		{"MyFunc", "func"},
	} {
		s, err := store.LookupDefinition("example.com/p", want.name)
		if err != nil {
			t.Errorf("%s: LookupDefinition error: %v", want.name, err)
			continue
		}
		if s.Kind != want.kind {
			t.Errorf("%s: expected kind %s, got %s", want.name, want.kind, s.Kind)
		}
	}
}

// Ensure db file is created on disk (mmap behavior)
func TestStore_DBFileCreated(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "persist.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()

	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Error("db file not created")
	}
}