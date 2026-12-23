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

# 通知模块设计 TODO（v1，历史记录）

> **状态：已被 v3 个人级设计取代**（渠道与设置改为用户级，移除任务/家庭通知配置入口）；v5 家庭表由 v7 迁移重建为个人级表，v6 策略/受众暂缓并从代码移除。以下保留为设计历史。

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

---

# 通知策略与受众设计（v2，暂缓/已移除）

> **状态：暂缓**。当前代码已移除 `notification_policies` 模型/仓储/服务/路由/契约与测试；迁移 v6 仅保留历史表结构以维持版本连续性，v7 会删除该表。以下保留为后续策略/受众设计参考。

> 目标：补齐通知的“策略层”和“受众层”，让通知模块只负责投递，业务调用方决定何时触发和消息内容。

## 设计边界

- 渠道层：`NotificationChannel` 负责“怎么发”（SMTP 账号、收件人默认配置等）。
- 策略层：`NotificationPolicy` 负责“什么事件、是否启用、用哪些渠道、什么条件、发给谁”。
- 业务层：任务/待办/看门狗决定何时调用，并构造 `notification.Message` 的标题正文。
- 解析优先级：任务级策略 > 小组级策略 > 家庭默认策略；更具体层级的策略存在时覆盖上层（即使 `enabled=false` 也会静默覆盖）。
- 通知渠道配置和旧 `notification_settings` 保持兼容；策略不存在时可回退旧设置发送。

## 数据模型（迁移 v6）

表 `notification_policies`（`model.NotificationPolicyModel`）：

| 字段 | 说明 |
|---|---|
| `id` / `family_id` | 主键 / 家庭隔离 |
| `scope_type` / `scope_id` | `family` / `group` / `task` 作用域；family 的 `scope_id` 为空 |
| `event` | 通知事件：`todo.created`、`todo.completed`、`todo.skipped`、`todo.interrupted`、`todo.due_soon`、`todo.overdue`、`digest` |
| `enabled` | 是否启用该策略 |
| `channel_ids` | JSON 字符串数组，引用的 `notification_channels.id` |
| `audience` | JSON：`{type, user_ids}`，支持 `family` / `group` / `creator` / `assignee` / `users` |
| `lookahead_hours` | 摘要或临期策略的提前窗口（1–168，默认 24） |
| `include_overdue` | 摘要是否包含逾期待办 |
| `send_times` | JSON 数组，`HH:MM`，摘要发送时间（仅 `digest` 允许且至少一条） |
| `quiet_hours` | JSON：`{enabled, start, end, timezone}`，免打扰时段；`timezone` 为空时回退家庭时区 |
| `sort_order` | 列表顺序 |

唯一约束：`(family_id, scope_type, scope_id, event)`；同一作用域同一事件只保留一条策略，PUT 为 upsert。

## 受众语义

- `family`：家庭全部 active 成员
- `group`：事件关联任务/小组的 active 成员
- `creator`：任务创建者
- `assignee`：待办负责人；无负责人时回退任务创建者
- `users`：显式用户列表，保存时校验均为当前家庭 active 成员

解析后将用户转为 `notification.Recipient`（含 user_id/display_name/email/phone），在 `Message.Recipients` 中传给渠道插件；解析阶段始终与家庭 active 成员取交集，失效/非本家庭用户被过滤；解析结果为空时不投递（不回退渠道默认收件人）。渠道收到 `Message.Recipients` 后优先使用受众地址（邮箱渠道取非空 `email` 去重校验），未提供受众时沿用渠道配置默认收件人。

## 免打扰与摘要窗口

- 免打扰为策略级 `quiet_hours`：在 `[start, end)` 本地时间窗口内静默跳过投递（返回空结果、不报错），支持跨午夜（如 `22:00-08:00`）。
- 时区优先级：`quiet_hours.timezone` → 家庭 `families.timezone` → `UTC`；保存时校验时区与 `HH:MM` 格式，`enabled=true` 时起止时间必填且不能相同。
- 摘要策略（`digest`）必须配置至少一个合法 `send_times`（`HH:MM`，去重排序）；非摘要策略不允许配置 `send_times`。
- 当前按策略统一静默；按用户粒度的免打扰（每个收件人独立静默/过滤）留作后续扩展。

## 策略解析与发送

- `NotificationService.ListPolicies` / `PutPolicy` / `DeletePolicy`：策略 CRUD；family/group 写操作要求 owner/admin，task 作用域沿用任务通知设置权限。
- `ResolveEffectivePolicy(familyID, taskID, subgroupID, event)`：按 `task > group > family` 查找；返回命中的策略（包括 disabled）；无策略返回 nil。
- `SendForEvent(ctx, event, target, message)`：有策略时按策略渠道和解析后的受众投递；策略 disabled 或处于免打扰时段则静默不发送；无策略时回退旧 `Send(familyID, taskID, message)`。
- 保留现有 `Send` / `TestChannel` 行为不变。

## API

