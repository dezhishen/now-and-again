# Now & Again — 系统架构

## 技术栈

| 层 | 技术 |
|---|------|
| 前端 | Vue 3 + Vite + TypeScript + Pinia + Tailwind CSS + vue-i18n (pnpm) |
| 后端 | Go 1.25 + Gin + GORM (github.com/glebarez/sqlite, 纯 Go 无 CGO) |
| CLI | Go + Cobra，通过 HTTP / API Key 调用后端 |
| 数据库 | SQLite |

## 分层架构

```
┌──────────────────────────────────────────┐
│  Frontend (Vue 3 SPA)    CLI (Cobra)     │
├──────────────────────────────────────────┤
│  Handler (Gin)    Middleware (JWT/Scope) │
├──────────────────────────────────────────┤
│  Service                                 │
├──────────────────────────────────────────┤
│  Repository (GORM)                       │
├──────────────────────────────────────────┤
│  SQLite                                  │
└──────────────────────────────────────────┘

backend/pkg/ — 公共类型、调度器、插件系统（schedule / taskkind / tasktemplate / locationkind / todopolicy / hook / notification / scheduler）
```

### 组件关系图

```mermaid
flowchart TB
    subgraph Clients["客户端"]
        WEB["Web SPA<br/>Vue 3 + Pinia + i18n"]
        CLI["CLI<br/>Cobra"]
        SDK["Go SDK"]
        EXT["ICS 订阅客户端"]
    end

    subgraph Backend["Go 后端"]
        MW["Middleware<br/>JWT / API Key / ScopeGuard"]
        H["Handlers<br/>Gin"]
        S["Services<br/>Task / Todo / Family / ICS / Template"]
        REG["注册表与 Actions<br/>schedule · taskkind · todopolicy<br/>tasktemplate · locationkind"]
        DISP["Dispatch / Scheduler<br/>pkg/scheduler"]
        REPO["Repository<br/>GORM"]
    end

    DB[("SQLite")]

    WEB -->|"REST + Cookie/Z or X-API-Key"| MW
    CLI -->|"REST + X-API-Key"| MW
    SDK -->|"REST + X-API-Key"| MW
    EXT -->|"GET /api/ics/:token.ics"| H
    MW --> H --> S
    S --> REG
    S --> REPO
    DISP --> S
    REPO --> DB
    S -->|"复用"| DISP
```

### 策略/类型分发（开放封闭原则）

所有多策略、多类型分支统一通过「注册表 map + Action 方法」分发；新增类型只需实现对应 Action 并在 `init()` 或注册函数中登记，主流程不做 `switch` / 类型等值判断。

```mermaid
flowchart LR
    CALL["业务入口"] --> KEY["读取 type / strategy 字段"]
    KEY --> GET["registry map.get(type)"]
    GET --> ACT["Action 实例"]
    ACT --> METHODS["调用 Action 方法<br/>Validate / Next / BuildData / Handle / Render"]
    METHODS --> OUT["返回结果"]
    NEW["新增类型"] -.->|"init() 注册"| REG[(注册表 map)]
    REG -.-> GET
```

## 项目结构

```
backend/
  cmd/server/main.go      入口
  internal/
    handler/               HTTP 处理器
    service/               业务逻辑（user/family/task/todo/log/floorplan/ics/apikey/calendar/image/task_template/webhook/notification）
    repository/            数据访问 + AutoMigrate
    middleware/             JWT / API Key / Scope 鉴权
    config/                配置
    logger/                日志
  pkg/
    types/                 共享 DTO + model→DTO 转换
    model/                 共享 GORM 模型（BaseModel, TaskModel 等）
    contracts/             API 接口定义
    schedule/              调度语义 + Action 注册表 (once/daily/weekly/monthly/yearly/interval)
    scheduler/             任务调度引擎 (按 NextOccurrence 单跳重排)
    todopolicy/            上一条待办处理策略注册表 (keep/update_time/skip/allow_multiple)
    hook/                  Hook 主干框架 (注册表/Manager/Runner/日志接口)，内置实现位于 hook/webhook
    notification/          通知渠道插件框架 (Channel 接口 + 注册表)，内置实现位于 notification/email
    taskkind/              任务类型插件 (simple, inspection, chain)
    tasktemplate/          任务模板系统 (Provider 接口 + 内置 + HTTP 订阅)
    locationkind/          地点类型插件 (indoor)
    timeutil/              时间工具
    scopes/                权限范围
  internal/
    webui/                 嵌入前端 dist（Go embed）

cli/
  cmd/                     CLI 命令
  internal/client/         HTTP 客户端

frontend/
  src/
    views/                 页面组件
    components/tasks/      任务卡片 + 插件组件
    components/locations/  地点插件注册
    composables/           useTaskKinds / useLocationKinds / useToast
    stores/                Pinia (auth)
    i18n/                  中/英多语言
    router/                Vue Router
```

