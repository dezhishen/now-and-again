# 数据库 Schema

> 由版本化自动迁移管理（`schema_migrations`，迁移前自动备份 SQLite 文件到 `<data_dir>/backups/`），UUID 主键由 `BaseModel.BeforeCreate` 生成。

## 表清单

| 表名 | 说明 | 核心字段 |
|------|------|---------|
| `users` | 用户 | display_name, email, phone, avatar_url |
| `accounts` | 账户 | user_id, provider, username, password_hash |
| `roles` | 角色 | name, description |
| `user_roles` | 用户角色关联 | user_id, role_id |
| `schema_migrations` | 迁移版本记录 | version (PK), name, checksum, applied_at |
| `families` | 家庭 | name, invite_code, created_by, timezone |
| `family_members` | 家庭成员 | family_id, user_id, role, status |
| `family_groups` | 家庭小组 | family_id, name, description |
| `family_group_members` | 小组成员 | group_id, user_id, role, status |
| `refresh_token_models` | 刷新令牌 | user_id, token_hash, expires_at |
| `api_key_models` | API Key | user_id, name, key_prefix, key_hash, scopes |
| `images` | 图片文件 | storage_type, file_path, original_name, mime_type, size |
| `floor_plans` | 户型图 | family_id, label, image_id, is_cover, width, height |
| `locations` | 地点（一级实体） | family_id, floor_plan_id(可选), kind, name, color |
| `system_settings` | 系统配置 | key (PK), value |
| `tasks` | 任务 | family_id, name, schedule_type, schedule_data, timezone, scheduled_at, enabled, kind, owner_kind, previous_todo_strategy, display_summary, group_id, location_id, parent_task_id, is_root |
| `todos` | 待办事项 | task_id, family_id, location_id, status, remark, due_start, due_date |
| `task_logs` | 操作日志 | task_id, todo_id, status, message, log_type, operator_id |
| `webhooks` | Webhook 配置 | family_id, task_id(NULL=家庭全局), name, enabled, url, method, headers, timeout_seconds, events, excluded_task_ids, sort_order |
| `hook_logs` | Hook 执行日志 | family_id, task_id, todo_id, event, hook_name, runner, status, error, duration_ms |
| `notification_channels` | 通知渠道实例 | family_id, name, channel, enabled, config, sort_order |
| `notification_settings` | 通知设置 | family_id, task_id(NULL=家庭全局), enabled, channel_ids |
| `notification_policies` | 通知策略（v6） | family_id, scope_type, scope_id, event, enabled, channel_ids, audience, lookahead_hours, include_overdue, send_times, quiet_hours, sort_order |
| `chain_steps` | 任务链步骤 | task_id(root), sort_order, name, kind, group_id, location_id, child_task_id |
| `check_items` | 巡检检查项 | task_id, name, sort_order |
| `check_item_branches` | 检查项分支 | check_item_id, name, create_todo, branch_task_id, sort_order |
| `inspection_results` | 巡检结果 | task_id, todo_id, family_id, item_name, branch_name, created_by |
| `ics_feeds` | ICS 订阅 | family_id, name, filter_days, auth_type, api_key_id, access_token |
| `task_templates` | 任务模板 | family_id(NULL=系统级), provider_code, template_code, name, kind, icon, parameters, task_defaults, extra_schema |
| `task_template_subscriptions` | 模板订阅源 | family_id(NULL=系统级), provider_code, url, name, auto_refresh, refresh_interval_hours |

## 核心索引

| 表 | 索引 |
|----|------|
| `accounts` | UNIQUE(username) |
| `users` | UNIQUE(email) |
| `families` | UNIQUE(invite_code) |
| `family_members` | UNIQUE(family_id, user_id) |
| `family_group_members` | UNIQUE(group_id, user_id) |
| `refresh_token_models` | UNIQUE(token_hash) |
| `api_key_models` | UNIQUE(key_hash), UNIQUE(key_prefix) |
| `tasks` | (is_root, family_id), family_id, group_id, location_id, parent_task_id, scheduled_at |
| `webhooks` | family_id, task_id |
| `notification_channels` | family_id, channel |
| `notification_settings` | family_id, task_id |
| `locations` | family_id, floor_plan_id |
| `task_templates` | UNIQUE(family_id, provider_code, template_code) |
| `task_template_subscriptions` | (family_id, provider_code) |

## tasks 表关键字段

