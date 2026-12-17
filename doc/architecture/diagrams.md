# Now & Again — 架构图与流程图

本文集中展示系统的上下文、部署、组件关系、关键流程与数据模型。图示使用 Mermaid 编写，可在 GitHub、VS Code Markdown 预览等支持 Mermaid 的环境中直接渲染；文字说明见 [系统架构总览](overview.md)。

## 1. 系统上下文图

展示外部用户、客户端入口、服务端与外部依赖之间的关系。

```mermaid
flowchart LR
    subgraph ClientLayer["客户端入口"]
        Web["Web SPA - Vue 3"]
        CLI["CLI - na"]
        SDK["Go SDK"]
        AIClient["AI 助手 / 外部脚本"]
    end

    subgraph Server["Now & Again Server - Go 1.25 + Gin"]
        API["REST API - JWT / API Key"]
        Static["WebUI - 内嵌前端 dist"]
        Core["领域服务 + 插件系统"]
        Cron["调度引擎 - pkg/scheduler"]
    end

    DB[("SQLite")]
    Upstream["远程模板订阅 - HTTP YAML"]

    Web -->|"HTTP / X-Family-Id / X-Timezone"| API
    Static -->|"静态资源"| Web
    CLI -->|"REST + API Key"| API
    SDK -->|"REST + API Key"| API
    AIClient -->|"REST + API Key"| API
    API --> Core
    Core --> DB
    Cron -->|"任务触发回调"| Core
    Core -->|"拉取模板"| Upstream
```

- Web / CLI / SDK / AI 助手统一通过 REST API 收敛到同一套领域模型。
- 服务端仅依赖 SQLite 与可选的远程模板订阅，单二进制即可运行。
- CLI 与 SDK 通过 `X-Family-Id`、`X-Timezone` 与 API Key 访问家庭级资源。

## 2. 容器与部署图

展示单机 Docker 部署与开发环境的结构。

```mermaid
flowchart TD
    subgraph Browser["浏览器 / 手机"]
        Frontend["frontend/dist"]
    end

    subgraph Container["Docker 容器 now-and-again"]
        Server["Go 二进制 na-server"]
        Embedded["internal/webui/dist"]
        Data["/data 数据卷 - SQLite / uploads / logs / templates"]
    end

    subgraph Dev["开发环境"]
        Vite["Vite dev server :5173"]
        Proxy["Vite /api 代理到 :8080"]
    end

    ExternalClient["CLI / SDK / AI 助手"]
    Upstream["远程模板 YAML"]

    Frontend -->|"HTTP :8080"| Server
    Server --> Embedded
    Server --> Data
    ExternalClient -->|"REST :8080"| Server
    Server -->|"HTTP 订阅"| Upstream
    Vite --> Proxy -->|"开发代理"| Server
```

- 生产镜像将前端构建产物复制到 `backend/internal/webui/dist` 并通过 Go `embed` 嵌入二进制。
- 数据目录包含 SQLite 数据库、上传图片、日志、迁移备份与自定义模板。
- 开发模式 `make dev` 默认仅本机监听（前端 `localhost:5173`、后端 `127.0.0.1:8080`）；使用 `make dev NET=lan` 监听局域网并提示按需执行 `make dev-firewall` 配置防火墙。Vite `/api` 与 `/uploads` 代理到本机 `8080`。

## 3. 后端分层与组件关系

展示接入层、应用层、持久化层及插件系统之间的关系。

```mermaid
flowchart LR
    subgraph Transport["接入层"]
        Router["Gin Router - RouteDeps"]
        Middleware["Middleware - RequestTimezone / JWT / Scope / Family / Owner / Admin"]
        Handler["Handlers - Task / Todo / Family / ICS / Template ..."]
    end

    subgraph Application["应用层"]
        Service["Services - Task / Todo / Family / Template / ICS ..."]
        Orchestrator["taskOrchestrator - Scheduler / Clock"]
        Dispatch["taskDispatch - 调度注册 / 待办生成"]
        Policy["todopolicy - 上次待办策略"]
        TaskKind["taskkind.Handler - simple / inspection / chain"]
        Template["tasktemplate.Provider - builtin / http"]
        Err["apperr - 类型化业务错误"]
    end

    subgraph Persistence["持久化层"]
        Ports["Repository Ports - TaskStore / UnitOfWork"]
        Repo["GORM Repositories"]
        Migrator["Migrator - v1 / v2 / v3"]
        DB[("SQLite")]
    end

    Router --> Middleware --> Handler --> Service
    Service --> Orchestrator
    Service --> Dispatch
    Dispatch --> Policy
    Service --> TaskKind
    Service --> Template
    Service --> Ports --> Repo --> DB
    Migrator --> DB
    Service -.->|"返回错误"| Err
    Err -.->|"errors.As 映射"| Handler
```

