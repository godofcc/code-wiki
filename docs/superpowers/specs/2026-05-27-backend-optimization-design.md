# CodeWiki 后端业务逻辑优化设计

## 背景

当前 Go 后端是一个最小原型，与 architecture.md 描述的目标差距较大。核心问题：

1. **Parser 不生成 Edge** — `ParseDirectory` 返回的 edges 被丢弃，调用链图功能完全不工作
2. **Dockerfile 引用不存在的 `cmd/server`** — 构建失败
3. **go.mod 写 `go 1.26.1`** — 版本不存在
4. 每次搜索新建 SQLite 连接、全量清空重建索引、无 FTS5、无引用解析、无增量索引
5. Symbol/Edge 数据模型相比 architecture.md 缺大量字段
6. Watcher 是死代码、错误处理不一致、安全漏洞

**目标**：多仓库扫描 + 跨仓库引用解析 + HTTP API + CLI，Go 实现，按 architecture.md 路线图逐步加语言。

**方案**：分层渐进式（A 方案）—— 修复层 → 核心层 → 扩展层。

---

## 1. 数据模型对齐（Symbol + Edge）

### 1.1 Symbol（对标 architecture.md 的 Node）

```go
type Symbol struct {
    ID            string     // hash(filePath + qualifiedName + line)
    Name          string     // 短名: "handleClick"
    QualifiedName string     // 层级名: "Button::handleClick"
    Kind          SymbolKind // function/class/method/variable/interface/...
    FilePath      string
    StartLine     int
    EndLine       int
    Language      string     // "java", "go", "python"
    Visibility    string     // "public", "private", "protected", "internal"
    IsExported    bool
    IsAsync       bool
    IsStatic      bool
    IsAbstract    bool
    Signature     string     // 函数签名
    DocComment    string
    Package       string
}
```

### 1.2 Edge（对标 architecture.md 的 Edge）

```go
type Edge struct {
    ID            string
    SourceID      string
    TargetID      string
    Type          EdgeType
    Provenance    string    // "tree-sitter" | "heuristic"
    SynthesizedBy string    // 哪个合成器产生的
    FilePath      string    // 边所在的文件
    StartLine     int       // 边所在行号
}
```

### 1.3 SymbolKind 常量（20 种，对标 architecture.md）

file, module, class, struct, interface, trait, function, method, property, field, variable, constant, enum, enum_member, type_alias, namespace, parameter, import, export, route, component

### 1.4 EdgeType 常量（12 种，对标 architecture.md）

contains, calls, imports, exports, extends, implements, references, type_of, returns, instantiates, overrides, decorates

### 1.5 新增类型

```go
type File struct {
    ID          string
    RepoID      string
    Path        string
    ContentHash string
    Language    string
    Size        int64
    ModifiedAt  time.Time
    IndexedAt   time.Time
    NodeCount   int
    ErrorCount  int
}

type UnresolvedRef struct {
    ID          string
    RepoID      string
    FilePath    string
    Line        int
    SymbolName  string
    ImportPath  string
    Context     string
    CreatedAt   time.Time
}
```

---

## 2. 存储层（GraphStore + 数据库 Schema）

### 2.1 GraphStoreManager（连接池）

```go
type GraphStoreManager struct {
    mu      sync.RWMutex
    stores  map[string]*GraphStore  // repoID → store
    dataDir string
}

func (m *GraphStoreManager) GetStore(repoID string) (*GraphStore, error)
func (m *GraphStoreManager) CloseAll() error
func (m *GraphStoreManager) RemoveStore(repoID string) error
```

替换当前 `func(string) (*GraphStore, error)` 工厂模式，避免每次请求新建连接。

### 2.2 Schema 扩展

- **symbols** 表：新增 `qualified_name`, `language`, `visibility`, `is_exported`, `is_async`, `is_static`, `is_abstract`, `signature`, `doc_comment`, `package_name`, `repo_id`
- **edges** 表：新增 `id`, `provenance`, `synthesized_by`, `file_path`, `start_line`, `repo_id`
- **files** 表（新增）：`id`, `repo_id`, `path`, `content_hash`, `language`, `size`, `modified_at`, `indexed_at`, `node_count`, `error_count`
- **unresolved_refs** 表（新增）：`id`, `repo_id`, `file_path`, `line`, `symbol_name`, `import_path`, `context`, `created_at`
- **symbols_fts** 虚拟表（FTS5）：对 `name`, `qualified_name`, `signature`, `doc_comment`, `package_name` 全文索引
- 触发器同步 FTS5
- 索引：`repo_id`, `kind`, `file_path`, `qualified_name`, `source_id`, `target_id`, `type`, `content_hash`