| 字段 | 类型 | 说明 |
|------|------|------|
| `kind` | varchar(16) | 插件定义的 kind（内置：simple / inspection / chain）；DB 默认空字符串，由任务类型注册表规范化 |
| `owner_kind` | varchar(16) | 所有权 handler 类型（代码字段名：OwnerKind），DB 默认空字符串。为空时按 `kind` 分发；inspection 子任务=`inspection`，chain 子任务=`chain`。`CompleteTodo` 调度优先使用此字段 |
| `parent_task_id` | char(36) nullable | 父任务，链式为 root→S1→S2 链表结构 |
| `is_root` | bool | 是否为任务树根节点 |
| `timezone` | varchar(64) | 任务 IANA 时区；`schedule_data` 的墙上时间按此解释（迁移 v2 回填旧数据） |
| `scheduled_at` | datetime nullable | `once` 任务的权威 UTC 瞬时（由日期+时间+时区推导） |
| `display_summary` | varchar(256) | 插件填充的列表展示文本（如 chain 的 `A→B→C`） |
| `previous_todo_strategy` | varchar(32) | 上次待办处理策略：`keep`（保留并跳过本次生成，默认）/ `update_time`（更新时间）/ `skip`（跳过上次并生成本次）/ `allow_multiple`（允许并存）；策略通过 `init()` 注册 |

## Webhook 配置

`webhooks` 统一保存全部 Webhook 实例（支持同一事件多个实例）。`task_id IS NULL` 表示家庭全局 Webhook；非 NULL 表示任务级 Webhook（作用于该任务及其子任务树）。因 Webhook 未上线、无历史数据，v4 迁移直接创建该表并移除旧的 `tasks.hooks` 字段。

| 字段 | 类型 | 说明 |
|------|------|------|
| `family_id` | char(36) | 所属家庭 |
| `task_id` | char(36) nullable | NULL=家庭全局；非 NULL=任务级（任务 ID） |
| `name` | varchar(128) | 展示名称，用于日志区分实例（空则默认 `webhook`） |
| `enabled` | bool | 是否启用 |
| `url` | text | 回调地址，必须为 http/https |
| `method` | varchar(16) | HTTP 方法，默认 POST（GET/POST/PUT/PATCH/DELETE） |
| `headers` | text | 请求头 JSON 对象 |
| `timeout_seconds` | int | 超时秒数，默认 10，范围 1..300 |
| `events` | text | 事件 JSON 数组；空数组表示全部事件 |
| `excluded_task_ids` | text | 家庭全局黑名单任务 ID JSON 数组（任务级不允许设置） |
| `sort_order` | int | 列表顺序（整体替换时按提交顺序写入） |

解析顺序：任务级 Webhook（按事件任务 ID / `RootTaskID` 匹配）→ 家庭全局 Webhook（过滤黑名单后）；家庭全局黑名单命中事件任务 ID 或 `RootTaskID` 时跳过。

## Hook 日志

`hook_logs` 记录每次 Hook 调度结果，由 `hook.LogStore` 的数据库实现写入：

| 字段 | 类型 | 说明 |
|------|------|------|
| `family_id` | char(36) | 所属家庭 |
| `task_id` | char(36) | 任务 ID |
| `todo_id` | char(36) | 待办 ID（待办事件时填充） |
| `event` | varchar(64) | 事件类型（如 `task.created`、`todo.completed`） |
| `hook_name` | varchar(64) | Hook 实例名称（优先使用 Webhook `name`，否则 Handler 名称） |
| `runner` | varchar(16) | 实际使用的 Runner（`sync` / `async`） |
| `status` | varchar(16) | `success` / `failed` |
| `error` | text | 失败信息 |
| `duration_ms` | int | 执行耗时（毫秒） |

## 通知渠道与设置

通知模块由迁移 v5 `notification_channels_and_settings` 引入，包含渠道实例与通知设置两张表。渠道配置字段由 `pkg/notification` 渠道插件 Schema 动态定义，服务层不硬编码具体渠道类型。

### notification_channels

| 字段 | 类型 | 说明 |
|------|------|------|
| `family_id` | char(36) | 所属家庭 |
| `name` | varchar(128) | 渠道实例展示名称（空则使用插件显示名） |
| `channel` | varchar(64) | 渠道插件标识（如 `email`） |
| `enabled` | bool | 是否启用 |
| `config` | text | JSON 对象，由渠道插件 Schema 校验 |
| `sort_order` | int | 列表顺序 |

### notification_settings

