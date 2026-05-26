package callgraph

import (
	"testing"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

func TestGetCallGraph(t *testing.T) {
	tmpDir := t.TempDir()
	storeManager := indexer.NewGraphStoreManager(tmpDir)
	store, err := storeManager.GetStore("default")
	if err != nil {
		t.Fatal(err)
	}

	classA := &models.Symbol{ID: "sym-A", Name: "ClassA", QualifiedName: "ClassA", Kind: models.SymbolClass, FilePath: "A.java", StartLine: 1, EndLine: 10}
	methodFoo := &models.Symbol{ID: "sym-foo", Name: "foo", QualifiedName: "ClassA.foo", Kind: models.SymbolMethod, FilePath: "A.java", StartLine: 3, EndLine: 5}
	methodBar := &models.Symbol{ID: "sym-bar", Name: "bar", QualifiedName: "ClassB.bar", Kind: models.SymbolMethod, FilePath: "B.java", StartLine: 2, EndLine: 4}
	if err := store.InsertSymbols([]*models.Symbol{classA, methodFoo, methodBar}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertEdges([]*models.Edge{{ID: "e1", SourceID: "sym-foo", TargetID: "sym-bar", Type: models.EdgeCalls, Provenance: "test"}}); err != nil {
		t.Fatal(err)
	}

	svc := NewService(storeManager)

	graph, err := svc.GetCallGraph("default", "sym-foo", DirectionDown, 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(graph.Nodes) == 0 {
		t.Fatal("expected at least one node")
	}

	foundFoo := false
	for _, n := range graph.Nodes {
		if n.Name == "ClassA.foo" {
			foundFoo = true
		}
	}
	if !foundFoo {
		t.Fatal("expected to find node 'ClassA.foo'")
	}

	if len(graph.Edges) == 0 {
		t.Fatal("expected at least one edge")
	}
}