## 核心设计

### 插件系统

| 系统 | 后端包 | 前端 composable | 现有类型 |
|------|--------|-----------------|---------|
| 任务类型 | `pkg/taskkind/` | `useTaskKinds` | simple, inspection, chain |
| 任务模板 | `pkg/tasktemplate/` | — | builtin, http |
| 地点类型 | `pkg/locationkind/` | `useLocationKinds` | indoor |
| 调度类型 | `pkg/schedule/`（Action 注册表） | `components/schedule/registry.ts` | once, daily, weekly, monthly, yearly, interval |
| 上一条待办策略 | `pkg/todopolicy/` | 任务表单策略下拉 | keep, update_time, skip, allow_multiple |
| ICS 鉴权类型 | `internal/service/ics_auth_*.go` | `views/family/icsAuthRegistry.ts` | api_key, basic |
| Hook 实现 | `pkg/hook/<name>/`（内置经 `pkg/hook/builtin` 引入） | 任务表单「进阶配置」/ 家庭设置页 Webhook 编辑器 | webhook |
| 通知渠道 | `pkg/notification/<name>/`（内置经 `pkg/notification/builtin` 引入） | 个人中心通知渠道管理（按插件 Schema 动态渲染） | email |

新增类型只需实现接口并注册（`init()` 自动注册），无需修改任何现有代码。

### Hook 体系

Hook 是主干能力（`backend/pkg/hook`），与 `taskkind` 等插件解耦；插件实现代码中不出现任何 Hook 引用。

- **事件**：`task.created` / `task.updated` / `task.deleted` / `todo.created` / `todo.completed` / `todo.skipped` / `todo.interrupted`。
- **注册与排序**：实现 `hook.Handler`（`Name`、`Priority`、`Events`、`Runner`、`Handle`），`init()` 注册到 `hook.Registry`；按事件取列表，按 `Priority` 升序、`Name` 升序依次触发，主干不判断具体 Hook 名称。
- **Runner**：`sync` 同步内联；`async` 使用有界协程池 + 有界队列（默认 4 workers / 64 queue），队列满返回 `ErrQueueFull`。
- **多实例配置**：`webhooks` 表保存任务级与家庭级 Webhook；同一事件可配置多个实例，按提交顺序依次触发。`Manager.Fire` 支持同一 Handler 匹配多个配置实例，并按配置 `Label` 写入日志。
- **任务级 Webhook**：任务表单「进阶配置」中配置，作用于该任务及其子任务树；任务删除并触发 `task.deleted` 后清理。
- **家庭全局 Webhook**：家庭设置页配置，默认对家庭全部任务生效；支持黑名单 `excluded_task_ids` 排除已有任务（命中任务 ID 或 `RootTaskID` 时跳过，任务级 Webhook 不受影响）。
- **日志**：每次调度将 `event`、`hook`（Webhook 实例名称）、`runner`、`status`、`error`、`duration_ms` 写入 `hook_logs`（`internal/repository/hook_log_repo.go` 注入 `hook.LogStore`）。
- **内置实现**：`pkg/hook/webhook` 按 Webhook 配置的 URL/method/headers/timeout 发送事件 JSON。

### 通知渠道体系

通知模块通过业务事件与定时扫描接入任务/待办生命周期，同时保持渠道插件独立：

