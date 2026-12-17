# Hook 体系实现 TODO

## 约束

- Hook 是主干能力，位于主干包和服务层，不依赖任何 `taskkind` 插件实现。
- `taskkind` 插件代码中禁止出现任何 hook 相关引用。
- Hook 插件遵循开闭原则：注册名称、优先级、事件类型列表；按事件类型取列表并按优先级排序依次触发，主干不写具体 hook 名称判断。
- Hook 执行需要 Runner 抽象，内置 `sync` / `async` 两种 Runner；`async` Runner 使用有界协程池和任务队列。
- Hook 每次执行需要记录日志到数据库（成功/失败、事件、hook、runner、耗时、错误）。

## 任务生命周期与埋点

| 生命周期节点 | 触发位置 | Hook 事件 |
|---|---|---|
| 创建任务 | `TaskService.Create` 事务提交后 | `task.created` |
| 更新任务/启停任务 | `TaskService.Update` / `SetEnabled` 后 | `task.updated` |
| 删除任务 | `TaskService.Delete` 删除后（使用删除前快照） | `task.deleted` |
| 生成待办（调度器/手动触发） | `taskDispatch.createTodoAt` 事务提交后 | `todo.created` |
| 生成待办（chain/inspection 子任务） | `_taskStorage.CreateTodo` 事务提交后 | `todo.created` |
| 完成/跳过/中断待办 | `TodoService.CompleteTodo` 完成流程后 | `todo.completed` / `todo.skipped` / `todo.interrupted` |

事件 payload 包含事件名、触发时间、任务快照、待办快照（适用时）。

## TODO

- [x] 设计并实现 `backend/pkg/hook`：事件类型、Hook 接口、注册表（按事件索引 + 优先级排序）、Manager。
- [x] 实现 Runner 抽象：`sync` Runner 与有界协程池 `async` Runner（workers + queue）。
- [x] （已被 v2 取代）初版任务级 hook 配置与 `tasks.hooks` JSON 字段（Webhook 未上线，v2 已移除并改为 `webhooks` 表）。
- [x] 增加 Hook 日志模型 `hook_logs`、仓储写入和 `hook.LogStore` 注入。
- [x] 实现内置 `webhook` Hook 实现，支持 headers/timeout；v2 起配置来源改为 `webhooks` 表。
- [x] 在服务层接入 Hook Manager，完成任务/待办生命周期埋点；不改 taskkind 插件代码。
- [x] 增加 Hook 注册/优先级/事件匹配、sync/async runner、webhook、日志、生命周期集成测试。
- [x] 更新 roadmap/架构文档并运行后端测试。

---

# 多 Webhook 与家庭级全局配置设计（v2）

> 最新约束：Webhook 尚未正式上线，**无历史数据需要迁移/兼容**。不再保留 `tasks.hooks` JSON 存储、旧配置迁移或通用 Hook 的任务 JSON 配置路径；所有 Webhook 统一以数据库 `webhooks` 表为唯一来源。

## 目标

- Webhook 支持多个实例（包括同一事件配置多个），统一存入数据库 `webhooks` 表。
- 任务级 Webhook：在任务表单「进阶配置」中配置，作用于该任务（含其子任务树）。
- 家庭级 Webhook：在家庭设置中配置，默认作用于家庭全部任务；通过**黑名单**排除指定已有任务。

## 数据模型（直接调整 v4 迁移）

表 `webhooks`（`model.WebhookModel`）：

| 字段 | 说明 |
|---|---|
| `id` / `family_id` | 主键 / 家庭隔离 |
| `task_id` | NULL = 家庭全局；非 NULL = 任务级（任务 ID） |
| `name` | 展示名称（用于日志区分实例，空则默认 `webhook`） |
| `enabled` | 是否启用 |
| `url` / `method` | 回调地址与 HTTP 方法（默认 POST） |
| `headers` | JSON 对象，请求头 |
| `timeout_seconds` | 超时秒数（默认 10，范围 1..300） |
| `events` | JSON 数组；空数组 = 该 Hook 支持的全部事件 |
| `excluded_task_ids` | JSON 数组；仅家庭全局使用，黑名单任务 ID |
| `sort_order` | 列表顺序（整体替换时按提交顺序写入） |

索引：`family_id`、`task_id`。