组件职责：

| 组件 | 位置 | 职责 |
|------|------|------|
| `internal/app` | 组合根 | 装配配置、数据库、迁移、仓储、服务、调度器、Handler 与路由 |
| `internal/middleware` | 接入层 | 请求时区解析、CORS、JWT/API Key、Scope、Family、Owner、Admin 校验 |
| `internal/handler` | 接入层 | HTTP 参数绑定、统一响应、`apperr` 映射、路由注册 |
| `internal/service` | 应用层 | 业务规则、事务编排、插件调度、策略执行 |
| `internal/repository` | 持久化层 | GORM 仓储实现、迁移、种子数据、窄接口端口 |
| `pkg/taskkind` | 插件系统 | 任务类型生命周期与待办事件分发 |
| `pkg/todopolicy` | 插件系统 | 下一次触发时对上次未完成待办的处理策略 |
| `pkg/tasktemplate` | 插件系统 | 模板 Provider 同步与模板存储 |
| `pkg/schedule` / `pkg/scheduler` | 调度 | 调度语义计算与 Gocron 一次性重排 |

## 4. 请求处理时序

展示一次受保护 API 请求的完整处理链路。

```mermaid
sequenceDiagram
    autonumber
    participant Client
    participant MW as Middleware
    participant Handler
    participant Service
    participant Repo as Repository Ports
    participant DB as SQLite

    Client->>MW: HTTP 请求 + JWT/API Key + X-Family-Id + X-Timezone
    MW->>MW: RequestTimezone / CORS / JWT / Scope / Family / Owner / Admin
    MW->>Handler: 放行请求
    Handler->>Handler: userCtx 解析为 requestctx.Scope
    Handler->>Service: 调用业务契约
    Service->>Repo: TaskStore / UnitOfWork.WithinTx
    Repo->>DB: SQL 查询或写入
    DB-->>Repo: 返回结果
    Repo-->>Service: 返回 model
    alt 成功
        Service-->>Handler: 返回 DTO
        Handler-->>Client: success response
    else 已知业务错误
        Service-->>Handler: 返回 apperr typed error
        Handler->>Handler: errors.As 映射 HTTP 状态与 ErrorCode
        Handler-->>Client: error response
    else 未知错误
        Handler-->>Client: 500 INTERNAL_ERROR
    end
```

说明：

- `requestctx.Scope` 替代隐式字符串 context key，统一携带 `UserID`、`FamilyID`、`RequestTimezone`。
- Handler 只通过 `errors.As` 与 `errors.Is` 识别 `apperr` 及 `gorm.ErrRecordNotFound`，不再使用字符串启发式兜底。
- 事务通过 `UnitOfWork.WithinTx` 与窄接口 `TaskStore` 暴露，业务服务不直接依赖 GORM 细节。

## 5. 任务调度与待办生成流程

展示定时触发、上一轮待办处理策略与待办创建的完整流程。

```mermaid
flowchart TD
    Start["Gocron 触发任务"] --> Load["taskDispatch.onTaskTriggered 加载任务"]
    Load --> Enabled{"任务已启用?"}
    Enabled -->|"否"| End["结束"]
    Enabled -->|"是"| Anchor["计算本次 anchor 与 dueDate"]
    Anchor --> Force{"是否 force 手动触发?"}
    Force -->|"是"| Claim["尝试占用 active_todo_id"]
    Force -->|"否"| Root{"是否根任务?"}
    Root -->|"否"| Claim
    Root -->|"是"| Pending["查询 root 树下 pending 待办"]
    Pending --> HasPending{"存在 pending 待办?"}
    HasPending -->|"否"| Claim
    HasPending -->|"是"| Policy["todopolicy.Resolve 按任务策略 Apply"]
    Policy --> Decision{"Decision.CreateNew?"}
    Decision -->|"否"| End
    Decision -->|"是"| Claim
    Claim --> Claimed{"active_todo_id 占用成功?"}
    Claimed -->|"否"| End
    Claimed -->|"是"| Create["创建 pending Todo / 写 generated 日志 / 更新 last_todo_at"]
    Create --> Once{"是否 once 任务?"}
    Once -->|"是"| Archive["归档任务"]
    Once -->|"否"| End
    Archive --> End
```

关键点：

- `force=true` 用于手动触发，跳过策略与去重逻辑。
- 根任务在生成新待办前，会把 root 树下的 pending 待办交给策略处理。
- `SetActiveTodoID` 作为最终原子占用保护，防止并发重复生成。
- 待办时间锚定触发瞬时 `anchor`，而不是当前处理时间，避免漂移。

