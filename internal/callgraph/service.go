package callgraph

import (
	"github.com/weicheng/code-wiki/internal/indexer"
)

type Direction string

const (
	DirectionUp   Direction = "upstream"
	DirectionDown Direction = "downstream"
	DirectionBoth Direction = "both"
)

type CallGraphNode struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	FilePath  string `json:"file_path"`
	StartLine int    `json:"start_line"`
}

type CallGraphEdge struct {
	FromID   string `json:"from_id"`
	ToID     string `json:"to_id"`
	EdgeType string `json:"edge_type"`
}

type CallGraph struct {
	Nodes []CallGraphNode `json:"nodes"`
	Edges []CallGraphEdge `json:"edges"`
}

type Service struct {
	storeManager *indexer.GraphStoreManager
}

func NewService(storeManager *indexer.GraphStoreManager) *Service {
	return &Service{storeManager: storeManager}
}

func (s *Service) GetCallGraph(repoID, symbolID string, direction Direction, depth int) (*CallGraph, error) {
	store, err := s.storeManager.GetStore(repoID)
	if err != nil {
		return nil, err
	}

	startSym, err := store.GetSymbolByID(symbolID)
	if err != nil {
		return nil, err
	}
	if startSym == nil {
		return &CallGraph{}, nil
	}

	visited := map[string]bool{symbolID: true}
	nodes := []CallGraphNode{
		{ID: startSym.ID, Name: startSym.QualifiedName, Kind: string(startSym.Kind), FilePath: startSym.FilePath, StartLine: startSym.StartLine},
	}
	var edges []CallGraphEdge

	var traverse func(id string, currentDepth int)
	traverse = func(id string, currentDepth int) {
		if currentDepth >= depth {
			return
		}

		if direction == DirectionDown || direction == DirectionBoth {
			related, err := store.GetCallees(id, 100)
			if err == nil {
				for _, sym := range related {
					if !visited[sym.ID] {
						visited[sym.ID] = true
						nodes = append(nodes, CallGraphNode{
							ID: sym.ID, Name: sym.QualifiedName, Kind: string(sym.Kind),
							FilePath: sym.FilePath, StartLine: sym.StartLine,
						})
						edges = append(edges, CallGraphEdge{FromID: id, ToID: sym.ID, EdgeType: "calls"})
						traverse(sym.ID, currentDepth+1)
					}
				}
			}
		}

		if direction == DirectionUp || direction == DirectionBoth {
			related, err := store.GetCallers(id, 100)
			if err == nil {
				for _, sym := range related {
					if !visited[sym.ID] {
						visited[sym.ID] = true
						nodes = append(nodes, CallGraphNode{
							ID: sym.ID, Name: sym.QualifiedName, Kind: string(sym.Kind),
							FilePath: sym.FilePath, StartLine: sym.StartLine,
						})
						edges = append(edges, CallGraphEdge{FromID: sym.ID, ToID: id, EdgeType: "calls"})
						traverse(sym.ID, currentDepth+1)
					}
				}
			}
		}
	}

	traverse(symbolID, 0)
	return &CallGraph{Nodes: nodes, Edges: edges}, nil
}