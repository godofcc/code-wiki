# CodeGraph 整体业务架构

## 1. 产品定位

**CodeGraph** 是一个本地优先的代码智能工具，核心能力是将代码库转化为结构化知识图谱，供 AI 编程代理高效检索。它不是 LLM——不做猜测，只做确定性的 AST 提取。

**核心价值**：让 AI 代理用 1-5 次工具调用替代数十次 Read/Grep，直接回答"X 如何调用到 Y"这类结构性/流程性问题。

**三种形态**：CLI（索引/同步/查询）、库（`CodeGraph` 类 API）、MCP Server（供 AI 代理调用）。

---

## 2. 分层架构

```
┌─────────────────────────────────────────────────────────┐
│                    消费层 (Consumer Layer)                │
│  CLI命令  │  MCP Server (11个工具)  │  Library API        │
│  init/    │  search, context,       │  CodeGraph class   │
│  index/   │  explore, trace,        │  init/open/close/  │
│  sync/    │  callers, callees,      │  indexAll/sync     │
│  status/  │  impact, node, files,   │  search/traverse    │
│  query    │  status, affected       │  buildContext       │
└──────────┬──────────────────────────┬────────────────────┘
           │                          │
┌──────────▼──────────────────────────▼────────────────────┐
│                 上下文构建层 (Context Layer)               │
│  ContextBuilder ──── GraphQueryManager ──── SearchEngine  │
│  (符号提取→搜→图遍历→调用链→去重→分页输出)                    │
└──────────────────────────┬───────────────────────────────┘
                           │
┌──────────────────────────▼───────────────────────────────┐
│                  图遍历层 (Graph Layer)                     │
│  GraphTraverser (BFS/DFS/路径/影响半径)                     │
│  GraphQueryManager (上下文/死代码/循环依赖/指标)             │
└──────────────────────────┬───────────────────────────────┘
                           │
┌──────────────────────────▼───────────────────────────────┐
│                  引用解析层 (Resolution Layer)              │
│  ReferenceResolver                                        │
│  ├── Import路径解析 (import-resolver + path-aliases)       │
│  ├── 框架解析 (21个框架: Express/React/Django/Spring/…)    │
│  ├── 名称匹配 (name-matcher)                              │
│  └── 动态分派合成 (callback-synthesizer)                    │
│      ├── 回调/Observer                                    │
│      ├── EventEmitter                                    │
│      ├── React setState→render                            │
│      ├── JSX parent→child                                 │
│      └── Vue event handler                                │
└──────────────────────────┬───────────────────────────────┘
                           │
┌──────────────────────────▼───────────────────────────────┐
│                 提取层 (Extraction Layer)                   │
│  ExtractionOrchestrator                                    │
│  ├── 文件扫描 (git ls-files / 文件系统回退)                │
│  ├── 框架检测                                               │
│  ├── TreeSitterExtractor (Worker线程解析)                   │
│  │   └── 19种语言提取器 (TS/JS/Python/Go/Rust/Java/C++/…)  │
│  ├── 非AST提取器 (Svelte/Vue/Liquid/Delphi DFM)           │
│  └── 存储到SQLite (nodes/edges/unresolved_refs)           │
└──────────────────────────┬───────────────────────────────┘
                           │
┌──────────────────────────▼───────────────────────────────┐
│                 存储层 (Storage Layer)                      │
│  DatabaseConnection (better-sqlite3优先 / node:sqlite回退) │
│  QueryBuilder (150+ prepared statements)                  │
│  Schema: nodes / edges / files / unresolved_refs / FTS5    │
│  特性: WAL模式 / 外键 / FTS5全文索引 / 触发器同步            │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│              增量同步层 (Sync Layer)                       │
│  FileWatcher (chokidar) → 去抖200ms → 增量索引            │
│  Git Hooks (post-checkout/merge/rewrite) → auto sync     │
│  Worktree检测 → 警告不一致                                │
└──────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────┐
│              安装层 (Installer Layer)                      │
│  4个 Agent Target: Claude / Cursor / Codex / opencode     │
│  → 写入MCP配置 + 指令文件 → 自动配置开箱即用               │
└──────────────────────────────────────────────────────────┘
```

