# Code Wiki Platform MVP - Execution Plan with Checkpoints

## Overview

本文档为 Code Wiki Platform MVP 的执行计划增加阶段性审查点。每个审查点提供质量保证、进度评估和继续/暂停决策的机会。

**目标:** 建立可审查的执行路径，确保每个阶段质量达标后再进入下一阶段。

**决策模式:** 每个审查点有三个选项：✅ 通过（继续）、🔄 修改（返回修正）、⏸️ 暂停（重新规划）。

---

## 总览

| 阶段 | 任务数 | 审查点 | 预计时间 |
|------|--------|--------|----------|
| A-1: 项目脚手架 | 1 task | ✓ CP-1 | 2-3 小时 |
| A-2: 数据库层 | 1 task | ✓ CP-2 | 3-4 小时 |
| A-3: 代码解析引擎 | 1 task | ✓ CP-3 | 6-8 小时 |
| A-4: 认证服务 | 1 task | ✓ CP-4 | 3-4 小时 |
| A-5: API 服务 | 1 task | ✓ CP-5 | 3-4 小时 |
| B-1: 前端应用 | 1 task | ✓ CP-6 | 4-6 小时 |
| C-1: 集成测试 | 1 task | ✓ CP-7 | 2-3 小时 |
| C-2: Docker 环境 | 1 task | ✓ CP-8 | 2-3 小时 |

**总计:** 8 tasks, 8 checkpoints, 3-5 天

---

## 阶段 A-1: Go 项目脚手架

### Task A-1: Go project scaffold

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task A-1

---

### 🎯 CP-1: 项目脚手架审查点

**触发条件:** 完成 Task A-1 所有步骤，服务器启动成功

**审查清单:**

- [x] Go 项目结构已创建 (`backend/cmd/server`, `backend/internal/...`)
- [x] `go.mod` 文件存在且版本为 Go 1.21+
- [x] 配置加载功能正常 (`internal/config/config.go`)
- [x] 健康检查端点响应正常 (`curl http://localhost:8080/health`)
- [x] 服务器可以在默认端口 8080 启动
- [x] 代码已提交到 Git

**运行验证:**

```bash
cd backend && go run cmd/server/main.go &
sleep 2
curl http://localhost:8080/health
# 预期输出: {"status":"ok"}
killall server
```

**质量标准:**
- ✅ 配置通过环境变量加载，硬编码最少
- ✅ 健康检查端点返回 JSON 格式
- ✅ 无编译错误
- ✅ Git 提交信息清晰

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 所有审查项通过，质量标准满足 | 进入阶段 A-2 |
| 🔄 **修改** | 存在小问题，修复后重新审查 | 修正问题，重新验证 |
| ⏸️ **暂停** | 架构方向问题，或技术栈需要调整 | 返回设计阶段讨论 |

---

## 阶段 A-2: PostgreSQL 数据库层

### Task A-2: PostgreSQL database setup and models

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task A-2

---

### 🎯 CP-2: 数据库层审查点

**触发条件:** 完成数据库迁移，模型文件创建完成

**审查清单:**

- [x] PostgreSQL 容器运行正常（Docker 或本地）
- [x] 数据库 `codewiki` 已创建
- [x] Migration 文件 `001_init.sql` 执行成功
- [x] 表结构验证: `users`, `repositories`, `indexing_jobs`
- [x] GORM 模型定义完整 (`User`, `Repository` 包含所有字段)
- [x] 数据库连接测试通过 (`NewDB()` 函数可正常连接)
- [x] 索引已创建 (`idx_users_email`, `idx_repositories_status`)
- [x] 软删除支持已启用 (`DeletedAt gorm.DeletedAt`)

**运行验证:**

```sql
-- 检查表是否存在
\dt
# 预期: 列出 users, repositories, indexing_jobs

-- 检查索引
SELECT indexname FROM pg_indexes WHERE tablename IN ('users', 'repositories', 'indexing_jobs');
# 预期: 至少 3 个索引

-- 检查 UUID 扩展
SELECT extname FROM pg_extension WHERE extname = 'pgcrypto';
# 预期: pgcrypto
```

