package languages

import (
	"path/filepath"
	"sync"

	"github.com/weicheng/code-wiki/internal/models"
)

type LanguageParser interface {
	ParseFile(filePath string, content []byte) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error)
	ParseDirectory(dirPath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error)
	SupportedExtensions() []string
}

var (
	registryMu sync.RWMutex
	registry   = map[string]LanguageParser{}
)

func Register(p LanguageParser) {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, ext := range p.SupportedExtensions() {
		registry[ext] = p
	}
}

func GetParser(filePath string) (LanguageParser, bool) {
	ext := filepath.Ext(filePath)
	registryMu.RLock()
	defer registryMu.RUnlock()
	p, ok := registry[ext]
	return p, ok
}

func AllParsers() map[string]LanguageParser {
	registryMu.RLock()
	defer registryMu.RUnlock()
	result := make(map[string]LanguageParser, len(registry))
	for k, v := range registry {
		result[k] = v
	}
	return result
}