- **渠道插件**：`pkg/notification` 定义 `Channel` 接口（`Name`/`DisplayName`/`ConfigSchema`/`ValidateConfig`/`Send`）和 `Registry`；插件通过 `init()` 注册，重复/空名称注册 panic，列表按名称排序。
- **内置邮箱渠道**：`pkg/notification/email` 声明 SMTP 配置 Schema（`smtp_host`/`smtp_port`/`username`/`password`/`from`/`to`），校验配置并通过 `net/smtp` 发送 UTF-8 纯文本邮件；测试可注入 sender。
- **个人渠道与设置（v7/v10）**：`notification_channels` 为用户级渠道实例；`notification_settings` 只保存全局回退配置（总开关、默认渠道、默认免打扰）；`notification_event_settings` 按 `(user_id, event)` 保存每个事件的独立开关、渠道覆盖、可选免打扰覆盖与 `options` 自定义参数。个人中心仅提供渠道管理与全局默认设置，事件设置 UI 下沉到对应业务模块（待办页面的独立通知页签、任务页、家庭管理页、小组列表页）；任务表单与家庭设置页不提供通知配置。
- **事件目录与自定义参数**：`pkg/types/notification_event.go` 提供 8 个事件定义/Schema/默认值，支持 `todo_due_soon.lead_minutes`、`todo_overdue.repeat_interval_minutes/max_repeats`、`daily_digest.send_times/include_overdue/include_undated/max_items`；前端按目录动态渲染，后端校验并补默认值。
- **免打扰与渠道优先级**：`quiet_hours` 为 `{enabled,start,end,timezone}`；时区为空回退 UTC；窗口按 `[start,end)` 本地时间计算且支持跨午夜，命中时静默跳过投递。事件渠道非空时优先，否则回退全局渠道；事件免打扰覆盖为 `nil` 时继承全局。
- **独立发送**：`NotificationService.Send(ctx, userID, message)` 使用全局设置；`SendEvent` 解析全局+事件设置、校验事件开关并逐个渠道调用插件收集结果，失败不阻断其他渠道；`TestChannel` 直接按渠道配置发送测试消息。
- **暂缓能力**：v6 引入的通知策略/受众/摘要窗口已从代码移除，`notification_policies` 表由 v7 迁移删除，后续可基于个人级设置重新设计。

taskkind 各类型实现细节请参考：
- [simple](../../backend/pkg/taskkind/simple/README.md)
- [inspection](../../backend/pkg/taskkind/inspection/README.md)
- [chain](../../backend/pkg/taskkind/chain/README.md)

### 任务类型委托系统

任务类型间通过 `OwnerKind` 字段实现复合委托：

```
TaskModel.OwnerKind  →  记录"当前由哪个 handler 持有编排语义"
  - 用户直建：OwnerKind 为空，按 Task.Kind 分发
  - OwnerKind 为空或默认值时：按 Task.Kind 分发
  - OwnerKind 为非默认值时：优先分发到 OwnerKind 对应 handler

CompleteTodo 调度优先级：
  kind = ResolveDispatchKind(todo.Task.OwnerKind, todo.Task.Kind)
  taskManager.Get(kind).OnTodo()

复合 handler（如 chain）内部委托：
  chain.OnTodo → storage.LookupHandler(realKind).OnTodo()  // 真实逻辑
              → CreateTodo(nextStep)                        // 链推进
```

**约束**：主流程（`todo_service.go`、`task_service.go`）永远不引用插件内部类型名和 kind 值，只通过 `TaskStorage` 接口和 `OwnerKind` 字段名交互。

### 任务模板插件生命周期

```
Provider 接口
  ├─ Code() / Name() / Description()  ← 标识和展示信息
  ├─ Sync(ctx, storage)               ← 解析数据源 → Upsert 到 task_templates 表
  ├─ LastSyncAt() / SyncStatus()      ← 同步状态查询
  └─ TemplateStorage（注入给 Provider 的方法集合）
       ├─ UpsertTemplate(tmpl)        ← 写入/更新模板（按 provider_code + template_code 去重）
       ├─ DeleteTemplate(code)        ← 删除过时模板（系统级清理）
       ├─ FindByProvider(code)        ← 查询某 Provider 的所有模板
       ├─ ListSubscriptions(code)     ← 查询订阅源（HTTP Provider 获取 URL 列表）
       └─ DB()                        ← 返回 *gorm.DB
```

- **内置 Provider**：Go `embed.FS` 打包 YAML，启动时自动 Sync 到系统级模板
- **HTTP Provider**：从订阅 URL 拉取远程 YAML，支持系统和家庭两级订阅
- 主流程通过 `Provider` 接口调用，不做类型断言，Provider 完全可插拔