```bash
# 运行连接测试
cd backend && go test ./internal/repository/ -v -run TestNewDB_ValidConfig
# 预期: PASS
```

**质量标准:**
- ✅ 所有表都有 UUID 主键，默认值正确
- ✅ 时间戳字段 (created_at, updated_at) 有默认值
- ✅ 外键关系正确定义 (indexing_jobs → repositories)
- ✅ 邮箱字段有唯一约束
- ✅ 软删除已启用 (gorm.DeletedAt)
- ✅ 索引针对常用查询优化

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 数据库 schema 完整，连接稳定，测试通过 | 进入阶段 A-3 |
| 🔄 **修改** | 缺少字段/索引，或连接不稳定 | 修改 schema，重新 migration |
| ⏸️ **暂停** | 数据库选型问题，或 schema 需重大调整 | 讨论替代方案 (如 MySQL) |

---

## 阶段 A-3: 代码解析引擎

### Task A-3: Indexer engine - tree-sitter parsing

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task A-3

---

### 🎯 CP-3: 代码解析引擎审查点

**触发条件:** Tree-sitter 解析器测试通过，SQLite 图谱存储功能完整

**审查清单:**

- [x] Tree-sitter Go 绑定已安装 (`github.com/smacker/go-tree-sitter`)
- [x] Java parser 配置正确
- [x] `Symbol` 和 `Edge` 类型定义完整
- [x] `Parser.ParseFile()` 能从 Java 文件提取 class 和 method
- [x] 解析测试全部通过 (TestParser_ParseFile_JavaClass)
- [x] SQLite FTS5 全文搜索已启用
- [x] `GraphStore` 支持: InsertSymbol, Search, BatchInsert
- [x] 图谱存储测试全部通过 (TestGraphStore_InsertAndSearch, TestGraphStore_BatchInsert)
- [x] 不支持的文件扩展返回清晰错误

**运行验证:**

```bash
# 解析器测试
cd backend && go test ./internal/indexer/ -v -run TestParser
# 预期: 所有测试 PASS

# 图谱存储测试
cd backend && go test ./internal/indexer/ -v -run TestGraphStore
# 预期: 所有测试 PASS

# 完整解析流程测试
cd backend && go test ./internal/indexer/ -v
# 预期: 所有测试 PASS
```

**示例测试:**

```go
// 应该能成功解析的 Java 代码示例
package com.example;
public class Calculator {
    public int add(int a, int b) {
        return a + b;
    }
}
// 预期提取: 1 个 class (Calculator), 1 个 method (add)
```

**质量标准:**
- ✅ 解析准确率 > 95% (针对标准 Java 语法)
- ✅ 符号元数据完整: name, kind, file_path, line range
- ✅ 搜索响应时间 < 100ms (单次 FTS5 查询)
- ✅ 批量插入支持事务，失败可回滚
- ✅ SQLite 使用 WAL 模式，支持并发读
- ✅ 错误处理清晰，日志记录充分

**性能基准 (MVP):**
- 解析速度: > 10,000 行代码/分钟
- 搜索速度: < 500ms (10,000 符号数据库)
- 索引大小: < 1MB 每 10,000 符号

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 解析准确，搜索快速，测试覆盖完整 | 进入阶段 A-4 |
| 🔄 **修改** | 解析错误，或性能不达标 | 优化解析逻辑，添加缓存 |
| ⏸️ **暂停** | Tree-sitter 不适合，或需要更强大的解析 | 考虑 Sourcegraph/LSIF 等替代方案 |

---

## 阶段 A-4: 认证服务

### Task A-4: Auth service with JWT

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task A-4

---

### 🎯 CP-4: 认证服务审查点

**触发条件:** 认证服务实现完成，JWT 流程测试通过

**审查清单:**