---

## 3. 数据模型

```
Node (节点)
├── 唯一标识: hash(filePath + qualifiedName + line)
├── 类型 NodeKind: file/module/class/struct/interface/trait/
│                  function/method/property/field/variable/
│                  constant/enum/enum_member/type_alias/
│                  namespace/parameter/import/export/route/component
├── 限定名: Class::method (层级)
├── 元数据: language/visibility/isExported/isAsync/isStatic/
│          isAbstract/signature/docstring/decorators
└── 关联: 通过 edges 连接其他 Node

Edge (边)
├── 类型 EdgeKind: contains/calls/imports/exports/extends/
│                  implements/references/type_of/returns/
│                  instantiates/overrides/decorates
├── 来源 provenance: tree-sitter(静态) | heuristic(合成)
├── 元数据 metadata: synthesizedBy / registeredAt
└── 方向: source → target (有向)

File (文件记录)
├── path / content_hash / language / size
├── modified_at / indexed_at
└── node_count / errors
```

---

## 4. 核心业务流程

### 4.1 索引流水线

```
文件系统扫描 → 并行读取(10文件/批) → Worker线程AST解析
     → 语言提取器(19种) → 生成 Node + Edge + UnresolvedRef
     → SQLite写入 → 引用解析(3层优先级)
         1. 框架解析(≥0.9置信度短路)
         2. Import路径解析(含tsconfig path alias)
         3. 名称匹配(回退)
     → 动态分派合成(回调/事件/React/Vue)
     → 数据库维护(ANALYZE + WAL checkpoint)
```

### 4.2 查询流水线

```
Agent提问 → MCP工具选择
  ├─ explore: 多符号搜索 → 图遍历调用链 → 内联源码
  ├─ trace: 端到端路径追踪 → 动态分派逐跳展示
  ├─ context: 混合搜索 → BFS扩展 → 调用链提取 → Markdown/JSON
  └─ callers/callees/impact: 图遍历 → 结构化输出
```

### 4.3 增量同步

```
文件变更事件 → FileWatcher去抖 → content_hash变更检测
     → 增量解析变更文件 → 范围化/批量引用解析 → 维护
```

---

## 5. 动态分派覆盖矩阵（核心差异化）

| 框架/模式 | 合成机制 | 示例 |
|-----------|---------|------|
| React | setState→render + JSX child | `mutateElement → renderStaticScene` 连6跳 |
| Vue | @click handler | 事件 → 处理函数 |
| EventEmitter | .on()/.emit() | 观察者模式桥接 |
| Express/Django/etc | Route→handler | URL路径 → 控制器方法 |
| Callback/Observer | 注册→分发 | 观察者/回调链桥接 |

**核心原则**：部分覆盖比没有更糟——必须端到端闭合流程，否则代理会 Read 补全断点。

---

## 6. MCP工具与预算策略

| 工具 | 功能 | 适应性 |
|------|------|--------|
| `codegraph_explore` | 多符号源码+关系提取 | 调用次数随仓库规模递增(1-5) |
| `codegraph_trace` | 端到端调用路径 | 内联每跳源码+接线点 |
| `codegraph_context` | 上下文构建 | Markdown/JSON输出 |
| `codegraph_search` | FTS5全文搜索 | 精确名+模糊搜索 |
| `codegraph_callers/callees` | 调用链上下文 | BFS遍历 |
| `codegraph_impact` | 影响半径分析 | 全方向遍历 |
| `codegraph_node` | 单节点详情 | 源码内联 |
| `codegraph_files` | 项目文件结构 | 目录树 |
| `codegraph_status` | 索引状态+过期提示 | 监控用 |
| `codegraph_affected` | 变更影响文件 | CI/CD集成 |

**Explore预算**：文件数<500→1次, <5000→2次, <15000→3次, <25000→4次, ≥25000→5次。每文件输出上限单调递增（大仓库永不低于小仓库）。

