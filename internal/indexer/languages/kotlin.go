package languages

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/weicheng/code-wiki/internal/models"
)

type KotlinParser struct{}

func init() {
	Register(&KotlinParser{})
}

func (p *KotlinParser) SupportedExtensions() []string {
	return []string{".kt", ".kts"}
}

var (
	kotlinClassRe = regexp.MustCompile(`(?m)(?:class|interface|object)\s+(\w+)`)
	kotlinFuncRe  = regexp.MustCompile(`(?m)fun\s+(?:<[^>]+>\s+)?(\w+)\s*\(`)
)

func (p *KotlinParser) ParseFile(filePath string, content []byte) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	text := string(content)
	lines := strings.Split(text, "\n")

	var symbols []*models.Symbol

	for _, match := range kotlinClassRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[match[2]:match[3]]
		line := strings.Count(text[:match[0]], "\n") + 1
		symbols = append(symbols, &models.Symbol{
			ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(line)),
			Name:          name,
			QualifiedName: name,
			Kind:          models.SymbolClass,
			FilePath:      filePath,
			StartLine:     line,
			EndLine:       line,
			Language:      "kotlin",
		})
	}

	for _, match := range kotlinFuncRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[match[2]:match[3]]
		line := strings.Count(text[:match[0]], "\n") + 1
		if name == "" {
			continue
		}
		endLine := line
		if len(lines) > line {
			endLine = line + min(len(lines)-line, 5)
		}
		symbols = append(symbols, &models.Symbol{
			ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(line)),
			Name:          name,
			QualifiedName: name,
			Kind:          models.SymbolMethod,
			FilePath:      filePath,
			StartLine:     line,
			EndLine:       endLine,
			Language:      "kotlin",
		})
	}

	return symbols, nil, nil, nil
}

func (p *KotlinParser) ParseDirectory(dirPath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var allSymbols []*models.Symbol
	var allEdges []*models.Edge
	var allRefs []*models.UnresolvedRef

	err := filepath.WalkDir(dirPath, func(path string, info os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".kt" && ext != ".kts" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read file %s: %w", path, err)
		}
		symbols, edges, refs, err := p.ParseFile(path, content)
		if err != nil {
			return nil
		}
		allSymbols = append(allSymbols, symbols...)
		allEdges = append(allEdges, edges...)
		allRefs = append(allRefs, refs...)
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return allSymbols, allEdges, allRefs, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}