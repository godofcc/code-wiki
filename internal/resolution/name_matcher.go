package resolution

import (
	"strings"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type SymbolMatch struct {
	Symbol     *models.Symbol
	Confidence float64
	Method     string
}

type NameMatcher struct {
	store *indexer.GraphStore
}

func NewNameMatcher(store *indexer.GraphStore) *NameMatcher {
	return &NameMatcher{store: store}
}

func (m *NameMatcher) Match(repoID, symbolName, context string) ([]*SymbolMatch, error) {
	var matches []*SymbolMatch

	symbols, err := m.store.Search(symbolName, 20, 0)
	if err != nil {
		return nil, err
	}

	for _, sym := range symbols {
		if sym.RepoID != repoID {
			continue
		}

		switch {
		case sym.Name == symbolName && sym.QualifiedName == symbolName:
			matches = append(matches, &SymbolMatch{
				Symbol:     sym,
				Confidence: 0.9,
				Method:     "exact",
			})
		case sym.Name == symbolName:
			matches = append(matches, &SymbolMatch{
				Symbol:     sym,
				Confidence: 0.6,
				Method:     "name_match",
			})
		case strings.Contains(strings.ToLower(sym.Name), strings.ToLower(symbolName)):
			matches = append(matches, &SymbolMatch{
				Symbol:     sym,
				Confidence: 0.3,
				Method:     "fuzzy",
			})
		}
	}

	return matches, nil
}