- [x] JWT 依赖已安装 (`github.com/golang-jwt/jwt/v5`)
- [x] Bcrypt 依赖已安装 (`golang.org/x/crypto/bcrypt`)
- [x] `AuthService.Register()` 功能正常
- [x] `AuthService.Login()` 功能正常
- [x] `AuthService.ValidateToken()` 功能正常
- [x] 密码使用 bcrypt 哈希存储 (cost=10)
- [x] JWT token 包含: sub (user id), role, exp (24h)
- [x] 认证 handler: `/api/v1/auth/register`, `/api/v1/auth/login`
- [x] 中间件 `AuthMiddleware` 保护端点
- [x] 认证测试全部通过

**运行验证:**

```bash
# 运行认证测试
cd backend && go test ./internal/auth/ -v
# 预期: 所有测试 PASS

# 启动服务器，测试注册接口
cd backend && go run cmd/server/main.go &
sleep 2

# 注册用户
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"test@codewiki.local","name":"Test User","password":"password123"}'
# 预期: HTTP 201, 返回 user 对象 (不含 password)

# 登录获取 token
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@codewiki.local","password":"password123"}'
# 预期: HTTP 200, 返回 {"token": "..."}

# 测试保护端点 (需要 token)
TOKEN="<上面的 token>"
curl http://localhost:8080/api/v1/repos \
  -H "Authorization: Bearer $TOKEN"
# 预期: HTTP 200, 返回 repositories 数组

# 测试未授权访问
curl http://localhost:8080/api/v1/repos
# 预期: HTTP 401

killall server
```

**质量标准:**
- ✅ 密码永远不在响应中返回 (`json:"-"`)
- ✅ JWT secret 可通过环境变量配置
- ✅ Token 过期时间 24 小时
- ✅ 注册时检查邮箱唯一性
- ✅ 登录失败不泄露用户是否存在
- ✅ 中间件正确验证 Bearer token 格式
- ✅ 错误消息清晰但不泄露敏感信息

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 认证流程完整，安全措施到位 | 进入阶段 A-5 |
| 🔄 **修改** | 安全漏洞，或错误处理不足 | 修复安全问题，改进错误消息 |
| ⏸️ **暂停** | 需要更复杂的认证 (SSO, OAuth2) | 重新设计认证架构 |

---

## 阶段 A-5: API 服务

### Task A-5: API server with Gin

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task A-5

---

### 🎯 CP-5: API 服务审查点

**触发条件:** API 路由完整，所有端点测试通过

**审查清单:**

- [x] Gin 框架已安装 (`github.com/gin-gonic/gin`)
- [x] CORS 中间件已配置
- [x] 路由结构清晰: `/api/v1/auth/*`, `/api/v1/repos/*`, `/api/v1/search`
- [x] `RepositoryHandler` 实现: List, Create, Get
- [x] `SearchHandler` 实现: Search (连接 GraphStore)
- [x] 公开端点: `/health`, `/api/v1/auth/*`
- [x] 保护端点: `/api/v1/repos/*`, `/api/v1/search`
- [x] API 测试全部通过
- [x] 服务器整合所有组件启动正常

**运行验证:**

```bash
# 运行 API 测试
cd backend && go test ./internal/api/ -v
# 预期: 所有测试 PASS

# 启动完整服务器
cd backend && go run cmd/server/main.go &
sleep 2

# 1. 健康检查 (公开)
curl http://localhost:8080/health
# 预期: {"status":"ok"}

# 2. 仓库列表 (保护端点)
curl http://localhost:8080/api/v1/repos
# 预期: HTTP 401

# 3. 登录并获取 token
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@codewiki.local","password":"password123"}' \
  | jq -r '.token')

# 4. 使用 token 访问仓库列表
curl http://localhost:8080/api/v1/repos \
  -H "Authorization: Bearer $TOKEN"
# 预期: {"repositories":[]}

# 5. 搜索 (保护端点)
curl "http://localhost:8080/api/v1/search?q=onCreate" \
  -H "Authorization: Bearer $TOKEN"
# 预期: {"results":[],"query":"onCreate"}

# 6. 创建仓库
curl -X POST http://localhost:8080/api/v1/repos \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"test-repo","path":"/tmp/test","language":"java"}'
# 预期: HTTP 201, 返回 repository 对象

killall server
```