## 6. 上次待办处理策略

当下一次触发遇到上次未完成待办时，通过策略插件决定如何处理。

```mermaid
flowchart LR
    Pending["检测到上次 pending 待办"] --> Resolve["按任务 previous_todo_strategy 解析策略"]
    Resolve --> Keep["keep - 保留旧待办并跳过本次生成"]
    Resolve --> UpdateTime["update_time - 更新旧待办时间，不新建"]
    Resolve --> Skip["skip - 旧待办置为 skipped 并生成本次"]
    Resolve --> Multiple["allow_multiple - 保留旧待办并生成本次"]
    Resolve --> Custom["自定义策略 - init 注册"]
```

| 策略 | 行为 | 是否创建本次待办 |
|------|------|------------------|
| `keep`（默认） | 保留上次未完成待办及其时间，保持历史行为 | 否 |
| `update_time` | 保留原待办 ID，将 `due_start` / `due_date` 更新为本次触发的窗口 | 否 |
| `skip` | 将上次未完成待办标记为 `skipped`，清理 `active_todo_id` | 是 |
| `allow_multiple` | 保留上次待办，同时允许本次生成新待办 | 是 |

策略机制遵循开闭原则：

- 策略接口与注册表位于 `backend/pkg/todopolicy`，`Strategy` 实现 `Name()`、`Description()`、`Apply()`。
- 内置策略位于 `backend/pkg/todopolicy/builtin`，每个策略通过 `init()` 调用 `todopolicy.Register()` 自动注册。
- `GET /api/task-policies` 动态返回已注册策略列表，供前端任务表单选择。
- 新增策略只需添加一个实现文件与 `init()` 注册，无需修改调度主流程。

## 7. 任务模板同步与渲染流程

展示模板 Provider 如何将 YAML 同步到数据库并被前端渲染使用。

```mermaid
sequenceDiagram
    autonumber
    participant Boot as 启动或手动刷新
    participant Svc as TaskTemplateService
    participant Reg as Provider Registry
    participant Provider as builtin 或 http Provider
    participant Storage as TemplateStorage
    participant DB as task_templates

    Boot->>Svc: SyncAll / RefreshSubscription
    Svc->>Reg: GetProvider(code)
    Reg-->>Svc: 返回 Provider 实现
    Svc->>Provider: Sync(ctx, storage)
    Provider->>Provider: 读取 YAML 并解析 templates
    Provider->>Storage: 开启事务并写入模板
    Storage->>DB: UpsertTemplate / DeleteTemplate
    DB-->>Storage: 成功
    Storage-->>Provider: 提交事务
    Provider-->>Svc: 更新 LastSyncAt / SyncStatus
    Svc-->>Boot: 返回同步结果
```

- **builtin Provider**：读取 `${DATA_DIR}/templates` 下管理员放置的 YAML 文件。
- **http Provider**：按系统级/家庭级订阅 URL 拉取远程 YAML。
- Provider 先完成网络/文件读取与解析，再在单个事务中写入数据库，失败不会产生半同步状态。

## 8. 前端组件与数据流

展示 Vue 3 SPA 的入口、状态、组件与 API 客户端关系。

```mermaid
flowchart TD
    subgraph Entry["入口"]
        Main["main.ts"]
        Router["router/index.ts - 登录 / 管理员 / 家庭守卫"]
    end

    subgraph UI["视图与组件"]
        Views["views 页面"]
        Modals["TaskFormModal / TaskLogModal"]
        TaskCard["TaskCard / 任务类型组件"]
        Composables["useScheduleBuilder / useTaskKinds / timezone"]
    end

    subgraph State["状态与请求"]
        Auth["stores/auth.ts"]
        Family["stores/family.ts"]
        Api["api/client.ts - 统一请求管线 / 刷新 / X-Timezone"]
    end

    Backend["Backend REST API"]

    Main --> Router --> Views
    Views --> Modals
    Views --> TaskCard
    Views --> Composables
    Views --> Auth
    Views --> Family
    Modals --> Api
    TaskCard --> Api
    Auth --> Api
    Family --> Api
    Api -->|"REST + X-Family-Id + X-Timezone"| Backend
```

- `TaskView` 只负责列表、过滤和操作编排，表单与日志弹窗已拆分到 `TaskFormModal` / `TaskLogModal`。
- `useScheduleBuilder` 统一调度字段状态与 `schedule_data` 构造。
- `useFamilyStore` 缓存当前家庭信息与默认时区，避免多个页面重复请求 `/families/:id`。
- `api/client.ts` 统一处理鉴权头、时钟时区头、401 刷新与错误映射。

## 9. 核心数据模型 ER 图

