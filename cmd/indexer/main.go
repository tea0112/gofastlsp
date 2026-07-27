// cmd/indexer/main.go
// Background indexer that builds the persistent SQLite symbol cache.
// Usage: go run ./cmd/indexer <workspace_dir>
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"fastlsp/pkg/index"
	"fastlsp/pkg/parser"
)

func main() {
	flag.Parse()
	workspace := flag.Arg(0)
	if workspace == "" {
		workspace = "."
	}

	dbPath := os.Getenv("FASTLSP_DB")
	if dbPath == "" {
		home, _ := os.UserHomeDir()
		dbPath = home + "/.cache/fastlsp/symbols.db"
	}

	if err := os.MkdirAll(dbPath[:strings.LastIndex(dbPath, "/")], 0755); err != nil {
		log.Fatal(err)
	}

	store, err := index.NewStore(dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer store.Close()

	if err := buildIndex(workspace, store); err != nil {
		log.Fatalf("build index: %v", err)
	}
	log.Println("indexing complete")
}

func buildIndex(workspace string, store *index.Store) error {
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-json", "-e", "./...")
	cmd.Dir = workspace
	// Discard stderr so broken test files don't crash; -e flag suppresses errors
	cmd.Stderr = nil

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start go list: %w", err)
	}

	dec := json.NewDecoder(stdout)
	maxProcs := runtime.GOMAXPROCS(0)
	if maxProcs > 2 {
		maxProcs = 2 // throttle on low-end PCs
	}
	jobs := make(chan pkgEntry, maxProcs*2)
	var wg sync.WaitGroup

	// Worker pool
	for range maxProcs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pkg := range jobs {
				if len(pkg.GoFiles) == 0 {
					continue
				}
				symbols, err := parser.ExtractSymbols(pkg.ImportPath, pkg.Dir, pkg.GoFiles)
				if err != nil {
					log.Printf("parse %s: %v", pkg.ImportPath, err)
					continue
				}
				if err := store.InsertPackage(pkg.ImportPath, pkg.Dir); err != nil {
					log.Printf("insert pkg %s: %v", pkg.ImportPath, err)
					continue
				}
				if err := store.InsertSymbols(pkg.ImportPath, symbols); err != nil {
					log.Printf("insert symbols for %s: %v", pkg.ImportPath, err)
				}
			}
		}()
	}

	for {
		var pkg pkgEntry
		if err := dec.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			log.Printf("decode: %v", err)
			continue
		}
		// Filter out _test.go files to reduce index size ~30%
		filtered := filterNonTest(pkg.GoFiles)
		if len(filtered) == 0 {
			continue
		}
		pkg.GoFiles = filtered
		jobs <- pkg
	}
	close(jobs)
	wg.Wait()

	return nil
}

type pkgEntry struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	Imports    []string
}

func filterNonTest(files []string) []string {
	out := files[:0]
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			out = append(out, f)
		}
	}
	return out
}