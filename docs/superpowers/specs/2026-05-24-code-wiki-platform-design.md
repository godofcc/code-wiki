# Code Wiki Platform Design Specification

## Overview

Internal team code documentation and knowledge sharing platform for Android Framework development, replacing OpenGrok with modern UI/UX and comprehensive AI capabilities.

## Goals

1. Replace OpenGrok for internal code documentation and knowledge sharing
2. Provide AI-powered code exploration (explanation, search, summarization, Q&A)
3. Support very large codebase (100+ million lines of code)
4. Scale to 50-200 developers with 100-500 concurrent users
5. Self-hosted on company servers with 12+ month timeline

## Tech Stack

**Backend:**
- Go 1.21+ (performance, concurrency, suitable for large-scale systems)
- PostgreSQL 16+ (metadata, user data, indexing state)
- SQLite 3+ (per-repo code knowledge graph with FTS5)
- Redis 7+ (caching, session management)
- Gin (HTTP framework)
- GORM (ORM)

**Frontend:**
- Vue.js 3 + TypeScript
- Vite (build tool)
- Pinia (state management)
- Vue Router (routing)
- Element Plus (UI components)
- Monaco Editor (code display)
- D3.js (call graph visualization)

**AI Integration:**
- OpenAI API or Anthropic API (commercial)
- Context management for large codebase
- Caching strategies to reduce API costs

**Code Analysis:**
- Tree-sitter (AST parsing)
- Custom queries for symbol extraction
- SQLite FTS5 for full-text search
- Call graph analysis (inspired by codegraph)

## Architecture

### Modular Monolith Design

The backend is organized as a monolithic Go application with modular internal packages:

```
backend/
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── api/          # HTTP handlers, routing
│   ├── indexer/      # Code indexing, AST parsing
│   ├── search/       # Search service (full-text + semantic)
│   ├── callgraph/    # Call graph analysis, upstream/downstream
│   ├── ai/           # AI integration, context building
│   ├── auth/         # Authentication, authorization
│   ├── models/       # Data models, database schemas
│   ├── repository/   # Database operations
│   ├── config/       # Configuration management
│   └── middleware/   # HTTP middleware (logging, auth)
├── pkg/
│   └── shared/       # Shared utilities
├── migrations/       # Database migrations
├── scripts/          # Utility scripts
└── go.mod
```

### Frontend Structure

```
frontend/
├── src/
│   ├── components/   # Vue components
│   ├── views/        # Page views
│   ├── stores/       # Pinia stores
│   ├── router/       # Vue Router configuration
│   ├── api/          # API client
│   ├── types/        # TypeScript types
│   ├── utils/        # Utilities
│   ├── App.vue
│   └── main.ts
├── public/
└── package.json
```

### Data Flow

```
┌─────────────┐
│   Frontend  │ (Vue.js)
└──────┬──────┘
       │ HTTP/REST
       ▼
┌─────────────┐
│ API Gateway │ (Gin)
└──────┬──────┘
       │
       ├─────────────┬─────────────┬─────────────┐
       ▼             ▼             ▼             ▼
  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐
  │ Indexer │  │  Search │  │ CallGraph│  │   AI    │
  └────┬────┘  └────┬────┘  └────┬────┘  └────┬────┘
       │            │            │            │
       ▼            ▼            ▼            ▼
  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐
  │ SQLite  │  │ SQLite  │  │ SQLite  │  │ External│
  │ (graphs)│  │ (graphs)│  │ (graphs)│  │   AI    │
  └─────────┘  └─────────┘  └─────────┘  │   API   │
                                         └─────────┘
```

### Database Schema

**PostgreSQL (metadata):**
```sql
-- Users
users (id, email, name, role, created_at, updated_at)

-- Repositories
repositories (id, name, path, url, branch, created_at, updated_at)

-- Indexing state
indexing_jobs (id, repo_id, status, started_at, completed_at, error_message)

-- Permissions
permissions (id, user_id, repo_id, access_level, created_at)

-- API keys (for AI services)
api_keys (id, provider, key_hash, created_at, updated_at)
```

