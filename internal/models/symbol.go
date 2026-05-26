package models

import "time"

type SymbolKind string

const (
	SymbolFile       SymbolKind = "file"
	SymbolModule     SymbolKind = "module"
	SymbolClass      SymbolKind = "class"
	SymbolStruct     SymbolKind = "struct"
	SymbolInterface  SymbolKind = "interface"
	SymbolTrait      SymbolKind = "trait"
	SymbolFunction   SymbolKind = "function"
	SymbolMethod     SymbolKind = "method"
	SymbolProperty   SymbolKind = "property"
	SymbolField     SymbolKind = "field"
	SymbolVariable   SymbolKind = "variable"
	SymbolConstant   SymbolKind = "constant"
	SymbolEnum       SymbolKind = "enum"
	SymbolEnumMember SymbolKind = "enum_member"
	SymbolTypeAlias  SymbolKind = "type_alias"
	SymbolNamespace  SymbolKind = "namespace"
	SymbolParameter  SymbolKind = "parameter"
	SymbolImport     SymbolKind = "import"
	SymbolExport     SymbolKind = "export"
	SymbolRoute     SymbolKind = "route"
	SymbolComponent SymbolKind = "component"
)

type EdgeType string

const (
	EdgeContains     EdgeType = "contains"
	EdgeCalls        EdgeType = "calls"
	EdgeImports      EdgeType = "imports"
	EdgeExports      EdgeType = "exports"
	EdgeExtends     EdgeType = "extends"
	EdgeImplements   EdgeType = "implements"
	EdgeReferences   EdgeType = "references"
	EdgeTypeOf      EdgeType = "type_of"
	EdgeReturns     EdgeType = "returns"
	EdgeInstantiates EdgeType = "instantiates"
	EdgeOverrides   EdgeType = "overrides"
	EdgeDecorates  EdgeType = "decorates"
)

type Symbol struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	QualifiedName string     `json:"qualified_name"`
	Kind          SymbolKind `json:"kind"`
	FilePath      string     `json:"file_path"`
	StartLine     int        `json:"start_line"`
	EndLine       int        `json:"end_line"`
	Language      string     `json:"language"`
	Visibility    string     `json:"visibility"`
	IsExported    bool       `json:"is_exported"`
	IsAsync       bool       `json:"is_async"`
	IsStatic      bool       `json:"is_static"`
	IsAbstract    bool       `json:"is_abstract"`
	Signature     string     `json:"signature"`
	DocComment    string     `json:"doc_comment"`
	Package       string     `json:"package"`
	RepoID        string     `json:"repo_id"`
}

type Edge struct {
	ID            string   `json:"id"`
	SourceID      string   `json:"source_id"`
	TargetID      string   `json:"target_id"`
	Type          EdgeType `json:"type"`
	Provenance    string   `json:"provenance"`
	SynthesizedBy string   `json:"synthesized_by"`
	FilePath      string   `json:"file_path"`
	StartLine     int      `json:"start_line"`
	RepoID        string   `json:"repo_id"`
}

type File struct {
	ID          string    `json:"id"`
	RepoID      string    `json:"repo_id"`
	Path        string    `json:"path"`
	ContentHash string    `json:"content_hash"`
	Language    string    `json:"language"`
	Size        int64     `json:"size"`
	ModifiedAt  time.Time `json:"modified_at"`
	IndexedAt   time.Time `json:"indexed_at"`
	NodeCount   int       `json:"node_count"`
	ErrorCount  int       `json:"error_count"`
}

type UnresolvedRef struct {
	ID          string    `json:"id"`
	RepoID      string    `json:"repo_id"`
	FilePath    string    `json:"file_path"`
	Line        int       `json:"line"`
	SymbolName  string    `json:"symbol_name"`
	ImportPath  string    `json:"import_path"`
	Context     string    `json:"context"`
	CreatedAt   time.Time `json:"created_at"`
}