### 2.3 GraphStore 方法扩展

- `InsertEdges(edges []*Edge) error` — 批量插入
- `Search(query string, limit, offset int)` — FTS5 搜索 + 分页
- `FuzzSearch(query string, limit, offset int)` — 模糊搜索
- `GetSymbolByQualifiedName(name string)` — 限定名查询
- `GetSymbolsByFile(filePath string)` — 按文件查询
- `GetEdgesByFile(filePath string)` — 按文件查询边
- `UpsertFile(f *File)` — 文件记录 upsert
- `GetFileByHash(repoID, hash string)` — 增量用
- `InsertUnresolvedRefs(refs []*UnresolvedRef)` — 批量插入未解析引用
- `GetUnresolvedRefs(repoID string)` — 获取未解析引用
- `GetSymbolByID` 返回 `nil, ErrNotFound` 而非 `nil, nil`

---

## 3. 提取层（索引 + 解析器）

### 3.1 Parser 接口重构

```go
type LanguageParser interface {
    ParseFile(filePath string, content []byte) ([]*Symbol, []*Edge, []*UnresolvedRef, error)
    ParseDirectory(dirPath string) ([]*Symbol, []*Edge, []*UnresolvedRef, error)
    SupportedExtensions() []string
}
```

### 3.2 Java tree-sitter 边提取

从 AST 中提取以下边类型：

| 边类型 | AST 节点 |
|--------|---------|
| calls | method_invocation |
| extends | class_declaration 的 superclass |
| implements | interface_type_list |
| imports | import_declaration |
| contains | 类包含方法/字段 |
| returns | 方法返回类型 |
| references | 类型引用 |
| type_of | 变量声明类型 |

无法确定目标的引用记录为 `UnresolvedRef`。

### 3.3 索引流水线重构

```go
type Indexer struct {
    parser       LanguageParser
    storeManager  *GraphStoreManager
    gormDB        *gorm.DB
    workers       int  // 默认 10
}

func (idx *Indexer) IndexRepository(repo *models.Repository) (*IndexResult, error)
func (idx *Indexer) ReindexFiles(repoID string, filePaths []string) (*IndexResult, error)
```

流程：更新状态 → 扫描文件 hash → 计算变更集 → 并行解析 → 写入 symbols/edges/unresolved_refs → 触发引用解析 → 更新状态

### 3.4 增量索引

```go
type ChangeSet struct {
    NewFiles  []string
    Modified  []string
    Deleted   []string
    Unchanged []string
}

func (idx *Indexer) computeChangeSet(repoID string, files []string) (*ChangeSet, error)
```

基于 `files` 表的 `content_hash` 判断变更，只处理差异文件，不再 `ClearAll()`。

### 3.5 语言解析器注册表

```go
var registry = map[string]LanguageParser{
    ".java":  &JavaParser{},
    ".kt":    &KotlinParser{},
    ".kts":   &KotlinParser{},
    ".go":    &GoParser{},
    ".py":    &PythonParser{},
    ".ts":    &TypeScriptParser{},
    ".tsx":   &TypeScriptParser{},
    ".js":    &JavaScriptParser{},
    ".jsx":   &JavaScriptParser{},
    // 按路线图逐步增加
}
```

阶段 1：Java（tree-sitter）+ Kotlin（regex）+ Go（tree-sitter）

### 3.6 Worker 池并行解析

10 文件/批的 goroutine 池，mutex 保护结果收集。

---

## 4. 引用解析层（新增）

### 4.1 解析流水线

```
UnresolvedRef → 1. Import路径解析 → 2. 框架解析(≥0.9短路) → 3. 名称匹配(回退)
    匹配成功 → 创建 Edge (provenance=heuristic) + 删除 UnresolvedRef
    匹配失败 → 保留 UnresolvedRef
```

### 4.2 Resolver