迁移处理：因 Webhook 未上线、无历史数据，直接把 v4 迁移调整为创建 `webhooks` 与 `hook_logs` 表，并移除 `tasks.hooks` 字段及相关代码；不做旧数据搬迁/兼容。

## 触发与解析规则

- 解析顺序：**任务级 DB Webhook → 家庭全局 DB Webhook（过滤黑名单后）**。
- Manager 支持同一 Handler 匹配多个配置实例（含同一事件多个实例），逐项按序执行；Handler 之间仍按 `Priority` 升序、`Name` 升序，同一 Handler 内按配置列表顺序。
- 家庭全局黑名单命中规则：事件任务 ID 或任务 `RootTaskID` 命中 `excluded_task_ids` 时跳过该家庭 Webhook；任务级 Webhook 不受家庭黑名单影响。
- 任务级 Webhook 对子任务事件生效：解析时按事件任务 ID 及 `RootTaskID` 匹配任务级配置。
- 每次执行均写入 `hook_logs`，`hook_name` 优先使用配置实例 `label`/`name`，否则使用 Handler 名称。
- 任务删除完成并触发 `task.deleted` 后清理该任务级 Webhook 记录；家庭全局黑名单中的失效任务 ID 不阻断触发。

## API

- `GET /api/family-webhooks`：列出当前家庭全局 Webhook（所有家庭成员可读）。
- `PUT /api/family-webhooks`：整体替换当前家庭全局 Webhook 列表（owner/admin 可写）。
  - 请求：`{ webhooks: WebhookInput[] }`；返回完整 `Webhook[]`。
- `GET /api/tasks/:task_id/webhooks`：列出任务级 Webhook。
- `PUT /api/tasks/:task_id/webhooks`：整体替换任务级 Webhook 列表（可访问该任务的家庭成员可写）。
  - 请求：`{ webhooks: WebhookInput[] }`；返回完整 `Webhook[]`。
- 校验：URL 必须为 http/https；事件必须为已知事件或 `*`；方法限定常用 HTTP 方法；超时 1..300；黑名单任务必须属于当前家庭；任务级请求不允许携带 `excluded_task_ids`。

## 界面

- 任务表单「进阶配置」（折叠区）内嵌 `WebhookListEditor`：可添加多个 Webhook，配置名称、URL、方法、超时、请求头 JSON、事件复选框。
- 家庭设置页增加「家庭全局 Webhook」卡片：复用编辑器，额外显示已有任务多选黑名单；加载任务列表用于排除；保存时整体替换。
- 中英文 i18n 文案成对新增；保留现有任务表单测试 ID 不被遮挡/破坏。

## 测试用例（先写）

### 后端

- `pkg/hook`：同一 Handler、同一事件配置多个实例时全部触发且各自记日志。
- `internal/repository`：`webhooks` 表替换/列出/启用过滤/任务与家庭隔离；迁移 v4（v1-v4 全部应用，重复运行幂等，含 webhooks/hook_logs）。
- `internal/service`：
  - 家庭全局多个 Webhook（同事件）保存与读取；默认值/校验（非法 URL、未知事件、越界超时、跨家庭黑名单任务、任务级携带黑名单）。
  - 任务级多个 Webhook 保存、清空、任务归属校验、任务删除清理。
  - 运行时解析：任务级优先于家庭全局；家庭黑名单排除指定任务；根任务黑名单排除子任务；任务级不受家庭黑名单影响；同事件多实例全部产出配置。
  - 生命周期集成：触发 `todo.created` 时家庭全局 + 任务级 Webhook 均被调度并按配置执行（使用测试 Handler 捕获）。
- `internal/handler`：新增路由注册；权限/参数错误映射。

### 前端

- `composables/__tests__/useWebhookForm.test.ts`：API 对象 ↔ 表单对象转换、默认值、请求头 JSON 解析、非法输入校验。
- 组件/页面：任务表单进阶配置可添加多个 Webhook 并提交 `PUT /tasks/:id/webhooks`；家庭设置页可保存全局 Webhook 与黑名单；中英文词条完整性测试通过。
- E2E（可选/有环境时执行）：任务进阶配置保存 webhook 到 DB；家庭全局 webhook 黑名单排除已有任务。

## 实现 TODO（v2）

