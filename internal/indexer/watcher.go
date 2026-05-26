package indexer

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/weicheng/code-wiki/internal/indexer/languages"
)

type Watcher struct {
	storeManager *GraphStoreManager
	repoPath     string
	repoID       string
	fsWatcher    *fsnotify.Watcher
	stopCh       chan struct{}
}

func NewWatcher(storeManager *GraphStoreManager, repoPath, repoID string) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create fs watcher: %w", err)
	}
	return &Watcher{
		storeManager: storeManager,
		repoPath:     repoPath,
		repoID:       repoID,
		fsWatcher:    fw,
		stopCh:       make(chan struct{}),
	}, nil
}

func (w *Watcher) Start() error {
	if err := w.fsWatcher.Add(w.repoPath); err != nil {
		return fmt.Errorf("watch repo path: %w", err)
	}
	err := filepath.WalkDir(w.repoPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "build" || d.Name() == ".gradle" {
				return filepath.SkipDir
			}
			return w.fsWatcher.Add(path)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk repo dir: %w", err)
	}

	go w.eventLoop()
	return nil
}

func (w *Watcher) eventLoop() {
	debounceInterval := 2 * time.Second
	ticker := time.NewTicker(debounceInterval)
	defer ticker.Stop()

	pending := make(map[string]bool)

	for {
		select {
		case <-w.stopCh:
			return
		case _, ok := <-w.fsWatcher.Events:
			if !ok {
				return
			}
		case <-ticker.C:
			if len(pending) == 0 {
				continue
			}
			files := make([]string, 0, len(pending))
			for f := range pending {
				files = append(files, f)
				delete(pending, f)
			}
			w.reindexFiles(files)
		case _, ok := <-w.fsWatcher.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *Watcher) reindexFiles(files []string) {
	store, err := w.storeManager.GetStore(w.repoID)
	if err != nil {
		slog.Error("get store for reindex", "error", err)
		return
	}

	for _, f := range files {
		if _, statErr := os.Stat(f); os.IsNotExist(statErr) {
			if delErr := store.DeleteByFilePath(f); delErr != nil {
				slog.Error("delete symbols for file", "file", f, "error", delErr)
			}
			if delErr := store.DeleteEdgesByFilePath(f); delErr != nil {
				slog.Error("delete edges for file", "file", f, "error", delErr)
			}
			continue
		}

		parser, ok := languages.GetParser(f)
		if !ok {
			continue
		}
		content, readErr := os.ReadFile(f)
		if readErr != nil {
			slog.Error("read file for reindex", "file", f, "error", readErr)
			continue
		}
		symbols, edges, refs, parseErr := parser.ParseFile(f, content)
		if parseErr != nil {
			slog.Error("parse file for reindex", "file", f, "error", parseErr)
			continue
		}

		if delErr := store.DeleteByFilePath(f); delErr != nil {
			slog.Error("delete old symbols", "file", f, "error", delErr)
		}
		if delErr := store.DeleteEdgesByFilePath(f); delErr != nil {
			slog.Error("delete old edges", "file", f, "error", delErr)
		}

		for _, s := range symbols {
			s.RepoID = w.repoID
		}
		for _, e := range edges {
			e.RepoID = w.repoID
		}
		for _, r := range refs {
			r.RepoID = w.repoID
		}

		if len(symbols) > 0 {
			if insErr := store.InsertSymbols(symbols); insErr != nil {
				slog.Error("insert symbols", "file", f, "error", insErr)
			}
		}
		if len(edges) > 0 {
			if insErr := store.InsertEdges(edges); insErr != nil {
				slog.Error("insert edges", "file", f, "error", insErr)
			}
		}
		if len(refs) > 0 {
			if insErr := store.InsertUnresolvedRefs(refs); insErr != nil {
				slog.Error("insert unresolved refs", "file", f, "error", insErr)
			}
		}
	}
}

func (w *Watcher) Stop() {
	close(w.stopCh)
	w.fsWatcher.Close()
}