```go
type Resolver struct {
    importResolver     *ImportResolver
    frameworkResolver  *FrameworkResolver
    nameMatcher        *NameMatcher
    store             *GraphStore
}

func (r *Resolver) ResolveAll(repoID string) (*ResolveResult, error)

type ResolveResult struct {
    Resolved   int
    Unresolved int
    Errors     []error
}
```

### 4.3 ImportResolver

按 import 路径 + 符号名在 symbols 表中查找，匹配 `qualified_name`。

### 4.4 NameMatcher

三层回退：精确名匹配 → 短名+同包匹配 → 短名全局匹配。返回 `SymbolMatch`（含 Confidence）。

### 4.5 FrameworkDetector（预留接口）

```go
type FrameworkDetector interface {
    Detect(repoPath string) (bool, float64)
    Resolve(ref *UnresolvedRef, store *GraphStore) ([]*SymbolMatch, error)
}
```

阶段 1 只实现名称匹配，框架解析作为接口预留。

---

## 5. 多仓库管理 + API

### 5.1 RepoManager

```go
type RepoManager struct {
    gormDB        *gorm.DB
    storeManager   *GraphStoreManager
    indexer       *Indexer
}

func (m *RepoManager) AddRepo(name, path, branch, language string) (*models.Repository, error)
func (m *RepoManager) RemoveRepo(id string) error
func (m *RepoManager) ListRepos() ([]*models.Repository, error)
func (m *RepoManager) GetRepo(id string) (*models.Repository, error)
func (m *RepoManager) IndexRepo(id string) (*IndexResult, error)
func (m *RepoManager) ReindexRepo(id string) (*IndexResult, error)
func (m *RepoManager) SyncRepo(id string) (*IndexResult, error)
```

### 5.2 异步索引任务

```go
type IndexTask struct {
    ID        string
    RepoID    string
    Status    TaskStatus  // pending/running/completed/failed
    Progress  int
    StartedAt *time.Time
    EndAt     *time.Time
    Error     string
    Result    *IndexResult
}

type TaskManager struct {
    gormDB  *gorm.DB
    manager *RepoManager
    mu      sync.Mutex
    running map[string]bool
}

func (t *TaskManager) Submit(repoID string) (string, error)
func (t *TaskManager) Get(taskID string) (*IndexTask, error)
func (t *TaskManager) Cancel(taskID string) error
```

### 5.3 API 端点

```
POST   /api/v1/repos                     创建仓库 + 触发索引
GET    /api/v1/repos                     列出仓库
GET    /api/v1/repos/:id                 仓库详情
DELETE /api/v1/repos/:id                 删除仓库
POST   /api/v1/repos/:id/index          触发索引（异步）
POST   /api/v1/repos/:id/sync           增量同步
GET    /api/v1/repos/:id/tasks/:taskId   任务状态

GET    /api/v1/search?q=&repo_id=&limit=&offset=
GET    /api/v1/symbols/:id
GET    /api/v1/symbols/:id/callers
GET    /api/v1/symbols/:id/callees
GET    /api/v1/callgraph/:symbolId?direction=&depth=
GET    /api/v1/impact/:symbolId

POST   /api/v1/ai/explain
POST   /api/v1/ai/summarize
POST   /api/v1/ai/question

POST   /api/v1/auth/register
POST   /api/v1/auth/login
```

### 5.4 安全修复

- CORS：`AllowOrigins` 从环境变量读取，不再用 `*` + credentials
- JWT：启动时必须提供 `JWT_SECRET`
- 路径校验：禁止系统路径，必须是存在的目录
- AI 端点：请求体大小限制
- 不暴露内部错误细节

---

## 6. Bug 修复 + 工程质量

### 6.1 致命 Bug

| Bug | 修复 |
|-----|------|
| Parser 不生成 Edge | Parser 接口重构 + 实现 |
| `go.mod` 写 `go 1.26.1` | 改为 `go 1.21` |
| Dockerfile 引用 `cmd/server` | 改为 `cmd/code-wiki` |
| `GetSymbolByID` 返回 `nil, nil` | 返回 `nil, ErrNotFound` |
| Watcher `filepath.Base` 路径截断 | 用完整路径 |
| `IndexRepository` 丢弃 edges | 重构返回值 |

### 6.2 错误处理统一