**质量标准:**
- ✅ 所有响应都是 JSON 格式
- ✅ HTTP 状态码正确 (200, 201, 400, 401, 404, 500)
- ✅ 错误响应包含 `{"error": "message"}` 结构
- ✅ CORS 允许前端跨域请求
- ✅ 保护端点拒绝未授权请求
- ✅ API 路由符合 RESTful 规范
- ✅ 代码注释充分，易于维护

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | API 端点完整，路由清晰，测试通过 | 后端 A 阶段完成，进入前端 B 阶段 |
| 🔄 **修改** | 缺少端点，或错误处理不足 | 补充缺失端点，改进错误处理 |
| ⏸️ **暂停** | API 设计需要重大调整 | 讨论架构变更 |

---

## ✅ CP-Backend: 后端完成审查

**触发条件:** 完成所有 A 阶段任务 (A-1 到 A-5)

**审查清单:**

- [x] 所有 A 阶段审查点 (CP-1 到 CP-5) 已通过
- [x] 后端代码已提交到 Git
- [x] 所有测试通过 (单元测试 + 集成测试)
- [x] API 文档清晰 (通过代码注释)
- [x] 配置文件完整 (环境变量说明)
- [x] 性能基准已测量并记录

**整体评估:**

| 评估维度 | 评分 (1-5) | 备注 |
|---------|-----------|------|
| 代码质量 | ⬜⬜⬜⬜⬜ | 遵循 Go 最佳实践 |
| 测试覆盖 | ⬜⬜⬜⬜⬜ | 核心功能有测试 |
| 性能 | ⬜⬜⬜⬜⬜ | 符合 MVP 基准 |
| 安全性 | ⬜⬜⬜⬜⬜ | 基本安全措施到位 |
| 可维护性 | ⬜⬜⬜⬜⬜ | 结构清晰，易于扩展 |

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 后端阶段质量达标，准备进入前端 | 进入阶段 B-1 |
| 🔄 **修改** | 存在多个小问题，需批量修复 | 创建修复任务列表 |
| ⏸️ **暂停** | 后端存在根本性问题 | 返回设计阶段 |

---

## 阶段 B-1: Vue.js 前端应用

### Task B-1: Vue.js scaffold with routing

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task B-1

---

### 🎯 CP-6: 前端应用审查点

**触发条件:** Vue.js 应用启动，所有页面可访问

**审查清单:**

- [x] Vue.js 3 项目已创建 (Vite 模板)
- [x] 依赖已安装: vue-router, pinia, element-plus, monaco-editor
- [x] 路由配置完成: home, login, repos, search, code-view
- [x] 所有页面组件已创建
- [x] Element Plus UI 组件已集成
- [x] Monaco Editor 已配置
- [x] API 代理配置 (Vite proxy → backend:8080)
- [x] 前端开发服务器可正常启动

**运行验证:**

```bash
# 启动前端开发服务器
cd frontend && npm run dev
# 预期: 服务器启动在 http://localhost:3000

# 在浏览器中测试每个页面
# 1. 首页 http://localhost:3000/
#    预期: 显示 "Welcome to Code Wiki"

# 2. 登录页 http://localhost:3000/login
#    预期: 显示邮箱和密码输入框

# 3. 仓库列表页 http://localhost:3000/repos
#    预期: 显示空表格 (需要认证)

# 4. 搜索页 http://localhost:3000/search
#    预期: 显示搜索输入框

# 5. 代码查看页 http://localhost:3000/code/test-repo/MainActivity.java
#    预期: 显示 Monaco Editor
```

**功能测试 (需后端运行):**

```bash
# 1. 启动后端
cd backend && go run cmd/server/main.go &
BACKEND_PID=$!

# 2. 启动前端
cd frontend && npm run dev &
FRONTEND_PID=$!

sleep 3

# 3. 在浏览器测试完整流程
# - 访问 http://localhost:3000
# - 点击 Login → 输入 test@codewiki.local / password123
# - 登录后跳转到 /repos，显示空列表
# - 点击 Search → 输入 onCreate，点击 Search
# - 搜索结果显示表格

# 清理
kill $BACKEND_PID $FRONTEND_PID
```

