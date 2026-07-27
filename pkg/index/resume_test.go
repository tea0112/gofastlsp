package index

import (
	"database/sql"
	"path/filepath"
	"testing"

	"fastlsp/pkg/parser"
)

func TestStore_IdempotentInsertPackage(t *testing.T) {
	store, cleanup := tempStore(t)
	defer cleanup()

	err := store.InsertPackage("lib/a", "/tmp/lib")
	if err != nil {
		t.Fatalf("InsertPackage first: %v", err)
	}

	err = store.InsertPackage("lib/a", "/tmp/lib")
	if err != nil {
		t.Fatalf("InsertPackage second: %v", err)
	}

	id1, err := store.PackageID("lib/a")
	if err != nil {
		t.Fatalf("PackageID first: %v", err)
	}
	id2, err := store.PackageID("lib/a")
	if err != nil {
		t.Fatalf("PackageID second: %v", err)
	}

	if id1 != id2 {
		t.Errorf("expected same ID %d, got %d", id1, id2)
	}
}

func TestStore_ResumeAfterClose(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "resume.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	if err := store.InsertPackage("lib/a", dir); err != nil {
		t.Fatalf("InsertPackage: %v", err)
	}

	syms := []parser.Symbol{
		{Name: "ExportedFunc", Kind: "func", FilePath: "lib/a/foo.go", Line: 10, Column: 1, Signature: "func ExportedFunc()"},
	}
	if err := store.InsertSymbols("lib/a", syms); err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}

	store.Close()

	// Re-open and verify symbols persisted
	store, err = NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore reopen: %v", err)
	}
	defer store.Close()

	sym, err := store.LookupDefinition("lib/a", "ExportedFunc")
	if err != nil {
		t.Fatalf("LookupDefinition after reopen: %v", err)
	}
	if sym == nil {
		t.Fatal("expected symbol, got nil")
	}
	if sym.Name != "ExportedFunc" {
		t.Errorf("expected name ExportedFunc, got %s", sym.Name)
	}
}

func TestStore_PartialWriteRollback(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "rollback.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	// Begin a transaction manually and immediately rollback it without committing.
	// This simulates a partial write that was never finalized.
	tx, err := store.db.Begin()
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	_, err = tx.Exec(
		`INSERT INTO symbols(pkg_id, pkg_path, name, kind, file_path, line, col, signature) VALUES(?,?,?,?,?,?,?,?)`,
		0, "lib/b", "UncommittedFunc", "func", "lib/b/bar.go", 5, 1, "func UncommittedFunc()",
	)
	if err != nil {
		tx.Rollback()
		t.Fatalf("insert: %v", err)
	}
	tx.Rollback() // explicitly rollback instead of commit — uncommitted data must not survive

	store.Close()

	// Re-open and verify the rolled-back symbol is NOT present
	store, err = NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore reopen: %v", err)
	}
	defer store.Close()

	sym, err := store.LookupDefinition("lib/b", "UncommittedFunc")
	if err == nil && sym != nil {
		t.Error("expected symbol to be absent (rolled back), but found it")
	}
	if err != nil && err != sql.ErrNoRows {
		t.Logf("LookupDefinition returned non-.ErrNoRows error (may be fine): %v", err)
	}
}