```go
var (
    ErrNotFound      = errors.New("not found")
    ErrAlreadyExists = errors.New("already exists")
    ErrInvalidInput  = errors.New("invalid input")
    ErrUnauthorized  = errors.New("unauthorized")
    ErrForbidden     = errors.New("forbidden")
)

func respondError(c *gin.Context, code int, err error) {
    if errors.Is(err, ErrNotFound) {
        c.JSON(404, gin.H{"error": "resource not found"})
    } else if errors.Is(err, ErrInvalidInput) {
        c.JSON(400, gin.H{"error": err.Error()})
    } else {
        slog.Error("internal error", "error", err)
        c.JSON(500, gin.H{"error": "internal server error"})
    }
}
```

### 6.3 结构化日志

用 `log/slog` 替换所有 `log.Printf` 和 `fmt.Fprintf(os.Stderr, ...)`。

### 6.4 优雅关闭

```go
srv := &http.Server{Addr: addr, Handler: router}
go srv.ListenAndServe()

quit := make(chan os.Signal, 1)
signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
<-quit
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
srv.Shutdown(ctx)
storeManager.CloseAll()
```

---

## 7. 目录结构变化

```
backend/internal/
├── errors/
│   └── errors.go              # 统一错误定义
├── config/
│   └── config.go              # 扩展配置（JWT_SECRET, AI_*, ALLOWED_ORIGINS）
├── models/
│   ├── base.go                # BaseModel
│   ├── repository.go          # Repository（Stats 改为 JSON）
│   ├── user.go
│   ├── symbol.go              # 新增：Symbol, Edge, File, UnresolvedRef 定义
│   └── task.go                # 新增：IndexTask
├── repository/
│   └── db.go                  # 迁移加入 index_tasks 表
├── indexer/
│   ├── indexer.go             # 重构：增量索引 + Worker池
│   ├── graphstore.go          # 重构：Schema + FTS5 + 连接池 + 新方法
│   ├── graphstore_manager.go  # 新增：多仓库连接管理
│   ├── symbol.go              # 移除（迁移到 models/symbol.go）
│   ├── parser.go              # 重构：LanguageParser 接口
│   ├── watcher.go             # 修复 filepath.Base bug
│   └── languages/
│       ├── registry.go        # 新增：语言注册表
│       ├── java.go             # 重构：实现 LanguageParser + Edge提取
│       ├── kotlin.go           # 重构：实现 LanguageParser
│       └── go.go               # 新增：Go tree-sitter 解析器
├── resolution/
│   ├── resolver.go            # 新增：解析流水线
│   ├── import_resolver.go     # 新增
│   ├── name_matcher.go        # 新增
│   └── framework_resolver.go  # 新增（预留接口）
├── callgraph/
│   ├── handler.go
│   └── service.go             # 适配 GraphStoreManager
├── api/
│   ├── router.go              # 扩展路由 + 修复 CORS
│   ├── repository_handler.go  # 异步索引 + 安全修复
│   ├── search_handler.go      # FTS5 搜索 + 分页
│   ├── symbol_handler.go      # 新增
│   └── task_handler.go        # 新增
├── ai/
│   ├── service.go             # 配置化 prompt
│   └── handler.go             # 请求限制 + 错误隐藏
├── auth/
│   ├── service.go             # JWT_SECRET 必须 + 验证
│   └── handler.go
├── middleware/
│   └── auth.go
└── cli/
    └── cli.go                 # 优雅关闭 + slog
```

---

## 8. 实施顺序

### 阶段 1：修复层
1. 修复 go.mod 版本 + Dockerfile
2. 统一错误处理 + slog 日志
3. 扩展数据模型（Symbol/Edge/File/UnresolvedRef）
4. 重构 GraphStore Schema（新增表 + FTS5 + 索引）
5. 修复 Parser Edge 提取（Java tree-sitter）
6. 修复 Watcher filepath bug

### 阶段 2：核心层
7. GraphStoreManager 连接池
8. Parser LanguageParser 接口 + 语言注册表
9. 增量索引（ChangeSet + content_hash）
10. 引用解析层（Resolver + ImportResolver + NameMatcher）
11. 多仓库 RepoManager + 异步 TaskManager
12. API 端点重构 + 安全修复
13. 优雅关闭

### 阶段 3：扩展层
14. Go tree-sitter 解析器
15. 更多语言（Python, TypeScript, Rust, C++...）
16. 框架解析器（Spring, Express, Django...）