- `GET /api/notification-policies`：列出当前家庭策略（成员可读）
- `PUT /api/notification-policies`：按作用域和事件 upsert 策略
- `DELETE /api/notification-policies/:policy_id`：删除策略

## 测试用例（先写）

### 后端

- `internal/repository`：策略 upsert/列表/删除、家庭隔离、唯一作用域事件覆盖；迁移 v6 创建 `notification_policies`（含 `quiet_hours`）且重复运行幂等。
- `internal/service`：
  - 策略校验：事件、作用域归属（group/task 必须属于当前家庭）、渠道归属、受众 `users` 校验、digest 窗口与发送时间、免打扰时间/时区校验。
  - 策略权限：member 不能写家庭/小组策略；task 作用域按任务通知设置权限；跨家庭不可见。
  - 解析优先级：task > group > family；任务级 disabled 覆盖上层；无策略返回 nil。
  - 受众解析：family/group/creator/assignee（无 assignee 回退 creator）/users，过滤失效用户并生成 Recipient；空受众不投递。
  - `SendForEvent`：策略渠道 + 受众投递到 fake 插件；disabled 静默；无策略回退旧设置；渠道失败不阻断其他渠道。
  - 免打扰：跨午夜/白天窗口边界、时区覆盖（家庭时区/策略时区）、关闭免打扰、非法持久化时区报错。
- `internal/handler`：策略路由注册、契约调用、非法参数与错误码映射。
- `pkg/notification/email`：受众 `Recipients` 覆盖 `to`、去重与空/非法邮箱处理。

## 实现 TODO（先写测试）

- [x] 设计并实现 `NotificationPolicyModel` 与 v6 迁移、仓储。
- [x] 新增策略/受众 DTO、事件与受众常量、模型转换。
- [x] 实现策略 CRUD、校验、优先级解析、受众解析与 `SendForEvent`。
- [x] 扩展 `NotificationContract`、HTTP Handler、路由与 Scope 映射。
- [x] `notification.Message` 增加 `Recipients`，邮箱插件支持受众覆盖收件人。
- [x] 补充后端测试并更新迁移版本相关测试，运行后端全量测试与构建。
- [x] 更新架构/API/feature 文档。

---

# 通知模块设计（v3，个人级事件独立设置，v10 当前实现）

## 范围与约束

- 渠道与通知设置均为**个人（用户）级**；个人中心 `/profile` 仅提供渠道管理与全局默认设置（总开关、默认渠道、默认免打扰）；事件独立配置 UI 下沉到对应业务模块，通过各模块页顶部的"通知配置"按钮打开弹窗：首页（`todo_due_soon`/`todo_overdue`/`daily_digest`）、任务页（`chain_next_todo`）、家庭管理页（家庭加入/结果）、小组列表页（小组加入/结果）。
- 移除任务级通知设置入口（任务表单）与家庭级通知配置入口（家庭设置页通知 Tab）；家庭设置仅保留家庭 Webhook。
- v10 将事件配置从全局 `notification_settings` 拆到 `notification_event_settings`：每个事件独立开关、渠道覆盖、可选免打扰覆盖（继承/覆盖/可关闭）与自定义 `options`；全局设置仅作为总开关和默认渠道/免打扰回退。
- 渠道仍为插件化能力：公共包 `backend/pkg/notification` 定义 `Channel` 与注册表；新增渠道只需实现插件并在 `pkg/notification/builtin/` 空白导入，核心服务不硬编码渠道类型。

## 数据模型（迁移 v7）

- `notification_channels`：`user_id`、`name`、`channel`、`enabled`、`config`、`sort_order`；索引 `user_id`、`channel`。
- `notification_settings`（v10 精简）：`user_id`（唯一）、`enabled`（总开关）、`channel_ids`（默认渠道 JSON）、`quiet_hours`（默认免打扰 JSON `{enabled,start,end,timezone}`）。
- `notification_event_settings`（迁移 v10）：`user_id`、`event`（唯一组合）、`enabled`（事件开关）、`channel_ids`（非空覆盖默认渠道，空回退全局）、`quiet_hours`（空继承全局；非空可独立启用/关闭）、`options`（事件参数 JSON）。
- 事件 `options`：`todo_due_soon.lead_minutes`（默认 1440，1..10080）；`todo_overdue.repeat_interval_minutes`（默认 0，0..10080）+ `max_repeats`（默认 3，0..100）；`daily_digest.send_times`（默认 `09:00`，多时间规范化去重排序）、`include_overdue`（默认 true）、`include_undated`（默认 true）、`max_items`（默认 10，1..100）。其余 5 个业务事件暂无专属参数但仍独立开关/渠道/免打扰。
- `notification_deliveries`（迁移 v8）：`user_id`、`kind`、`dedupe_key`（唯一）、`delivered_at`，用于定时通知幂等去重。
- v7 迁移删除旧表并重建个人级表；v10 将 v9 全局 `events`/`reminder_lead_minutes`/`digest_time` 迁入事件表并删除旧列。
- `quiet_hours`：`enabled=true` 时 `start`/`end` 必填且必须不同；`timezone` 为空回退 UTC；窗口按本地时间半开区间 `[start,end)`，支持跨午夜（如 `22:00-08:00`）。