---

## 7. 多代理安装生态

| Agent | 配置格式 | 配置位置 | 特殊处理 |
|-------|---------|---------|---------|
| Claude Code | JSON | `~/.claude/settings.json` 或项目`.claude/` | — |
| Cursor | JSON | `.cursor/mcp.json` | 注入`--path`（修复cwd问题） |
| Codex CLI | TOML | `~/.codex/config.toml` | 手写TOML序列化保同级表 |
| opencode | JSONC/JSON | `opencode.jsonc`/`opencode.json` | jsonc-parser保注释格式 |

---

## 8. 技术栈

| 层面 | 技术 |
|------|------|
| 语言 | TypeScript (Node >=20 <25) |
| 解析 | tree-sitter WASM (Worker线程) |
| 存储 | SQLite (better-sqlite3 → node:sqlite WASM回退) |
| 全文搜索 | FTS5 |
| 文件监听 | chokidar (原生FSEvents/inotify/RDCW) |
| CLI | Commander.js + @clack/prompts |
| 构建 | tsc + 资源复制 + chmod |
| 测试 | Vitest (真实SQLite, 无mock) |
| 分发 | npm `@colbymchenry/codegraph` + GitHub多平台bundle |

---

## 9. 关键设计决策

1. **确定性提取**：所有边来自 AST 解析 + 启发式合成，零 LLM 参与，结果可复现
2. **本地优先**：数据存 `.codegraph/` 目录，无需网络，索引与代码同生命周期
3. **Worker线程隔离**：重度解析在独立 Worker 中，主线程不阻塞，WASM 堆溢出可回收
4. **渐进式解析**：import → framework → name-matching，高置信度短路
5. **代理自适应**：不经改变代理行为，而是让现有工具调用返回更充分的结果（sufficiency > steering）
6. **Heuristic标注**：所有合成边标记 `provenance: 'heuristic'`，含 `synthesizedBy` + `registeredAt`，可审计

---

## 10. 目录结构映射

