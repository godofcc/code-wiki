package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/weicheng/code-wiki/internal/indexer/languages"
	"github.com/weicheng/code-wiki/internal/models"
)

func TestParser_ParseFile_JavaClass(t *testing.T) {
	dir := t.TempDir()
	content := `package com.example;
public class HelloWorld {
    public void greet(String name) {
        System.out.println("Hello, " + name);
    }
}`
	filePath := filepath.Join(dir, "HelloWorld.java")
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	parser, ok := languages.GetParser(filePath)
	if !ok {
		t.Fatal("expected parser for .java file")
	}

	symbols, _, _, err := parser.ParseFile(filePath, []byte(content))
	if err != nil {
		t.Fatalf("ParseFile() error: %v", err)
	}
	if len(symbols) == 0 {
		t.Fatal("expected at least one symbol, got none")
	}
	foundClass := false
	foundMethod := false
	for _, sym := range symbols {
		if sym.Kind == models.SymbolClass && sym.Name == "HelloWorld" {
			foundClass = true
		}
		if sym.Kind == models.SymbolMethod && sym.Name == "greet" {
			foundMethod = true
		}
	}
	if !foundClass {
		t.Error("expected HelloWorld class symbol")
	}
	if !foundMethod {
		t.Error("expected greet method symbol")
	}
}

func TestParser_ParseFile_UnsupportedExtension(t *testing.T) {
	_, ok := languages.GetParser("/tmp/test.xyz")
	if ok {
		t.Fatal("expected no parser for .xyz extension")
	}
}