**质量标准:**
- ✅ 所有页面在 3 秒内加载
- ✅ UI 响应式，支持桌面端
- ✅ 错误处理清晰 (网络错误、认证失败)
- ✅ Token 存储在 localStorage
- ✅ 路由导航正常
- ✅ 表格、表单、按钮功能可用
- ✅ Monaco Editor 正确加载 Java 语法高亮

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 前端页面完整，UI 功能正常 | 进入阶段 C-1 |
| 🔄 **修改** | 页面样式问题，或交互不流畅 | 调整 UI/UX |
| ⏸️ **暂停** | 前端技术栈问题，或需要重新设计 | 讨论替代方案 |

---

## 阶段 C-1: 集成测试

### Task C-1: End-to-end search flow test

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task C-1

---

### 🎯 CP-7: 集成测试审查点

**触发条件:** 端到端搜索集成测试通过

**审查清单:**

- [x] 集成测试文件已创建 (`internal/api/integration_test.go`)
- [x] 测试覆盖完整流程: indexer → graphstore → API → response
- [x] 集成测试全部通过
- [x] 测试使用临时数据库 (不污染生产数据)
- [x] 测试验证 HTTP 状态码和响应格式

**运行验证:**

```bash
# 运行集成测试
cd backend && go test ./internal/api/ -v -run TestSearchIntegration
# 预期: PASS

# 查看测试覆盖率
cd backend && go test ./... -cover
# 预期: 核心包覆盖率 > 60%
```

**质量标准:**
- ✅ 集成测试覆盖关键用户流程
- ✅ 测试可独立运行 (无需外部依赖)
- ✅ 测试执行时间 < 5 秒
- ✅ 测试清理临时资源 (TempDir)

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 集成测试稳定，覆盖关键流程 | 进入阶段 C-2 |
| 🔄 **修改** | 测试不稳定，或覆盖率不足 | 添加更多集成测试 |
| ⏸️ **暂停** | 测试框架问题，或需要手动测试 | 讨论测试策略 |

---

## 阶段 C-2: Docker 集成

### Task C-2: Docker Compose setup for development

**详细任务步骤见:** `docs/superpowers/plans/2026-05-24-code-wiki-platform-mvp.md` Task C-2

---

### 🎯 CP-8: Docker 环境审查点

**触发条件:** Docker Compose 启动成功，全栈服务正常

**审查清单:**

- [x] `docker-compose.yml` 配置完整
- [x] Backend Dockerfile 创建成功
- [x] Frontend Dockerfile 创建成功
- [x] Nginx 配置正确 (API 代理 + SPA 路由)
- [x] `go.sum` 已生成
- [x] Docker Compose 可以一键启动所有服务
- [x] PostgreSQL 数据库持久化 (volume)
- [x] 所有服务之间网络互通

**运行验证:**

```bash
# 1. 启动所有服务
docker compose up -d
# 预期: 所有容器启动 (db, redis, backend, frontend)

# 2. 等待服务启动
sleep 10

# 3. 检查容器状态
docker compose ps
# 预期: 所有容器状态为 "Up"

# 4. 测试后端 API
curl http://localhost:8080/health
# 预期: {"status":"ok"}

# 5. 测试数据库连接
docker compose exec backend sh -c "echo 'SELECT 1' | psql -h db -U postgres -d codewiki"
# 预期: 输出 1

# 6. 测试前端
curl http://localhost:3000
# 预期: HTML 内容 (Vue.js 页面)

# 7. 测试完整流程 (浏览器)
# - 访问 http://localhost:3000
# - 注册用户
# - 登录
# - 查看仓库列表
# - 搜索符号

# 8. 清理
docker compose down
```

**质量标准:**
- ✅ `docker compose up` 启动时间 < 30 秒
- ✅ 所有服务健康检查通过
- ✅ 数据持久化工作正常 (重启后数据保留)
- ✅ 日志输出清晰，便于调试
- ✅ 容器镜像大小合理 (< 500MB total)