**SQLite (per-repo code knowledge graph):**
```sql
-- Symbols (functions, classes, methods, variables)
symbols (id, name, kind, file_path, start_line, end_line, doc_comment)

-- Symbol relationships
edges (id, source_id, target_id, edge_type)

-- File metadata
files (id, path, language, size, last_modified)

-- Full-text search table
symbol_fts (symbol_id, content)
```

### Core Components

#### 1. Indexer Service

**Responsibilities:**
- Clone and watch git repositories
- Parse source files using tree-sitter
- Extract symbols (functions, classes, methods, variables)
- Build call graph relationships
- Store in SQLite with FTS5 index
- Handle incremental updates

**Key Interfaces:**
```go
type Indexer interface {
    IndexRepository(repoID string, config IndexConfig) error
    IncrementalSync(repoID string, changedFiles []string) error
    GetIndexStatus(repoID string) (*IndexStatus, error)
}

type Symbol struct {
    ID         string
    Name       string
    Kind       SymbolKind (Function, Class, Method, Variable)
    FilePath   string
    StartLine  int
    EndLine    int
    DocComment string
}
```

#### 2. Search Service

**Responsibilities:**
- Full-text search using SQLite FTS5
- Semantic search via AI (optional)
- Symbol search by name/pattern
- File search

**Key Interfaces:**
```go
type Searcher interface {
    FullTextSearch(repoID, query string, limit int) ([]*Symbol, error)
    SymbolSearch(repoID, name string, kind SymbolKind) ([]*Symbol, error)
    FileSearch(repoID, pattern string) ([]string, error)
}
```

#### 3. Call Graph Service