```
src/
├── index.ts                 # CodeGraph 类 — 主公共API入口
├── types.ts                 # NodeKind, EdgeKind, 所有类型定义
├── errors.ts                # 错误层级 & 日志
├── directory.ts             # .codegraph/ 目录管理
├── utils.ts                 # Mutex, FileLock, debounce, 路径校验
│
├── bin/codegraph.ts         # CLI (commander): init/index/sync/status/serve
│
├── db/                      # 存储层
│   ├── index.ts             # DatabaseConnection (init/open/close)
│   ├── queries.ts           # QueryBuilder (150+ prepared statements)
│   ├── schema.sql           # SQLite DDL (nodes/edges/files/refs/FTS5)
│   ├── migrations.ts        # Schema版本迁移
│   └── sqlite-adapter.ts    # better-sqlite3 / node:sqlite 双后端
│
├── extraction/              # 提取层
│   ├── index.ts             # ExtractionOrchestrator (扫描/解析/存储)
│   ├── tree-sitter.ts       # TreeSitterExtractor (AST遍历+节点提取)
│   ├── tree-sitter-helpers.ts
│   ├── tree-sitter-types.ts # LanguageExtractor 接口
│   ├── grammars.ts          # 语法加载/语言检测
│   ├── parse-worker.ts      # Worker线程解析
│   ├── languages/           # 19种语言提取器
│   │   ├── index.ts         # EXTRACTORS注册表
│   │   └── *.ts             # 每种语言一个文件
│   ├── svelte-extractor.ts  # Svelte AST提取
│   ├── vue-extractor.ts     # Vue SFC提取
│   ├── liquid-extractor.ts  # Liquid模板提取
│   └── dfm-extractor.ts     # Delphi DFM提取
│
├── resolution/              # 解析层
│   ├── index.ts             # ReferenceResolver ( orchestrator)
│   ├── import-resolver.ts  # Import路径解析
│   ├── name-matcher.ts     # 名称匹配回退
│   ├── path-aliases.ts     # tsconfig/jsconfig路径别名
│   ├── callback-synthesizer.ts # 动态分派边合成
│   ├── lru-cache.ts         # 解析缓存
│   ├── strip-comments.ts   # 注释剥离
│   ├── swift-objc-bridge.ts # Swift/ObjC桥接
│   └── frameworks/          # 21个框架解析器
│       ├── index.ts         # detectFrameworks()注册表
│       └── *.ts             # 每个框架一个文件
│
├── graph/                   # 图遍历层
│   ├── traversal.ts         # GraphTraverser (BFS/DFS/路径/影响)
│   └── queries.ts           # GraphQueryManager (上下文/死代码/指标)
│
├── context/                 # 上下文构建层
│   ├── index.ts             # ContextBuilder (搜索+遍历+代码提取)
│   └── formatter.ts         # Markdown/JSON格式化
│
├── search/                  # 搜索层
│   ├── query-parser.ts      # FTS5查询解析
│   └── query-utils.ts       # 词干/测试文件检测/路径评分
│
├── sync/                    # 增量同步层
│   ├── watcher.ts           # FileWatcher (chokidar, 去抖)
│   ├── watch-policy.ts      # 监控策略
│   ├── git-hooks.ts         # Git钩子安装
│   └── worktree.ts          # Worktree不匹配检测
│
├── mcp/                     # MCP服务层
│   ├── server-instructions.ts # MCP初始化指令
│   ├── tools.ts             # 11个MCP工具定义+处理器 (2700行)
│   ├── transport.ts         # stdio传输
│   ├── engine.ts            # MCP协议引擎
│   ├── proxy.ts             # 跨项目查询代理
│   ├── session.ts           # 会话管理
│   ├── daemon.ts            # 后台守护进程管理
│   └── version.ts           # 版本字符串
│
├── installer/               # 安装层
│   ├── index.ts             # 交互式安装器 (clack)
│   ├── targets/             # 4个Agent目标
│   │   ├── registry.ts      # 目标注册表
│   │   ├── types.ts         # AgentTarget接口
│   │   ├── claude.ts        # Claude Code目标
│   │   ├── cursor.ts        # Cursor目标
│   │   ├── codex.ts         # Codex CLI目标 (TOML)
│   │   └── opencode.ts      # opencode目标 (JSONC)
│   ├── config-writer.ts     # MCP配置写入工具
│   ├── instructions-template.ts # 通用指令模板
│   └── claude-md-template.ts # Claude专用指令模板(兼容)
│
└── ui/                      # 终端UI
    ├── shimmer-progress.ts  # 进度条 (Worker线程)
    └── glyphs.ts            # Unicode/ASCII字形
```

---

## 11. 数据流全景图

```
┌──────────────┐     ┌──────────────────────┐     ┌───────────────────┐
│ Source Files  │────▶│ ExtractionOrchestrator│────▶│   SQLite (FTS5)  │
│ (filesystem)  │     │ tree-sitter parse    │     │ nodes, edges,     │
└──────────────┘     │ + lang extractors    │     │ files, refs       │
                     └──────────┬───────────┘     └────────┬─────────┘
                                │                           │
                     ┌──────────▼───────────┐     ┌─────────▼─────────┐
                     │  ReferenceResolver   │────▶│   QueryBuilder    │
                     │  import → framework  │     │ (prepared stmts)  │
                     │  → name matching     │     └─────────┬─────────┘
                     │  → callback synth    │               │
                     └──────────────────────┘     ┌─────────▼─────────┐
                                                  │  GraphTraverser   │
                                                  │  GraphQueryManager │
                                                  └─────────┬─────────┘
                                                            │
                     ┌──────────────────────┐     ┌─────────▼─────────┐
                     │   ContextBuilder     │────▶│   MCP Tools       │
                     │  search + traverse   │     │  search/context/  │
                     │  + code extraction   │     │  explore/trace/  │
                     │  + call paths        │     │  callers/callees/ │
                     └──────────────────────┘     │  impact/node/     │
                                                  │  files/status      │
                                                  └───────────────────┘
```