展示主要数据表及关联关系，完整字段说明见 [数据库 Schema](../database/schema.md)。

```mermaid
erDiagram
    USERS ||--o{ ACCOUNTS : "拥有"
    USERS ||--o{ USER_ROLES : "拥有"
    ROLES ||--o{ USER_ROLES : "授予"
    USERS ||--o{ FAMILY_MEMBERS : "加入"
    FAMILIES ||--o{ FAMILY_MEMBERS : "包含"
    FAMILIES ||--o{ FAMILY_GROUPS : "包含"
    FAMILY_GROUPS ||--o{ FAMILY_GROUP_MEMBERS : "包含"
    USERS ||--o{ FAMILY_GROUP_MEMBERS : "加入"
    FAMILIES ||--o{ TASKS : "拥有"
    FAMILY_GROUPS ||--o{ TASKS : "分配"
    LOCATIONS ||--o{ TASKS : "关联"
    TASKS ||--o{ TODOS : "生成"
    TASKS ||--o{ TASK_LOGS : "记录"
    TODOS ||--o{ TASK_LOGS : "记录"
    USERS ||--o{ TODOS : "指派"
    FAMILIES ||--o{ FLOOR_PLANS : "拥有"
    IMAGES ||--o{ FLOOR_PLANS : "被引用"
    FLOOR_PLANS ||--o{ LOCATIONS : "包含"
    FAMILIES ||--o{ LOCATIONS : "拥有"
    FAMILIES ||--o{ ICS_FEEDS : "订阅"
    API_KEYS ||--o{ ICS_FEEDS : "鉴权"
    USERS ||--o{ API_KEYS : "创建"
    FAMILIES ||--o{ TASK_TEMPLATES : "可选拥有"
    FAMILIES ||--o{ TASK_TEMPLATE_SUBSCRIPTIONS : "可选拥有"

    USERS {
        string id PK
        string display_name
        string email UK
        string timezone
        string default_family_id FK
    }
    ACCOUNTS {
        string id PK
        string user_id FK
        string provider
        string username UK
    }
    ROLES {
        string id PK
        string name UK
    }
    USER_ROLES {
        string user_id PK
        string role_id PK
    }
    FAMILIES {
        string id PK
        string name
        string invite_code UK
        string timezone
        bool archived
    }
    FAMILY_MEMBERS {
        string id PK
        string family_id FK
        string user_id FK
        string role
        string status
    }
    FAMILY_GROUPS {
        string id PK
        string family_id FK
        string name
    }
    FAMILY_GROUP_MEMBERS {
        string id PK
        string group_id FK
        string user_id FK
        string role
        string status
    }
    TASKS {
        string id PK
        string family_id FK
        string root_task_id FK
        string name
        string schedule_type
        string timezone
        string previous_todo_strategy
        string active_todo_id
    }
    TODOS {
        string id PK
        string task_id FK
        string root_id FK
        string status
        datetime due_start
        datetime due_date
    }
    TASK_LOGS {
        string id PK
        string task_id FK
        string todo_id FK
        string status
        string message
    }
    FLOOR_PLANS {
        string id PK
        string family_id FK
        string image_id FK
        bool is_cover
    }
    LOCATIONS {
        string id PK
        string family_id FK
        string floor_plan_id FK
        string kind
        string name
    }
    IMAGES {
        string id PK
        string storage_type
        string file_path
    }
    ICS_FEEDS {
        string id PK
        string family_id FK
        string api_key_id FK
        string access_token UK
    }
    API_KEYS {
        string id PK
        string user_id FK
        string key_prefix UK
        string scopes
    }
    TASK_TEMPLATES {
        string id PK
        string family_id FK
        string provider_code
        string template_code
        string task_defaults
    }
    TASK_TEMPLATE_SUBSCRIPTIONS {
        string id PK
        string family_id FK
        string provider_code
        string url
    }
```

## 10. 扩展点速查

| 扩展点 | 接口/注册位置 | 新增方式 |
|--------|---------------|---------|
| 任务类型 | `pkg/taskkind` | 实现 `Handler`，`init()` 调用 `taskkind.Register()` |
| 上次待办策略 | `pkg/todopolicy` | 实现 `Strategy`，`init()` 调用 `todopolicy.Register()` |
| 模板 Provider | `pkg/tasktemplate` | 实现 `Provider`，`init()` 调用 `tasktemplate.Register()` |
| 地点类型 | `pkg/locationkind` | 实现 `Handler`，`init()` 调用 `locationkind.Register()` |
| 调度类型 | `pkg/schedule` | 在统一调度语义中扩展类型解析与下次触发计算 |
| 数据库模型 | `pkg/model` | 定义模型并在 `init()` 调用 `model.RegisterModel()` |
