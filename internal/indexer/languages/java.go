package languages

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/java"
	"github.com/weicheng/code-wiki/internal/models"
)

type JavaParser struct{}

func init() {
	Register(&JavaParser{})
}

func (p *JavaParser) SupportedExtensions() []string {
	return []string{".java"}
}

func (p *JavaParser) ParseFile(filePath string, content []byte) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(java.GetLanguage())
	defer parser.Close()

	tree, err := parser.ParseCtx(context.Background(), nil, content)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("parse file %s: %w", filePath, err)
	}
	defer tree.Close()

	return p.extractFromAST(tree.RootNode(), content, filePath)
}

func (p *JavaParser) ParseDirectory(dirPath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var allSymbols []*models.Symbol
	var allEdges []*models.Edge
	var allRefs []*models.UnresolvedRef

	err := filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "build" || name == "target" || name == ".gradle" {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".java" {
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

func (p *JavaParser) extractFromAST(root *sitter.Node, content []byte, filePath string) ([]*models.Symbol, []*models.Edge, []*models.UnresolvedRef, error) {
	var symbols []*models.Symbol
	var edges []*models.Edge
	var refs []*models.UnresolvedRef
	var currentClassID string

	cursor := sitter.NewTreeCursor(root)
	defer cursor.Close()

	for {
		node := cursor.CurrentNode()

		switch node.Type() {
		case "class_declaration", "interface_declaration", "enum_declaration":
			sym := p.extractClassSymbol(node, content, filePath)
			if sym != nil {
				symbols = append(symbols, sym)
				currentClassID = sym.ID

				if node.Type() == "class_declaration" {
					pEdges, pRefs := p.extractClassEdges(node, content, filePath, sym)
					edges = append(edges, pEdges...)
					refs = append(refs, pRefs...)
				}
				if node.Type() == "interface_declaration" {
					pRefs2 := p.extractInterfaceEdges(node, content, filePath, sym)
					refs = append(refs, pRefs2...)
				}
			}
		case "method_declaration":
			sym := p.extractMethodSymbol(node, content, filePath)
			if sym != nil {
				if currentClassID != "" {
					sym.QualifiedName = currentClassID + "::" + sym.Name
					edges = append(edges, &models.Edge{
						ID:         hashID(currentClassID+"_contains_"+sym.ID),
						SourceID:   currentClassID,
						TargetID:   sym.ID,
						Type:       models.EdgeContains,
						Provenance: "tree-sitter",
						FilePath:   filePath,
						StartLine:  int(node.StartPoint().Row) + 1,
					})
				}
				symbols = append(symbols, sym)

				mEdges, mRefs := p.extractMethodEdges(node, content, filePath, sym)
				edges = append(edges, mEdges...)
				refs = append(refs, mRefs...)
			}
		case "import_declaration":
			_, ref := p.extractImport(node, content, filePath)
			if ref != nil {
				refs = append(refs, ref)
			}
		case "field_declaration":
			sym := p.extractFieldSymbol(node, content, filePath, currentClassID)
			if sym != nil {
				symbols = append(symbols, sym)
				if currentClassID != "" {
					edges = append(edges, &models.Edge{
						ID:         hashID(currentClassID+"_contains_"+sym.ID),
						SourceID:   currentClassID,
						TargetID:   sym.ID,
						Type:       models.EdgeContains,
						Provenance: "tree-sitter",
						FilePath:   filePath,
						StartLine:  int(node.StartPoint().Row) + 1,
					})
				}
			}
		}

		if !cursor.GoToFirstChild() {
			for !cursor.GoToNextSibling() {
				if !cursor.GoToParent() {
					return symbols, edges, refs, nil
				}
			}
		}
	}
}

func (p *JavaParser) extractClassSymbol(node *sitter.Node, content []byte, filePath string) *models.Symbol {
	name := ""
	var modifiers []string
	childCount := node.NamedChildCount()
	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "identifier":
			if name == "" {
				name = child.Content(content)
			}
		case "modifiers":
			modifiers = extractModifiers(child, content)
		}
	}

	kind := models.SymbolClass
	if node.Type() == "interface_declaration" {
		kind = models.SymbolInterface
	} else if node.Type() == "enum_declaration" {
		kind = models.SymbolEnum
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	visibility := "package"
	isAbstract := false
	for _, mod := range modifiers {
		switch mod {
		case "public":
			visibility = "public"
		case "private":
			visibility = "private"
		case "protected":
			visibility = "protected"
		case "abstract":
			isAbstract = true
		}
	}

	return &models.Symbol{
		ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(startLine)),
		Name:          name,
		QualifiedName: name,
		Kind:          kind,
		FilePath:      filePath,
		StartLine:     startLine,
		EndLine:       endLine,
		Language:      "java",
		Visibility:    visibility,
		IsAbstract:    isAbstract,
		IsExported:    visibility == "public",
	}
}

func (p *JavaParser) extractMethodSymbol(node *sitter.Node, content []byte, filePath string) *models.Symbol {
	name := ""
	var returnType string
	var modifiers []string
	var params []string
	childCount := node.NamedChildCount()

	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "identifier":
			if name == "" {
				name = child.Content(content)
			}
		case "formal_parameters":
			params = extractParameters(child, content)
		case "type_identifier", "void_type", "primitive_type":
			returnType = child.Content(content)
		case "modifiers":
			modifiers = extractModifiers(child, content)
		}
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	visibility := "package"
	isStatic := false
	isAbstract := false
	for _, mod := range modifiers {
		switch mod {
		case "public":
			visibility = "public"
		case "private":
			visibility = "private"
		case "protected":
			visibility = "protected"
		case "static":
			isStatic = true
		case "abstract":
			isAbstract = true
		}
	}

	sig := fmt.Sprintf("%s(%s)", name, strings.Join(params, ", "))
	if returnType != "" {
		sig = returnType + " " + sig
	}

	return &models.Symbol{
		ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(startLine)),
		Name:          name,
		QualifiedName: name,
		Kind:          models.SymbolMethod,
		FilePath:      filePath,
		StartLine:     startLine,
		EndLine:       endLine,
		Language:      "java",
		Visibility:    visibility,
		IsStatic:      isStatic,
		IsAbstract:    isAbstract,
		IsExported:    visibility == "public",
		Signature:     sig,
	}
}

