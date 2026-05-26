package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/weicheng/code-wiki/internal/cli"
	"github.com/weicheng/code-wiki/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "server":
		cli.RunServer(cfg)
	case "init":
		repoPath := ""
		for i := 2; i < len(os.Args); i++ {
			if os.Args[i] == "-i" || os.Args[i] == "--input" {
				if i+1 < len(os.Args) {
					repoPath = os.Args[i+1]
					i++
				}
			}
		}
		if repoPath == "" {
			slog.Error("-i flag is required")
			fmt.Fprintln(os.Stderr, "Usage: code-wiki init -i <repo_path>")
			os.Exit(1)
		}
		cli.RunInit(repoPath, cfg)
	case "help", "--help", "-h":
		printUsage()
	default:
		slog.Error("unknown command", "command", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`code-wiki - Code knowledge base and documentation generator

Usage:
  code-wiki <command> [flags]

Commands:
  server    Start the HTTP API server
  init      Parse a local repository and index its symbols

Flags for 'init':
  -i, --input <path>   Path to the local repository (required)

Examples:
  code-wiki server                     Start the API server on :8080
  PORT=3000 code-wiki server            Start on a custom port
  code-wiki init -i /path/to/project   Index a repository

Environment Variables:
  PORT            Server port (default: 8080)
  DB_PATH         SQLite database path (default: ./data/codewiki.db)
  JWT_SECRET      Secret for JWT tokens (required)
  AI_PROVIDER     AI provider: openai or anthropic (default: openai)
  AI_API_KEY      AI provider API key
  AI_MODEL        AI model name (default: gpt-4o-mini)
  AI_BASE_URL     AI provider base URL
  ALLOWED_ORIGINS  CORS origins (default: http://localhost:3000,http://localhost:5173)
  DATA_DIR        Data directory (default: ./data)
  INDEX_WORKERS   Number of parallel index workers (default: 10)`)
}