| 字段 | 类型 | 说明 |
|------|------|------|
| `family_id` | char(36) | 所属家庭 |
| `task_id` | char(36) nullable | NULL=家庭全局默认；非 NULL=任务级覆盖 |
| `enabled` | bool | 是否启用通知 |
| `channel_ids` | text | JSON 字符串数组，引用 `notification_channels.id` |

解析顺序：任务级设置存在时使用任务级（即使 `enabled=false` 也覆盖全局）→ 否则回退家庭全局设置。`Send` 按有效设置逐个渠道发送并收集结果，单个渠道失败不阻断其他渠道。

### notification_policies（迁移 v6）

| 字段 | 类型 | 说明 |
|------|------|------|
| `family_id` | char(36) | 所属家庭 |
| `scope_type` / `scope_id` | varchar(16) / char(36) | 作用域 `family` / `group` / `task`；family 的 `scope_id` 为空 |
| `event` | varchar(64) | 通知事件：`todo.created`、`todo.completed`、`todo.skipped`、`todo.interrupted`、`todo.due_soon`、`todo.overdue`、`digest` |
| `enabled` | bool | 是否启用该策略 |
| `channel_ids` | text | JSON 字符串数组，引用 `notification_channels.id` |
| `audience` | text | JSON `{type, user_ids}`，`type` 支持 `family` / `group` / `creator` / `assignee` / `users` |
| `lookahead_hours` | int | 摘要/临期提前窗口（1–168，默认 24） |
| `include_overdue` | bool | 摘要是否包含逾期待办 |
| `send_times` | text | JSON 数组 `HH:MM`，仅 `digest` 策略使用且至少一条 |
| `quiet_hours` | text | JSON `{enabled, start, end, timezone}`，免打扰时段；时区为空回退家庭时区，支持跨午夜 |
| `sort_order` | int | 列表顺序 |

唯一索引：`(family_id, scope_type, scope_id, event)`。解析顺序：`task > group > family`（disabled 同样覆盖上层）；无策略时回退 `notification_settings`。命中 `quiet_hours` 时段时静默不投递。

## 插件表

### chain_steps（任务链）

| 字段 | 类型 | 说明 |
|------|------|------|
| `task_id` | char(36) | 链根任务 ID |
| `sort_order` | int | 步骤序号（0 起始） |
| `name` | varchar(128) | 步骤名称 |
| `kind` | varchar(16) | 步骤真实任务类型（simple/inspection/...） |
| `group_id` | char(36) nullable | 步骤小组 |
| `location_id` | char(36) nullable | 步骤地点 |
| `child_task_id` | char(36) | 步骤对应的实际子任务 ID |

### check_items / check_item_branches / inspection_results（巡检）

| 角色 | 说明 |
|------|------|
| `admin` | 系统管理员 |
| `user` | 普通用户 |

## 家庭成员角色

| 角色 | 说明 |
|------|------|
| `owner` | 家庭所有者 |
| `admin` | 家庭管理员 |
| `member` | 普通成员 |

## 成员状态

| 状态 | 说明 |
|------|------|
| `active` | 已加入 |
| `pending` | 待审核 |
| `rejected` | 已拒绝 |

## 任务模板

### task_templates

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | char(36) PK | UUID |
| `family_id` | char(36) nullable | NULL = 系统级，非 NULL = 家庭级 |
| `provider_code` | varchar(32) | 来源（builtin/http/family） |
| `template_code` | varchar(64) | 模板唯一标识 |
| `name` | varchar(128) | 模板名称 |
| `description` | varchar(512) | 描述 |
| `kind` | varchar(16) | 任务类型（simple/inspection） |
| `icon` | varchar(32) | 图标 emoji |
| `sort_order` | int | 排序 |
| `enabled` | bool | 是否启用 |
| `parameters` | text | JSON：参数定义列表 |
| `task_defaults` | text | JSON：任务默认字段（支持 Go template） |
| `extra_schema` | text | JSON：任务类型专属 extra 字段 |
| `version` | varchar(32) | 版本号 |
| `metadata` | text | Provider 元数据（如源 URL） |

索引：`(provider_code, template_code)` 联合索引

### task_template_subscriptions

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | char(36) PK | UUID |
| `family_id` | char(36) nullable | NULL = 系统级订阅 |
| `provider_code` | varchar(32) | Provider 标识（http） |
| `url` | varchar(2048) | 订阅 URL |
| `name` | varchar(128) | 显示名称 |
| `auto_refresh` | bool | 是否自动刷新 |
| `refresh_interval_hours` | int | 刷新间隔（小时） |
| `enabled` | bool | 是否启用 |
