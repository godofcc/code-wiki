package indexer

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type GraphStoreManager struct {
	mu      sync.RWMutex
	stores  map[string]*GraphStore
	dataDir string
}

func NewGraphStoreManager(dataDir string) *GraphStoreManager {
	reposDir := filepath.Join(dataDir, "repos")
	os.MkdirAll(reposDir, 0o755)
	return &GraphStoreManager{
		stores:  make(map[string]*GraphStore),
		dataDir: reposDir,
	}
}

func (m *GraphStoreManager) GetStore(repoID string) (*GraphStore, error) {
	m.mu.RLock()
	store, ok := m.stores[repoID]
	m.mu.RUnlock()

	if ok {
		return store, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if store, ok := m.stores[repoID]; ok {
		return store, nil
	}

	dbPath := filepath.Join(m.dataDir, repoID+".db")
	newStore, err := NewGraphStore(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open graph store for repo %s: %w", repoID, err)
	}
	m.stores[repoID] = newStore
	return newStore, nil
}

func (m *GraphStoreManager) CloseAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error
	for id, store := range m.stores {
		if err := store.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(m.stores, id)
	}
	return firstErr
}

func (m *GraphStoreManager) RemoveStore(repoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	store, ok := m.stores[repoID]
	if ok {
		if err := store.Close(); err != nil {
			return err
		}
		delete(m.stores, repoID)
	}
	return nil
}