```
taskkind.Handler（接口，Kind 由插件扩展）
  ├─ Kind() string                     ← 返回类型标识
  ├─ SaveExtra(storage, task, extra)   ← 新建时持久化插件特有数据
  ├─ UpdateExtra(storage, task, extra) ← 更新时持久化（nil extra = 清空）
  ├─ DeleteExtra(storage, task)        ← 删除时清理插件数据
  ├─ OnTodo(storage, todo, extra)      ← 待办状态变更时触发（extra 来自请求）
  └─ GetExtra(storage, task)           ← 读取插件数据供前端展示

taskkind.TaskStorage（注入给 Handler 的方法集合）
  ├─ FindTaskByID(taskID)               ← 按 ID 查任务
  ├─ FindTaskByParentId(parentID)       ← 按 parent_id 查子任务
  ├─ CreateNoRootTask(task, extra)      ← 创建子任务并触发其 SaveExtra
  ├─ UpdateNoRootTask(task, extra)      ← 更新子任务并触发 UpdateExtra
  ├─ UpdateTaskFields(task)             ← 仅更新字段，不触发 Handler
  ├─ DeleteNonRootTask(id)              ← 递归删除子树，触发 DeleteExtra
  ├─ CreateTodo(taskID, displaySummary) ← 创建待办，返回 *TodoModel
  └─ DB() *gorm.DB                      ← 获取 DB 实例做自定义查询
```

- 主流程（`TaskService`）只处理 root 节点的行记录
- 插件通过 `TaskStorage` 调用主流程注入的方法，实现递归嵌套
- 主流程不引用插件内部的 model/结构体

### 统一错误处理

所有 API 非 2xx 响应遵循统一格式 `{ success, error: { code, summary, details? } }`。
前端通过 `ApiRequestError` 类 + `ErrorDisplay` 组件按 ErrorCode 区分展示（400 琥珀色 / 500 红色）。

### 插件注册模式

- **统一约定**：多策略/多类型场景禁止在主流程使用 `if type == ...` / `switch` 分发；一律注册到 `map`，主流程 `map.get(type)` 取 Action 后调用方法。
- **扩展目标**：新增任务类型 / 调度类型 / todo 策略等扩展时，只新增子模块并完成自注册，不修改业务主干；前端通过 `import.meta.glob` 自动发现插件模块，后端各插件通过 `init()` 注册（插件目录中的独立注册文件负责 import）。

| 扩展点 | 新增内容（只写子模块） | 自动发现/注册方式 |
|---|---|---|
| 任务类型（后端） | 新增 `pkg/taskkind/<kind>/` 包；在 `pkg/taskkind/builtin/<kind>.go` 新增一个 blank import 注册文件 | 服务只 import `pkg/taskkind/builtin` |
| 任务类型（前端） | 新增 `components/tasks/kinds/<kind>/plugin.ts`（默认导出注册函数）及组件 | `components/tasks/init.ts` 自动 glob `kinds/*/plugin.ts` |
| 调度类型（后端） | 新增 `pkg/schedule/<type>.go`，实现 `Action` 并在 `init()` 中 `Register` | 同包 `init()` 自动执行 |
| 调度类型（前端） | 新增 `components/schedule/types/<order>-<name>.ts`（含字段组件与 Action 方法） | `schedule/registry.ts` 自动 glob `types/*.ts` |
| todo 策略 | 新增 `pkg/todopolicy/builtin/<name>.go`，`init()` 中 `todopolicy.Register` | `/api/task-policies` 自动返回，前端自动展示 description |
| 地点类型（后端） | 新增 `pkg/locationkind/<kind>/` 包 + `pkg/locationkind/builtin/<kind>.go` | 服务只 import `pkg/locationkind/builtin` |
| 地点类型（前端） | 新增 `components/locations/kinds/<kind>/plugin.ts` | `components/locations/init.ts` 自动 glob |
| 模板 Provider | 新增 provider 包 + `pkg/tasktemplate/providers/<name>.go` | `task_template_service` 只 import `providers` |
| 模板参数类型（前端） | 新增 `components/taskTemplate/paramTypes/<order>-<name>.ts` | `paramRegistry.ts` 自动 glob |
| ICS 鉴权类型（后端） | 在 `internal/service/` 新增实现 `icsAuthStrategy` 的文件，`init()` 中注册 | 服务层 map 查找 |
| ICS 鉴权类型（前端） | 新增 `views/family/icsAuthTypes/<order>-<name>.ts` | `icsAuthRegistry.ts` 自动 glob |
| CLI 任务类型 UI | 在 `cli/cmd/` 新增 `task_kind_<kind>.go`，`init()` 注册 `taskui` | 同包 `init()` 自动执行 |
| Hook 实现 | 新增 `pkg/hook/<name>/` 实现 `hook.Handler` 并在 `pkg/hook/builtin/<name>.go` blank import | 服务层只 import `pkg/hook/builtin` |
| 通知渠道（后端） | 新增 `pkg/notification/<name>/` 实现 `notification.Channel` 并在 `pkg/notification/builtin/<name>.go` blank import | 服务层只 import `pkg/notification/builtin`，按注册表解析插件 |

