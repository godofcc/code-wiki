package resolution

import (
	"strings"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type ImportResolver struct {
	store *indexer.GraphStore
}

func NewImportResolver(store *indexer.GraphStore) *ImportResolver {
	return &ImportResolver{store: store}
}

func (r *ImportResolver) Resolve(repoID, importPath, symbolName string) (*models.Symbol, error) {
	parts := strings.Split(importPath, ".")
	if len(parts) > 0 {
		lastPart := parts[len(parts)-1]
		if lastPart == symbolName || lastPart == "*" {
			qualifiedName := strings.Join(parts[:len(parts)-1], ".") + "::" + symbolName
			sym, err := r.store.GetSymbolByQualifiedName(qualifiedName)
			if err == nil && sym != nil {
				return sym, nil
			}
		}
	}

	symbols, err := r.store.Search(symbolName, 10, 0)
	if err != nil {
		return nil, err
	}
	for _, sym := range symbols {
		if sym.Name == symbolName && sym.RepoID == repoID {
			return sym, nil
		}
	}

	return nil, nil
}