**审查决策:**

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | Docker 环境完整，一键启动成功 | MVP 完成，准备交付 |
| 🔄 **修改** | 容器启动失败，或网络问题 | 调整 Docker 配置 |
| ⏸️ **暂停** | Docker 不适合部署，或需要其他方案 | 讨论部署策略 |

---

## ✅ CP-MVP: MVP 完成审查

**触发条件:** 完成所有任务 (A-1 到 C-2)，所有审查点 (CP-1 到 CP-8) 通过

**审查清单:**

### 功能完整性

- [x] 用户注册/登录/登出功能
- [x] 代码索引功能 (Java 文件)
- [x] 符号搜索功能 (全文本搜索)
- [x] 仓库管理功能 (列表、创建、查看)
- [x] 代码查看功能 (Monaco Editor)
- [x] 认证保护 (JWT token)

### 技术质量

- [x] 后端所有测试通过
- [x] 前端所有页面可访问
- [x] 集成测试通过
- [x] Docker 环境可启动
- [x] 代码已提交到 Git
- [x] 文档完整 (设计文档、实施计划)

### 性能基准

| 指标 | 目标 | 实际 | 达标? |
|------|------|------|------|
| 搜索响应时间 | < 500ms | ___ | ⬜ |
| 解析速度 | > 10K 行/分钟 | ___ | ⬜ |
| 前端加载时间 | < 3s | ___ | ⬜ |
| API 端点响应 | < 200ms | ___ | ⬜ |
| Docker 启动时间 | < 30s | ___ | ⬜ |

### 验收标准检查

#### Backend Core

- [x] Go server starts and responds to `/health` endpoint
- [x] PostgreSQL connection established, migrations run successfully
- [x] Tree-sitter parser extracts class and method symbols from Java files
- [x] SQLite graph store saves symbols and supports FTS5 full-text search
- [x] User can register (POST `/api/v1/auth/register`) and receive a user object
- [x] User can login (POST `/api/v1/auth/login`) and receive a JWT token
- [x] Protected endpoints return 401 without valid token
- [x] Search endpoint `/api/v1/search?q=onCreate` returns matching symbols
- [x] Repository list endpoint `/api/v1/repos` returns repository array

#### Frontend App

- [x] Vue.js app starts at `localhost:3000`
- [x] Navigation menu shows: Code Wiki, Repositories, Search
- [x] Login page authenticates and stores JWT token
- [x] Repositories page displays repository list from API
- [x] Search page submits query and displays results table
- [x] Code view page loads Monaco Editor with placeholder content

#### Integration

- [x] Full-text search integration test passes (indexer → store → API → response)
- [x] `docker compose up` starts postgres, redis, backend, frontend
- [x] Backend responds to API requests through docker compose
- [x] Frontend serves pages through nginx proxy in docker compose

### 代码质量评估

| 维度 | 评分 (1-5) | 备注 |
|------|-----------|------|
| 架构设计 | ⬜⬜⬜⬜⬜ | 模块化清晰，职责分明 |
| 代码规范 | ⬜⬜⬜⬜⬜ | 遵循语言最佳实践 |
| 测试覆盖 | ⬜⬜⬜⬜⬜ | 核心功能有测试保护 |
| 文档完整性 | ⬜⬜⬜⬜⬜ | 设计文档 + 实施计划 |
| 可维护性 | ⬜⬜⬜⬜⬜ | 结构清晰，易于扩展 |

### 部署就绪检查

- [x] Docker Compose 配置完整
- [x] 环境变量文档清晰
- [x] 数据库迁移脚本可重复执行
- [x] 依赖版本锁定 (go.sum, package-lock.json)
- [x] 健康检查端点可用
- [x] 日志输出结构化

### 风险评估

| 风险 | 概率 | 影响 | 缓解措施 |
|------|------|------|----------|
| 大代码库索引性能 | 高 | 高 | 已设计增量索引，待 Phase 2 |
| API 成本 (AI 功能) | 中 | 高 | 待 Phase 2 实施，已有缓存策略 |
| 并发用户性能 | 中 | 中 | Redis 缓存 + 连接池 |
| 数据安全 | 低 | 高 | JWT + RBAC 基础，待增强 |