- [x] 移除 `tasks.hooks` 字段、任务 API Hooks 与兼容解析；`types.HookConfig` 仅作为运行时调度配置。
- [x] 扩展 `hook.Manager`：支持同 Handler 多配置实例并按序执行/记日志。
- [x] 新增 `WebhookModel`、`types.Webhook`/`WebhookInput`、仓储与 v4 迁移（含 webhooks/hook_logs）。
- [x] 新增 `WebhookService`（家庭/任务整体替换、权限与校验）及 HTTP Handler/路由。
- [x] 实现运行时 Webhook 解析（任务级/家庭全局/黑名单/根任务继承）并接入生命周期埋点。
- [x] 任务级 Webhook 随任务删除清理。
- [x] 新增任务「进阶配置」Webhook 列表编辑组件并接入任务表单。
- [x] 家庭设置页新增家庭全局 Webhook 配置（含任务黑名单选择）。
- [x] 补充测试并运行后端全量测试、前端 vitest/build，更新文档。

---

# 通知模块设计 TODO（独立模块，暂不接入任务体系）

> 范围：先完成通知模块本身的设计与开发（渠道插件框架、渠道配置入库、全局/任务级通知设置、发送能力与 API）；**暂不接入任务/待办事件生命周期，也不修改任务体系触发逻辑**。

## 约束与目标

- 渠道是插件：公共包 `backend/pkg/notification` 定义 `Channel` 接口与注册表；新增渠道只需新增插件包并在 `backend/pkg/notification/builtin/` blank import 注册，主干服务不按具体渠道类型写 `if/switch`（开闭原则）。
- 渠道插件自行声明配置 Schema 与校验逻辑（例如邮箱插件的 `smtp_host` / `smtp_port` / `username` / `password` / `from` / `to` 等字段），核心服务只调用接口，不硬编码邮箱字段。
- 家庭管理员（owner/admin）设置渠道实例配置，配置持久化到数据库 `notification_channels` 表（同一家庭可配置多个渠道实例）。
- 通知设置支持全局（家庭默认）与单独任务级，持久化到 `notification_settings` 表；任务级存在时覆盖全局，否则回退全局。
- 通知模块提供独立发送能力（解析有效设置 → 找到渠道实例 → 调用对应渠道插件），供后续任务体系接入；本次不修改任务/待办服务。
- 数据模型：新增 v5 迁移 `notification_channels_and_settings`，无历史数据兼容负担。

## 数据模型（迁移 v5）

表 `notification_channels`（`model.NotificationChannelModel`）：

| 字段 | 说明 |
|---|---|
| `id` / `family_id` | 主键 / 家庭隔离 |
| `name` | 渠道实例名称（展示与日志区分，空则默认插件显示名） |
| `channel` | 渠道插件标识（如 `email`） |
| `enabled` | 是否启用 |
| `config` | JSON 对象，字段由对应渠道插件 Schema 定义并经插件校验 |
| `sort_order` | 列表顺序 |

表 `notification_settings`（`model.NotificationSettingModel`）：

| 字段 | 说明 |
|---|---|
| `id` / `family_id` | 主键 / 家庭隔离 |
| `task_id` | NULL = 家庭全局默认；非 NULL = 任务级覆盖 |
| `enabled` | 是否启用通知 |
| `channel_ids` | JSON 字符串数组，引用的 `notification_channels.id` 列表 |

## 渠道插件接口（`backend/pkg/notification`）

- `ConfigField`：配置字段元数据（key/label/type/required/default/placeholder/description/options），供 API 与后续前端动态渲染。
- `ChannelDescriptor`：插件标识、显示名、描述、配置 Schema。
- `Channel` 接口：`Name()`、`DisplayName()`、`Description()`、`ConfigSchema()`、`ValidateConfig(config)`、`Send(ctx, Message, config)`。
- `Registry`：`Register` / `Get` / `All` / `Descriptors`，按名称排序；重复/空名称注册 panic。
- 内置邮箱渠道 `backend/pkg/notification/email`：校验 SMTP 配置；使用 `net/smtp` 发送 UTF-8 纯文本邮件；测试通过可注入 sender 验证。

## API（家庭上下文 `X-Family-Id`）

