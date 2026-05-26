package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/weicheng/code-wiki/internal/indexer/languages"
	"github.com/weicheng/code-wiki/internal/models"
)

func TestParseKotlinFile(t *testing.T) {
	kotlinCode := `package com.example

class MainActivity : AppCompatActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
    }

    private suspend fun loadData(): Result<Data> {
        return repository.fetchData()
    }
}

object Constants {
    const val TAG = "MainActivity"
}

interface DataSource {
    suspend fun fetch(id: String): Result<Item>
}`

	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "MainActivity.kt")
	if err := os.WriteFile(tmpFile, []byte(kotlinCode), 0644); err != nil {
		t.Fatal(err)
	}

	parser, ok := languages.GetParser(tmpFile)
	if !ok {
		t.Fatal("expected parser for .kt file")
	}

	symbols, _, _, err := parser.ParseFile(tmpFile, []byte(kotlinCode))
	if err != nil {
		t.Fatal(err)
	}

	names := make(map[string]bool)
	for _, s := range symbols {
		names[s.Name] = true
	}

	if !names["MainActivity"] {
		t.Error("expected to find class MainActivity")
	}
	if !names["onCreate"] {
		t.Error("expected to find method onCreate")
	}
	if !names["loadData"] {
		t.Error("expected to find method loadData")
	}
	if !names["Constants"] {
		t.Error("expected to find object Constants")
	}
	if !names["DataSource"] {
		t.Error("expected to find interface DataSource")
	}

	_ = models.SymbolClass
}