- **taskkind**：`TaskManager` struct 管理 Handler 注册表；`TaskStorage` 注入复合 handler 的委托能力。
- **tasktemplate**：`Provider` 注册表 + 可选能力接口（如 `FamilyRefreshPolicy`），服务层不按具体 Provider 类型分支。
- **HTTP 错误与校验消息**：`handlers.go` 中 `appErrorActions` / `validationMessageActions` 按 kind/tag 查找 Action。
- **GORM 迁移注册**：插件通过 `model.RegisterModel()` 在 `init()` 中注册模型，`AutoMigrate` 动态发现，无需手动维护模型列表。

### 认证

- JWT access_token (15min) + refresh_token (7d, httpOnly cookie)
- API Key 用于 CLI / 外部调用
- 401 → 自动 refresh → 重试
- Scope 鉴权中间件

### 家庭系统

- 角色：owner / admin / member
- 加入需审核
- 小组 (FamilyGroup) 用于任务分配

### 地点系统

- Location 是一级实体（属于 Family），可选关联 FloorPlan
- 户型图用于可视化，非必须
- 被任务引用时不允许删除

### 任务系统

- 调度类型：once / daily / weekly / monthly / yearly / interval
- 上一条待办处理策略：keep / update_time / skip / allow_multiple（`previous_todo_strategy`）
- 请求体统一为 `{ task, extra }` 格式
- 巡检任务：检查项 → 分支 → 异常时自动创建跟进子任务
- display_summary 字段：列表视图无需额外查询

### 图片存储

- 统一 images 表管理，业务表存 image_id
- 默认本地存储，可扩展 S3/OSS

### 任务模板系统

- **架构**: `pkg/tasktemplate/` — 插件式 Provider 接口，内置 + HTTP 两种实现
- **Provider 注册表**: `init()` 自注册，主流程通过接口调用，不做任何 Provider 特化
- **内置 Provider**: Go `embed.FS` 打包 YAML 模板文件，启动时自动同步到数据库
- **HTTP Provider**: 通过订阅 URL 拉取远程 YAML 模板，支持系统级和家庭级订阅
- **双级别**: 系统模板（admin 管理，所有家庭可见）+ 家庭模板（owner 管理，仅本家庭可见）
- **数据流**: Provider.Sync() → 解析 YAML → Upsert 到 `task_templates` 表 → 前端通过 API 查询
- **模板渲染**: Go `text/template` 填充参数，生成 `task_defaults` + `extra_schema` 用于预填任务表单

### 时区与时间处理

**核心原则：调度时间是墙上时间 + 任务显式 IANA 时区；时间点是 UTC 瞬时。**

#### 数据模型

- `families.timezone`：家庭默认时区（IANA，如 `Asia/Shanghai`），仅用于新建任务默认值、家庭设置默认视图与日历默认视图；修改不影响已有任务。
- `tasks.timezone`：每个任务的具体 IANA 时区（不接受 `Local` 等宿主依赖值）。
- `tasks.schedule_data`：`time`/`date`/`days`/`month`/`day`/`start_date` 均为 `tasks.timezone` 下的墙上时间，从不按 UTC 解释。
- `tasks.scheduled_at`：`once` 任务的权威 UTC 瞬时；由服务端由墙上时间 + 时区推导（夏令时跳变点的不存在本地时间拒绝创建）。
- 其余瞬时字段（`created_at`、`completed_at`、`due_start`、`due_date`、`joined_at` 等）仍为 UTC RFC3339 `Z`，客户端按显示时区格式化。
- 服务端进程时区无关：调度器固定 `time.UTC` 并嵌入 `time/tzdata`。

#### 后端

