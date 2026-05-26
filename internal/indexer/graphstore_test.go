package indexer

import (
	"path/filepath"
	"testing"

	"github.com/weicheng/code-wiki/internal/models"
)

func TestGraphStore_InsertAndSearch(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := NewGraphStore(dbPath)
	if err != nil {
		t.Fatalf("NewGraphStore(): %v", err)
	}
	defer store.Close()

	sym := &models.Symbol{
		ID:        "sym-001",
		Name:      "calculateTotal",
		Kind:      models.SymbolMethod,
		FilePath:  "src/main/Main.java",
		StartLine: 10,
		EndLine:   20,
	}
	if err := store.InsertSymbols([]*models.Symbol{sym}); err != nil {
		t.Fatalf("InsertSymbols(): %v", err)
	}

	results, err := store.Search("calculateTotal", 10, 0)
	if err != nil {
		t.Fatalf("Search(): %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one search result")
	}
	if results[0].Name != "calculateTotal" {
		t.Errorf("expected calculateTotal, got %s", results[0].Name)
	}
}

func TestGraphStore_BatchInsert(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test_batch.db")
	store, err := NewGraphStore(dbPath)
	if err != nil {
		t.Fatalf("NewGraphStore(): %v", err)
	}
	defer store.Close()

	symbols := []*models.Symbol{
		{ID: "s1", Name: "funcA", Kind: models.SymbolFunction, FilePath: "a.java", StartLine: 1, EndLine: 5},
		{ID: "s2", Name: "funcB", Kind: models.SymbolFunction, FilePath: "b.java", StartLine: 1, EndLine: 5},
	}
	if err := store.InsertSymbols(symbols); err != nil {
		t.Fatalf("InsertSymbols(): %v", err)
	}
	results, _ := store.Search("funcA", 10, 0)
	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
}

func TestGraphStore_FuzzSearch(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test_fuzz.db")
	store, err := NewGraphStore(dbPath)
	if err != nil {
		t.Fatalf("NewGraphStore(): %v", err)
	}
	defer store.Close()

	sym := &models.Symbol{
		ID:        "sym-002",
		Name:      "handleRequest",
		Kind:      models.SymbolMethod,
		FilePath:  "server.go",
		StartLine: 20,
		EndLine:   30,
	}
	if err := store.InsertSymbols([]*models.Symbol{sym}); err != nil {
		t.Fatalf("InsertSymbols(): %v", err)
	}

	results, err := store.FuzzSearch("Handle", 10, 0)
	if err != nil {
		t.Fatalf("FuzzSearch(): %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one fuzz search result")
	}
	if results[0].Name != "handleRequest" {
		t.Errorf("expected handleRequest, got %s", results[0].Name)
	}
}