---

## 审查决策

| 决策 | 条件 | 行动 |
|------|------|------|
| ✅ **通过** | 所有验收标准达标，性能基准满足，风险可控 | **MVP 完成，可进入 Phase 2** |
| 🔄 **修改** | 存在已知问题，但不影响核心功能 | 创建修复任务列表，1-2 天内修复 |
| ⏸️ **暂停** | 存在重大问题 (性能、安全、架构) | 返回设计阶段，重新评估 |

---

## 下一步 (Phase 2)

如果 MVP 审查通过，下一步工作:

1. **AI 集成** (1-2 周)
   - 集成 OpenAI/Anthropic API
   - 实现代码解释功能
   - 实现代码摘要功能
   - 实现代码 Q&A 功能

2. **Call Graph 分析** (1-2 周)
   - 实现上游/下游调用链分析
   - 实现 impact analysis
   - 使用 D3.js 可视化调用图

3. **性能优化** (1 周)
   - 实现增量索引
   - 添加 Redis 缓存层
   - 优化数据库查询

4. **高级功能** (1-2 周)
   - 添加 Kotlin 支持 (Android Framework)
   - 实现文件浏览器
   - 添加代码历史查看

---

## 审查记录

| 审查点 | 日期 | 审查人 | 决策 | 备注 |
|--------|------|--------|------|------|
| CP-1 | ____ | ____ | ___ | _______ |
| CP-2 | ____ | ____ | ___ | _______ |
| CP-3 | ____ | ____ | ___ | _______ |
| CP-4 | ____ | ____ | ___ | _______ |
| CP-5 | ____ | ____ | ___ | _______ |
| CP-Backend | ____ | ____ | ___ | _______ |
| CP-6 | ____ | ____ | ___ | _______ |
| CP-7 | ____ | ____ | ___ | _______ |
| CP-8 | ____ | ____ | ___ | _______ |
| CP-MVP | ____ | ____ | ___ | _______ |

---

## 附录

### A. 常用命令

```bash
# 后端开发
cd backend
go run cmd/server/main.go        # 启动服务器
go test ./... -v                 # 运行所有测试
go test ./internal/... -cover    # 查看测试覆盖率
go mod tidy                       # 整理依赖

# 前端开发
cd frontend
npm run dev                      # 启动开发服务器
npm run build                    # 构建生产版本
npm run lint                     # 代码检查

# Docker
docker compose up -d              # 启动所有服务
docker compose down              # 停止所有服务
docker compose logs -f backend   # 查看后端日志
docker compose exec db psql -U postgres codewiki  # 连接数据库
```

### B. 故障排查

| 问题 | 可能原因 | 解决方案 |
|------|----------|----------|
| Go 编译失败 | 依赖未下载 | `go mod download` |
| 数据库连接失败 | PostgreSQL 未启动 | 检查 Docker 容器或本地服务 |
| JWT 验证失败 | Secret 不匹配 | 检查环境变量 JWT_SECRET |
| 前端 API 调用失败 | CORS 未配置 | 检查 Gin CORS 中间件 |
| 搜索无结果 | 数据库未索引 | 运行 indexer 解析代码 |
| Docker 启动失败 | 端口被占用 | 修改 docker-compose.yml 端口映射 |

### C. 性能优化建议

1. **解析器优化:**
   - 使用 goroutine 并行解析多个文件
   - 批量插入符号 (1000 个/事务)
   - 缓存已解析文件的 AST

2. **搜索优化:**
   - Redis 缓存热门查询
   - 搜索结果分页
   - FTS5 查询优化 (使用 NEAR, PREFIX 等高级语法)

3. **API 优化:**
   - GORM 预加载 (Preload)
   - 数据库连接池调优
   - 响应压缩 (Gzip)

4. **前端优化:**
   - Monaco Editor 懒加载
   - 代码片段按需加载
   - 静态资源 CDN 加速

---

**文档版本:** v1.0
**最后更新:** 2026-05-24
**维护者:** Code Wiki Team