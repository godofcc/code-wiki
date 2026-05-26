package resolution

import (
	"log/slog"

	"github.com/weicheng/code-wiki/internal/indexer"
	"github.com/weicheng/code-wiki/internal/models"
)

type Resolver struct {
	importResolver    *ImportResolver
	frameworkResolver *FrameworkResolver
	nameMatcher       *NameMatcher
	store             *indexer.GraphStore
}

func NewResolver(store *indexer.GraphStore) *Resolver {
	return &Resolver{
		importResolver:    NewImportResolver(store),
		frameworkResolver: NewFrameworkResolver(),
		nameMatcher:       NewNameMatcher(store),
		store:             store,
	}
}

type ResolveResult struct {
	Resolved   int
	Unresolved int
	Errors     []error
}

func (r *Resolver) ResolveAll(repoID string) (*ResolveResult, error) {
	refs, err := r.store.GetUnresolvedRefs(repoID)
	if err != nil {
		return nil, err
	}

	result := &ResolveResult{}
	var stillUnresolved []*models.UnresolvedRef

	for _, ref := range refs {
		resolved := false

		if ref.ImportPath != "" {
			sym, err := r.importResolver.Resolve(repoID, ref.ImportPath, ref.SymbolName)
			if err == nil && sym != nil {
				edge := &models.Edge{
					ID:            models.NewID(),
					SourceID:      ref.ID,
					TargetID:      sym.ID,
					Type:          models.EdgeImports,
					Provenance:    "heuristic",
					SynthesizedBy: "import_resolver",
					FilePath:      ref.FilePath,
					StartLine:     ref.Line,
					RepoID:        repoID,
				}
				if insErr := r.store.InsertEdges([]*models.Edge{edge}); insErr != nil {
					slog.Error("insert resolved edge", "error", insErr)
				}
				resolved = true
				result.Resolved++
			}
		}

		if !resolved {
			matches, err := r.nameMatcher.Match(repoID, ref.SymbolName, ref.Context)
			if err == nil && len(matches) > 0 {
				best := matches[0]
				if best.Confidence >= 0.5 {
					edgeType := models.EdgeReferences
					if ref.Context == "call" {
						edgeType = models.EdgeCalls
					}
					edge := &models.Edge{
						ID:            models.NewID(),
						SourceID:      ref.ID,
						TargetID:      best.Symbol.ID,
						Type:          edgeType,
						Provenance:    "heuristic",
						SynthesizedBy: "name_matcher",
						FilePath:      ref.FilePath,
						StartLine:     ref.Line,
						RepoID:        repoID,
					}
					if insErr := r.store.InsertEdges([]*models.Edge{edge}); insErr != nil {
						slog.Error("insert name-resolved edge", "error", insErr)
					}
					resolved = true
					result.Resolved++
				}
			}
		}

		if resolved {
			r.store.DeleteUnresolvedRefsByFile(ref.FilePath)
		} else {
			stillUnresolved = append(stillUnresolved, ref)
			result.Unresolved++
		}
	}

	slog.Info("reference resolution complete", "resolved", result.Resolved, "unresolved", result.Unresolved)
	return result, nil
}