**Responsibilities:**
- Trace upstream callers (what calls this function?)
- Trace downstream callees (what does this function call?)
- Impact analysis (what's affected if I change this?)
- Visual call graph export

**Key Interfaces:**
```go
type CallGraphService interface {
    GetCallers(symbolID string, depth int) ([]*Symbol, error)
    GetCallees(symbolID string, depth int) ([]*Symbol, error)
    GetImpactRadius(symbolID string, depth int) ([]*Symbol, error)
    GetVisualGraph(symbolID string, depth int) (*GraphData, error)
}
```

#### 4. AI Service

**Responsibilities:**
- Code explanation (explain what this function does)
- Code summarization (summarize a file/module)
- Code Q&A (answer questions about the codebase)
- Context building (assemble relevant code for AI prompts)
- Caching to reduce API costs

**Key Interfaces:**
```go
type AIService interface {
    ExplainCode(repoID, filePath, symbolName string) (string, error)
    SummarizeFile(repoID, filePath string) (string, error)
    AnswerQuestion(repoID string, question string) (string, error)
}

type ContextBuilder interface {
    BuildContext(repoID, task string, maxNodes int) (*CodeContext, error)
}
```

#### 5. Auth Service

**Responsibilities:**
- User authentication (SSO integration)
- Authorization (RBAC)
- Session management (Redis)
- API key management

**Key Interfaces:**
```go
type AuthService interface {
    Authenticate(username, password string) (*User, error)
    ValidateToken(token string) (*User, error)
    HasAccess(userID, repoID string, level AccessLevel) bool
}
```

### API Design

**REST API Endpoints:**

```
# Authentication
POST   /api/v1/auth/login
POST   /api/v1/auth/logout
GET    /api/v1/auth/me

# Repositories
GET    /api/v1/repos
POST   /api/v1/repos
GET    /api/v1/repos/:id
DELETE /api/v1/repos/:id
POST   /api/v1/repos/:id/index
GET    /api/v1/repos/:id/status

# Search
GET    /api/v1/search?q={query}&repo={repo}&limit={limit}
GET    /api/v1/symbols/:name?repo={repo}&kind={kind}

# Code navigation
GET    /api/v1/files/:repo_id/**/path
GET    /api/v1/symbols/:id
GET    /api/v1/symbols/:id/callers?depth={depth}
GET    /api/v1/symbols/:id/callees?depth={depth}
GET    /api/v1/symbols/:id/impact?depth={depth}

# AI features
POST   /api/v1/ai/explain
POST   /api/v1/ai/summarize
POST   /api/v1/ai/question

# Call graph
GET    /api/v1/graph/:symbol_id?depth={depth}
```

### Performance Considerations

**For 100+ million lines of code:**

1. **Indexing Strategy:**
   - Parallel indexing (goroutines)
   - Batch inserts (1000 symbols per transaction)
   - Incremental indexing on file changes
   - Lazy indexing (index on first access)

2. **Search Performance:**
   - SQLite FTS5 for fast full-text search
   - Caching frequently accessed symbols (Redis)
   - Pagination for large result sets
   - Search result ranking

3. **Concurrency:**
   - Connection pooling for PostgreSQL
   - Separate SQLite connections per repository
   - Redis for distributed locking
   - Rate limiting for API endpoints

4. **Memory Management:**
   - Limit in-memory data structures
   - Stream large results
   - Use iterators for large datasets

### Security

1. **Authentication:**
   - Support SSO (SAML/OIDC)
   - JWT tokens with expiration
   - Secure password storage (bcrypt)

2. **Authorization:**
   - Role-based access control (RBAC)
   - Repository-level permissions
   - Fine-grained access control

3. **Data Protection:**
   - Input validation and sanitization
   - SQL injection prevention (parameterized queries)
   - XSS prevention
   - CSRF protection

4. **Audit Logging:**
   - Log all API requests
   - Track user actions
   - Indexing job logs

### Deployment

**Production Architecture:**

```
┌─────────────────────────────────────────────┐
│              Load Balancer                   │
└───────────────┬─────────────────────────────┘
                │
                ▼
┌─────────────────────────────────────────────┐
│         Code Wiki App (Go)                  │
│  - Multiple instances (3-5 for HA)          │
│  - Horizontal scaling                       │
└───────┬──────────────────────────┬──────────┘
        │                          │
        ▼                          ▼
┌──────────────┐          ┌──────────────────┐
│ PostgreSQL   │          │  Redis Cluster   │
│  (Primary)   │          │  (Master + Slaves)│
└──────┬───────┘          └──────────────────┘
       │
       └───────┬───────────────┐
               │               │
               ▼               ▼
        ┌────────────┐  ┌────────────┐
        │ PostgreSQL │  │ PostgreSQL │
        │ (Replica)  │  │ (Replica)  │
        └────────────┘  └────────────┘

Per-repo SQLite databases on shared storage:
┌─────────────────────────────────────────────┐
│  Shared Storage (NFS/S3)                    │
│  - .codegraph/ directories per repo         │
│  - SQLite databases for code knowledge      │
└─────────────────────────────────────────────┘
```

**Infrastructure Requirements:**

- **Application servers:** 3-5 instances, 8-16 GB RAM each
- **PostgreSQL:** Primary + 2 replicas, 32-64 GB RAM
- **Redis:** Cluster with 3 masters + 3 slaves, 8-16 GB each
- **Storage:** SSD storage for SQLite databases (1-10 TB based on codebase size)
- **Network:** Gigabit or faster for shared storage

## Acceptance Criteria

### Phase 1 MVP (3 months)

**Must Have:**

1. **Repository Management**
   - ✓ Add/edit/delete repositories
   - ✓ Git repository cloning
   - ✓ Basic repository listing
   - ✓ Repository metadata display

2. **Code Indexing**
   - ✓ Parse Java/Kotlin files (Android Framework)
   - ✓ Extract symbols (classes, methods, functions)
   - ✓ Store in SQLite with basic metadata
   - ✓ Support incremental indexing

3. **Code Search**
   - ✓ Full-text search across all symbols
   - ✓ Search by symbol name
   - ✓ File navigation
   - ✓ Code display with syntax highlighting

4. **User Management**
   - ✓ User authentication
   - ✓ Basic authorization (read/write)
   - ✓ User profile management

5. **Basic UI**
   - ✓ Repository list page
   - ✓ File browser
   - ✓ Code viewer
   - ✓ Search interface

**Performance Targets (MVP):**

- Indexing speed: ~10,000 lines/minute
- Search response time: < 500ms for common queries
- Support up to 10 concurrent users
- Support up to 10 million lines of code

### Phase 2 AI Integration (Months 4-6)

**Must Have:**

1. **AI Code Explanation**
   - ✓ Explain individual functions/methods
   - ✓ Explain classes and their purpose
   - ✓ Context-aware explanations

2. **AI Code Q&A**
   - ✓ Ask questions about the codebase
   - ✓ Retrieve relevant context automatically
   - ✓ Answer with code references

3. **Call Graph Analysis**
   - ✓ Show callers (upstream)
   - ✓ Show callees (downstream)
   - ✓ Visual call graph display

4. **Advanced Search**
   - ✓ Natural language queries
   - ✓ Semantic search
   - ✓ Filter by file type, symbol kind

**Performance Targets:**

- AI response time: < 5 seconds (with caching)
- Call graph traversal: < 1 second for depth 3
- Support up to 50 concurrent users
- Support up to 50 million lines of code

### Phase 3 Scale & Polish (Months 7-9)

**Must Have:**

1. **Code Summarization**
   - ✓ Summarize individual files
   - ✓ Summarize modules/packages
   - ✓ Auto-generate documentation

2. **Performance Optimization**
   - ✓ Parallel indexing
   - ✓ Caching layer (Redis)
   - ✓ Database optimization

3. **Enhanced UI**
   - ✓ Visual call graph explorer
   - ✓ Code diff view
   - ✓ History tracking

4. **Enterprise Features**
   - ✓ SSO integration
   - ✓ Advanced RBAC
   - ✓ Audit logging

**Performance Targets:**

- Indexing speed: ~50,000 lines/minute
- Search response time: < 200ms
- Support up to 200 concurrent users
- Support up to 100 million lines of code

### Phase 4 Production Ready (Months 10-12+)

**Must Have:**

1. **High Availability**
   - ✓ Multi-instance deployment
   - ✓ Database replication
   - ✓ Automatic failover

2. **Monitoring & Observability**
   - ✓ Metrics collection (Prometheus)
   - ✓ Logging (ELK stack)
   - ✓ Alerting

3. **Additional Languages**
   - ✓ Support C/C++ (Android native)
   - ✓ Support XML/JSON
   - ✓ Support other languages as needed

4. **Developer Experience**
   - ✓ CLI tool for indexing
   - ✓ Webhook integration
   - ✓ API for external tools

**Performance Targets:**

- Indexing speed: ~100,000 lines/minute
- Search response time: < 100ms
- Support up to 500 concurrent users
- Support up to 100+ million lines of code
- 99.9% uptime

## Testing Strategy

### Unit Tests

- Cover all business logic
- Test database operations with test DB
- Mock external dependencies (AI API)

### Integration Tests

- Test API endpoints end-to-end
- Test database transactions
- Test file system operations

### Performance Tests

- Load testing for concurrent users
- Indexing performance benchmarks
- Search response time tests

### E2E Tests

- Browser automation (Playwright/Cypress)
- User workflow testing
- Cross-browser testing

## Migration Plan

### From OpenGrok

1. **Data Migration**
   - Export existing repository configurations
   - Migrate user accounts
   - Preserve access permissions

2. **Feature Parity**
   - Ensure all OpenGrok features are available
   - Maintain similar URL patterns for compatibility
   - Provide migration guide

3. **Cutover Strategy**
   - Parallel run with OpenGrok
   - Gradual user migration
   - Monitor and address issues

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Large codebase indexing time | High | Parallel indexing, incremental updates |
| AI API costs | Medium | Caching, smart context management |
| Performance degradation at scale | High | Load testing, optimization plan |
| User adoption resistance | Medium | Training, migration support |
| Security vulnerabilities | High | Security audit, regular updates |

## Success Metrics

1. **Adoption:**
   - 80% of developers using platform within 3 months
   - Average daily active users > 50

2. **Performance:**
   - 95% of search queries < 200ms
   - Indexing complete within 24 hours for new repos

3. **Satisfaction:**
   - NPS score > 50
   - User satisfaction rating > 4.0/5.0

4. **Cost Savings:**
   - 50% reduction in time spent finding code
   - 30% reduction in duplicate code

## Future Enhancements (Post-MVP)

1. Real-time collaboration (comments, annotations)
2. Code review integration
3. Automated documentation generation
4. Code smell detection
5. Dependency visualization
6. API for third-party integrations
7. Mobile app for quick reference
8. Offline mode for local development