package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"fastlsp/pkg/index"
)

func TestIndexerCLI_OutputsValidDB(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}

	// Build the indexer binary from the repo root.
	wd, _ := os.Getwd()
	wd = filepath.Dir(filepath.Dir(wd))
	tmpBin := "/tmp/test_indexer"
	buildCmd := exec.Command("go", "build", "-o", tmpBin, "./cmd/indexer")
	buildCmd.Dir = wd
	buildCmd.Env = os.Environ()

	if err := buildCmd.Run(); err != nil {
		t.Fatalf("go build: %v", err)
	}

	// Create a temp repo with module example.com/testpkg and files in testpkg/.
	repoDir := t.TempDir()
	pkgDir := filepath.Join(repoDir, "testpkg")
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	goMod := `module example.com/testpkg

go 1.21
`
	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	libGo := `package testpkg

// ExportedFunc is a test exported function.
func ExportedFunc() {}
`
	if err := os.WriteFile(filepath.Join(pkgDir, "lib.go"), []byte(libGo), 0644); err != nil {
		t.Fatalf("write lib.go: %v", err)
	}

	// Run the indexer against the workspace.
	dbPath := filepath.Join(t.TempDir(), "symbols.db")
	runCmd := exec.Command(tmpBin, repoDir)
	runCmd.Env = append(os.Environ(), "FASTLSP_DB="+dbPath)
	var stderr bytes.Buffer
	runCmd.Stderr = &stderr
	if err := runCmd.Run(); err != nil {
		t.Fatalf("indexer run: %v\nstderr: %s", err, stderr.String())
	}

	// Verify DB was created.
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Fatalf("DB file never created at %s", dbPath)
	}

	// Open the DB and verify symbols were indexed.
	store, err := index.NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	count, _ := store.CountSymbols()
	if count == 0 {
		t.Fatal("expected symbols in DB, got 0")
	}

	// Look up using the indexed pkg_path (from DB, not guessed).
	all, _ := store.LookupSymbolAny("ExportedFunc")
	if len(all) == 0 {
		t.Fatal("no symbol ExportedFunc found in DB")
	}
	actualPath := all[0].PackagePath

	sym, err := store.LookupDefinition(actualPath, "ExportedFunc")
	if err != nil {
		t.Fatalf("LookupDefinition(%q, ExportedFunc): %v", actualPath, err)
	}
	if sym == nil {
		t.Fatal("expected to find symbol ExportedFunc, got nil")
	}
	if sym.Name != "ExportedFunc" {
		t.Errorf("expected name ExportedFunc, got %s", sym.Name)
	}
}