- `GET /api/notification-channel-plugins`：列出已注册渠道插件及配置 Schema（成员可读）。
- `GET /api/notification-channels`：列出家庭渠道实例（owner/admin）。
- `POST /api/notification-channels`：创建渠道实例（owner/admin，校验插件存在与插件配置）。
- `PUT /api/notification-channels/:channel_id`：更新渠道实例（owner/admin，家庭校验）。
- `DELETE /api/notification-channels/:channel_id`：删除渠道实例（owner/admin，家庭校验）。
- `POST /api/notification-channels/:channel_id/test`：发送测试通知（owner/admin，可传 title/content）。
- `GET /api/notification-settings`：获取家庭全局通知设置（无记录返回 disabled 默认值）。
- `PUT /api/notification-settings`：保存家庭全局设置（owner/admin，校验渠道 ID 属于当前家庭）。
- `GET /api/tasks/:task_id/notification-settings`：获取任务级通知设置。
- `PUT /api/tasks/:task_id/notification-settings`：保存任务级通知设置（任务归属当前家庭，校验渠道归属）。

## 服务行为

- `NotificationService`：
  - 渠道插件描述列表直接从注册表读取，不写死渠道类型。
  - 渠道实例 CRUD：插件校验 `ValidateConfig`；跨家庭资源 NotFound；写操作检查 owner/admin。
  - 通知设置：全局写 owner/admin；任务级需验证任务归属；`channel_ids` 去重并校验属于当前家庭。
  - `ResolveEffectiveSetting(familyID, taskID)`：任务级存在则使用任务级（即使 disabled 也覆盖全局）；否则回退全局；均不存在返回 nil。
  - `Send(ctx, familyID, taskID, message)`：按有效设置逐个渠道发送，收集每个渠道结果；失败渠道返回错误但不阻断其他渠道。
  - `TestChannel`：按渠道配置直接通过对应插件发送测试消息。
- 邮箱插件配置校验规则：host 非空；port 1..65535；from 为合法邮箱；to 逗号/分号/空白分隔且至少一个合法邮箱；username/password 需成对提供或都为空。

## 测试用例（先写）

### 后端

- `pkg/notification`：注册/获取/描述列表排序；重复注册 panic；插件 Schema 元数据保留。
- `pkg/notification/email`：Schema 字段；合法/非法配置校验（host/port/from/to/凭据）；注入 sender 验证收件人、From、Subject/Content 编码及发送错误。
- `internal/repository`：渠道 CRUD/家庭隔离；全局与任务级设置 upsert 覆盖、读取；迁移 v5 创建两张表且重复运行幂等。
- `internal/service`：
  - 渠道 CRUD 权限（owner/admin 可写，member forbidden）、插件不存在/配置非法、跨家庭访问拒绝、配置成功回读。
  - 全局/任务通知设置保存、默认值、渠道 ID 去重与归属校验。
  - `ResolveEffectiveSetting` 任务级优先/禁用覆盖/回退全局/空。
  - `Send` 使用有效设置并调用 fake 渠道插件；多渠道路由；禁用渠道/插件失败返回结果与错误。
  - 内置邮箱插件已注册。
- `internal/handler`：新增路由注册；插件列表/渠道/设置接口状态与错误映射；非法 UUID 400、无权限 403。

### 前端（渠道配置已实现，通知设置预留）

- [x] 家庭设置页按 `GET /api/notification-channel-plugins` 的 Schema 动态渲染渠道配置表单；支持渠道实例列表、新增/编辑/删除/发送测试；密码字段不进入列表摘要。
- [ ] 后续在家庭设置页配置全局/任务级通知设置（绑定已配置渠道）。

## 实现 TODO

- [x] 设计并实现 `pkg/notification` 渠道接口、Schema、注册表与内置注册目录。
- [x] 实现内置 `email` 渠道插件（Schema/校验/SMTP 发送）。
- [x] 新增 `NotificationChannelModel` / `NotificationSettingModel` 及 v5 迁移、仓储。
- [x] 新增 `types` 通知 DTO/输入与模型转换。
- [x] 实现 `NotificationService`（渠道 CRUD、全局/任务级设置、有效设置解析、Send/TestChannel）。
- [x] 新增 `NotificationContract`、HTTP Handler、路由与 app/services 接入。
- [x] 编写后端测试（插件/邮箱/仓储/服务/Handler）并更新迁移测试期望。
- [x] 更新数据库/架构/特性/路线图文档并运行后端全量测试与 vet。
- [x] 完成渠道配置前端：类型定义、表单 composable、动态 Schema 弹窗、家庭设置页渠道管理卡片、中英文文案与单测。