func (p *JavaParser) extractFieldSymbol(node *sitter.Node, content []byte, filePath string, classID string) *models.Symbol {
	childCount := node.NamedChildCount()
	var name string
	var fieldType string
	var modifiers []string

	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "variable_declarator":
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				sub := child.NamedChild(int(j))
				if sub.Type() == "identifier" && name == "" {
					name = sub.Content(content)
				}
			}
		case "type_identifier", "primitive_type":
			if fieldType == "" {
				fieldType = child.Content(content)
			}
		case "modifiers":
			modifiers = extractModifiers(child, content)
		}
	}

	if name == "" {
		return nil
	}

	startLine := int(node.StartPoint().Row) + 1
	visibility := "package"
	isStatic := false
	for _, mod := range modifiers {
		switch mod {
		case "public":
			visibility = "public"
		case "private":
			visibility = "private"
		case "protected":
			visibility = "protected"
		case "static":
			isStatic = true
		}
	}

	kind := models.SymbolField
	if isStatic {
		kind = models.SymbolProperty
	}

	return &models.Symbol{
		ID:            hashID(filePath + "::" + name + ":" + fmt.Sprint(startLine)),
		Name:          name,
		QualifiedName: name,
		Kind:          kind,
		FilePath:      filePath,
		StartLine:     startLine,
		EndLine:       startLine,
		Language:      "java",
		Visibility:    visibility,
		IsStatic:      isStatic,
		IsExported:    visibility == "public",
		Signature:     fieldType,
	}
}

func (p *JavaParser) extractClassEdges(node *sitter.Node, content []byte, filePath string, classSym *models.Symbol) ([]*models.Edge, []*models.UnresolvedRef) {
	var edges []*models.Edge
	var refs []*models.UnresolvedRef

	childCount := node.NamedChildCount()
	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		switch child.Type() {
		case "superclass":
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				sc := child.NamedChild(int(j))
				if sc.Type() == "type_identifier" {
					targetName := sc.Content(content)
					targetID := hashID(filePath + "::" + targetName + ":0")
					edges = append(edges, &models.Edge{
						ID:         hashID(classSym.ID + "_extends_" + targetName),
						SourceID:   classSym.ID,
						TargetID:   targetID,
						Type:       models.EdgeExtends,
						Provenance: "tree-sitter",
						FilePath:  filePath,
						StartLine:  int(sc.StartPoint().Row) + 1,
					})
					refs = append(refs, &models.UnresolvedRef{
						ID:         models.NewID(),
						FilePath:   filePath,
						Line:       int(sc.StartPoint().Row) + 1,
						SymbolName: targetName,
						Context:    "extends",
					})
				}
			}
		case "super_interfaces":
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				iface := child.NamedChild(int(j))
				if iface.Type() == "type_identifier" {
					ifaceName := iface.Content(content)
					targetID := hashID(filePath + "::" + ifaceName + ":0")
					edges = append(edges, &models.Edge{
						ID:         hashID(classSym.ID + "_implements_" + ifaceName),
						SourceID:   classSym.ID,
						TargetID:   targetID,
						Type:       models.EdgeImplements,
						Provenance: "tree-sitter",
						FilePath:  filePath,
						StartLine:  int(iface.StartPoint().Row) + 1,
					})
					refs = append(refs, &models.UnresolvedRef{
						ID:         models.NewID(),
						FilePath:   filePath,
						Line:       int(iface.StartPoint().Row) + 1,
						SymbolName: ifaceName,
						Context:    "implements",
					})
				}
			}
		}
	}

	return edges, refs
}