- `pkg/schedule`：调度语义唯一来源——`ParseData/Validate/Normalize/NextOccurrence/OccurrencesBetween/DayBounds`；处理夏令时不存在时间（循环任务顺延至首个有效时间，`once` 拒绝）、模糊时间取最早、月末/闰年跳过等规则。
- `pkg/timeutil`：`Now()` 始终 UTC；`ValidateTimezone` 拒绝空值/`Local`/非法 IANA。
- `pkg/scheduler`：基于 `schedule.NextOccurrence` 的统一一次性重排（每次只挂下一跳，重复任务触发后重排；`once` 触发后移除）；任务携带 `Timezone` 与 `ScheduledAt`。
- `task_service`：创建/更新按任务时区校验并规范化 `schedule_data`；待办 `due_start` 锚定触发瞬时（而非当前时间）；手动触发按任务时区当日边界查重。
- 日历按 `X-Timezone`（或家庭默认）视图时区分桶；ICS 用任务 `TZID` + 墙上时间 RRULE。
- 迁移 v2 自动把旧版 UTC `schedule_data` 回填为任务时区墙上时间并建立 `schema_migrations` + 迁移前备份。

#### Web 前端

- `composables/timezone.ts` 只保留时区校验/设备时区解析/墙上时间↔UTC 瞬时换算（用于预览）与展示格式化；API 边界不再做 `schedule_data` 的 UTC 互转。
- API 客户端每次请求自动携带 `X-Timezone`（设备 IANA 时区）。
- 任务表单提供时区来源选择：家庭默认 / 当前设备 / 自定义 IANA；保存时总是落具体 IANA 时区到任务。
- 日历直接展示后端按视图时区换算好的日期与时间。

#### CLI + SDK

- `sdk/timezone.go`：只保留时区配置、IANA 名称解析（避免 `Local`）、`FormatTime` 展示格式化；不再转换 `schedule_data`。
- SDK HTTP 客户端自动发送 `X-Timezone`；`CreateTask` 在 `task.timezone` 为空时填入已解析时区，`UpdateTask` 仅在调度字段变化时填入，避免仅改名覆盖任务时区；`CreateTaskFromTemplate` 写入墙上时间与具体时区。
- CLI 全局 `--tz`（如 `na task create --tz Asia/Tokyo`），默认从 `TZ` 环境变量/`/etc/localtime`/`/etc/timezone` 解析具体 IANA 时区（兜底 `UTC`）。

> **用户视角**：在 Web UI、CLI 或模板中输入的调度时间均按任务时区（默认家庭时区/设备时区）解释，不会被宿主或服务器时区暗中偏移。

### 请求作用域、错误与依赖注入

- `internal/requestctx`：类型化 `Scope{UserID, FamilyID, RequestTimezone}`；handler/middleware 统一注入，服务层通过 `requestctx.UserID/FamilyID/RequestTimezone` 读取，禁止裸字符串 context key。
- `internal/apperr`：业务错误按 `KindNotFound/Forbidden/Conflict/Validation/BadRequest/Unauthorized/Internal` 分类，handler 优先用 `errors.As` 映射 HTTP 状态，旧字符串匹配仅作兼容兜底。
- 服务依赖注入：`service.TaskScheduler` 与 `service.Clock` 接口抽象调度器与时钟，`TaskService`/`TodoService` 通过 `taskOrchestrator` 注入；调度注册与待办生成抽取到 `task_dispatch.go`，测试使用 fake 实现。
- `pkg/timeutil` 缓存有效的 IANA `*time.Location`；迁移 v2 使用显式固定 checksum。
- SDK `HTTPClient` 配置字段通过 `RWMutex` 快照读取，允许并发调用 `SetToken/SetFamilyID/SetTimezone` 与请求。
- 前端 API 客户端统一走单条 `request()` 管线（主动刷新、401 重试、错误映射），`getRaw/postRaw/...` 仅作为兼容别名。

### 错误处理体系

- 前端统一使用 `useErrorHandler()` + `<ErrorDisplay>` 组件
- ErrorDisplay 支持三种展示模式：`toast`（居中自动消失）、`dialog`（模态弹窗）、`inline`（内联警告框）
- 展示模式通过插件式注册表 `displayModes` 按错误码映射，可通过 `registerDisplayMode()` 扩展
- 颜色按 severity 分级：`info`（蓝）、`warning`（琥珀）、`error`（红）、`success`（绿）