## API（均需登录，无家庭上下文）

- `GET /api/notification-channel-plugins`：列出渠道插件及配置 Schema。
- `GET /api/users/me/notification-channels` / `POST /api/users/me/notification-channels`：列出/创建当前用户渠道实例。
- `PUT /api/users/me/notification-channels/:channel_id` / `DELETE /api/users/me/notification-channels/:channel_id`：更新/删除当前用户渠道实例。
- `POST /api/users/me/notification-channels/:channel_id/test`：发送测试通知。
- `GET /api/users/me/notification-settings` / `PUT /api/users/me/notification-settings`：读取/保存全局回退设置（总开关/默认渠道/默认免打扰；无记录返回 disabled 默认值）。
- `GET /api/users/me/notification-event-settings`：读取事件定义（Schema/默认值）与当前用户各事件设置（未保存事件返回默认值）。
- `PUT /api/users/me/notification-event-settings`：整体保存事件独立设置列表；校验事件已知且不重复、渠道归属、免打扰与 options，缺省 options 补默认值。

## 服务行为

- 渠道 CRUD 按当前用户隔离，跨用户资源返回 NotFound；插件不存在/配置不合法返回校验错误；空名称默认使用插件显示名。
- 设置保存校验渠道 ID 归属当前用户并去重；`GetSetting` 无记录返回默认值；`PutSetting` 为按用户 upsert。
- `ResolveSetting(userID)` 返回当前用户设置；`Send(ctx, userID, message)` 在设置启用时逐个启用渠道发送，收集结果，单渠道失败不阻断其他渠道；处于免打扰时段静默跳过。
- 业务事件（best-effort，不阻断主业务）：家庭加入申请通知 owner/admin；家庭审批结果通知申请人；小组加入申请通知小组创建者；小组审批结果通知申请人；任务链步骤推进生成下一步待办时通知负责人。
- `ResolveEventSetting(userID, event)` 返回事件独立设置；未保存事件默认开启并以全局渠道/默认参数构造。`SendEvent` 同时校验全局与事件开关，事件渠道非空时覆盖全局，事件免打扰非空时覆盖全局。
- 定时任务每 5 分钟扫描待办：按 `todo_due_soon` 的 `lead_minutes` 提前量临期提醒；按 `todo_overdue` 的 `repeat_interval_minutes`/`max_repeats` 逾期提醒与重复（去重 key 追加 `:repeat:<index>`）；到达 `daily_digest` 的 `send_times` 时间点后按 `include_overdue`/`include_undated`/`max_items` 生成摘要；成功投递后写入 `notification_deliveries` 去重，失败/免打扰不记录以便重试。
- `TestChannel` 直接按渠道配置调用对应插件发送测试消息。
- 邮箱插件配置校验规则：host 非空；port 1..65535；from 为合法邮箱；to 逗号/分号/空白分隔且至少一个合法邮箱；username/password 需成对提供或都为空。

## 前端

- [x] 个人中心集成 `NotificationChannelManager`（按插件 Schema 动态渲染配置表单、测试发送）与 `NotificationSettingEditor`（仅全局总开关/默认渠道/默认免打扰）；新增复用组件 `NotificationEventSettings` 与弹窗包装 `NotificationEventSettingsModal`，通过页头按钮在待办、任务、家庭、小组模块内打开，按事件目录动态渲染开关、渠道覆盖、可选免打扰覆盖与自定义参数，各模块仅保存本模块事件。
- [x] 移除任务表单通知设置与家庭设置页通知配置入口。
- [x] 类型、中英文 i18n、前端单测同步更新。

## 后端实现 TODO

- [x] 重写个人级类型/模型/仓储/服务；删除策略模型、仓储、服务、契约与路由。
- [x] 渠道/设置 API 迁到 `/api/users/me/...`，契约精简为 `GetSetting`/`PutSetting`。
- [x] 新增 v7 迁移重建个人级表并删除策略表；更新迁移测试期望至 v7。
- [x] 重写仓储/服务/Handler/契约测试，覆盖用户隔离、配置校验、渠道去重、免打扰边界与 UTC 回退、发送失败隔离。
- [x] 更新数据库/架构/特性/路线图文档并运行后端全量测试。
- [x] 接入第一批事件通知（家庭/小组审批、Chain 下一步）与定时提醒/每日摘要，新增 v8 去重表与测试。
- [x] 新增 v9 触发配置：事件开关、临期提前分钟数、摘要时间；个人中心 UI、单测、E2E 与文档同步。
- [x] 新增 v10 事件独立设置：事件表/迁移、事件目录 Schema 与校验、独立渠道/免打扰覆盖、临期/逾期重复/摘要多时间过滤参数；更新 UI、单测、E2E 与文档。