func (p *JavaParser) extractInterfaceEdges(node *sitter.Node, content []byte, filePath string, ifaceSym *models.Symbol) []*models.UnresolvedRef {
	var refs []*models.UnresolvedRef
	childCount := node.NamedChildCount()
	for i := uint32(0); i < childCount; i++ {
		child := node.NamedChild(int(i))
		if child.Type() == "extends_interfaces" {
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				ext := child.NamedChild(int(j))
				if ext.Type() == "type_identifier" {
					extName := ext.Content(content)
					refs = append(refs, &models.UnresolvedRef{
						ID:         models.NewID(),
						FilePath:   filePath,
						Line:       int(ext.StartPoint().Row) + 1,
						SymbolName: extName,
						Context:    "interface_extends",
					})
				}
			}
		}
	}
	return refs
}

func (p *JavaParser) extractMethodEdges(node *sitter.Node, content []byte, filePath string, methodSym *models.Symbol) ([]*models.Edge, []*models.UnresolvedRef) {
	var edges []*models.Edge
	var refs []*models.UnresolvedRef

	visitor := func(n *sitter.Node) {
		switch n.Type() {
		case "method_invocation":
			methodName := ""
			for i := uint32(0); i < n.NamedChildCount(); i++ {
				child := n.NamedChild(int(i))
				if child.Type() == "identifier" && methodName == "" {
					methodName = child.Content(content)
				}
			}
			if methodName != "" {
				callID := hashID(filePath + "::" + methodName + ":0")
				edges = append(edges, &models.Edge{
					ID:         models.NewID(),
					SourceID:   methodSym.ID,
					TargetID:   callID,
					Type:       models.EdgeCalls,
					Provenance: "tree-sitter",
					FilePath:  filePath,
					StartLine:  int(n.StartPoint().Row) + 1,
				})
				refs = append(refs, &models.UnresolvedRef{
					ID:         models.NewID(),
					FilePath:   filePath,
					Line:       int(n.StartPoint().Row) + 1,
					SymbolName: methodName,
					Context:    "call",
				})
			}
		case "object_creation_expression":
			for i := uint32(0); i < n.NamedChildCount(); i++ {
				child := n.NamedChild(int(i))
				if child.Type() == "type_identifier" {
					typeName := child.Content(content)
					targetID := hashID(filePath + "::" + typeName + ":0")
					edges = append(edges, &models.Edge{
						ID:         models.NewID(),
						SourceID:   methodSym.ID,
						TargetID:   targetID,
						Type:       models.EdgeInstantiates,
						Provenance: "tree-sitter",
						FilePath:  filePath,
						StartLine:  int(n.StartPoint().Row) + 1,
					})
				}
			}
		case "type_identifier":
			if n.Parent() != nil {
				parentType := n.Parent().Type()
				if parentType == "local_variable_declaration" || parentType == "field_declaration" {
					typeName := n.Content(content)
					edges = append(edges, &models.Edge{
						ID:         models.NewID(),
						SourceID:   methodSym.ID,
						TargetID:   hashID(filePath + "::" + typeName + ":0"),
						Type:       models.EdgeTypeOf,
						Provenance: "tree-sitter",
						FilePath:  filePath,
						StartLine:  int(n.StartPoint().Row) + 1,
					})
				}
			}
		}
	}

	walkTree(node, visitor)
	return edges, refs
}

func (p *JavaParser) extractImport(node *sitter.Node, content []byte, filePath string) (*models.Edge, *models.UnresolvedRef) {
	startLine := int(node.StartPoint().Row) + 1

	name := ""
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(int(i))
		if child.Type() == "scoped_identifier" || child.Type() == "identifier" {
			name = child.Content(content)
			break
		}
	}
	if name == "" {
		text := node.Content(content)
		text = strings.TrimPrefix(text, "import ")
		text = strings.TrimSuffix(text, ";")
		name = strings.TrimSpace(text)
	}

	return nil, &models.UnresolvedRef{
		ID:         models.NewID(),
		FilePath:   filePath,
		Line:       startLine,
		SymbolName: name,
		ImportPath: name,
		Context:    "import",
	}
}

func extractModifiers(node *sitter.Node, content []byte) []string {
	var mods []string
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(int(i))
		if child.Type() == "marker_annotation" || child.Type() == "annotation" {
			continue
		}
		mods = append(mods, child.Content(content))
	}
	return mods
}

func extractParameters(paramsNode *sitter.Node, content []byte) []string {
	var params []string
	for i := uint32(0); i < paramsNode.NamedChildCount(); i++ {
		child := paramsNode.NamedChild(int(i))
		if child.Type() == "formal_parameter" {
			for j := uint32(0); j < child.NamedChildCount(); j++ {
				sub := child.NamedChild(int(j))
				if sub.Type() == "type_identifier" || sub.Type() == "primitive_type" {
					params = append(params, sub.Content(content))
					break
				}
			}
		}
	}
	return params
}

func walkTree(node *sitter.Node, fn func(*sitter.Node)) {
	fn(node)
	for i := uint32(0); i < node.NamedChildCount(); i++ {
		walkTree(node.NamedChild(int(i)), fn)
	}
}

func hashID(input string) string {
	h := sha256.Sum256([]byte(input))
	return fmt.Sprintf("%x", h[:16])
}