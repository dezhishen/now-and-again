# 数据库 Schema

> 由版本化自动迁移管理（`schema_migrations`，迁移前自动备份 SQLite 文件到 `<data_dir>/backups/`），UUID 主键由 `BaseModel.BeforeCreate` 生成。

## 表清单

| 表名 | 说明 | 核心字段 |
|------|------|---------|
| `users` | 用户 | display_name, email, phone, avatar_url, todo_view_style（默认 `list`）, todo_calendar_view（默认 `today`） |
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
| `notification_channels` | 通知渠道实例（个人级） | user_id, name, channel, enabled, config, sort_order |
| `notification_settings` | 通知全局设置（个人级，回退配置） | user_id(唯一), enabled, channel_ids, quiet_hours |
| `notification_event_settings`（迁移 v10） | 通知事件独立设置 | user_id, event, enabled, channel_ids, quiet_hours, options；UNIQUE(user_id, event) |
| `notification_deliveries` | 定时通知去重记录 | user_id, kind, dedupe_key(唯一), delivered_at |
| `chain_steps` | 任务链步骤 | task_id(root), sort_order, name, kind, group_id, location_id, child_task_id |
| `check_items` | 巡检检查项 | task_id, name, sort_order |
| `check_item_branches` | 检查项分支 | check_item_id, name, create_todo, branch_task_id, sort_order |
| `inspection_results` | 巡检结果 | task_id, todo_id, family_id, item_name, branch_name, created_by |
| `ics_feeds` | ICS 订阅 | family_id, name, filter_days, auth_type, api_key_id, access_token |
| `task_templates` | 任务模板 | family_id(NULL=系统级), provider_code, template_code, name, kind, icon, parameters, task_defaults, extra_schema |
| `task_template_subscriptions` | 模板订阅源 | family_id(NULL=系统级), provider_code, url, name, auto_refresh, refresh_interval_hours |

> 迁移 v11 为 `users` 增加首页待办展示偏好：`todo_view_style`（`list` 卡片 / `calendar` 日历视角）与 `todo_calendar_view`（`today` / `week` / `month`），由 `PUT /api/users/me` 保存并跨设备生效。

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
| `notification_channels` | user_id, channel |
| `notification_settings` | UNIQUE(user_id) |
| `notification_event_settings` | UNIQUE(user_id, event), user_id |
| `notification_deliveries` | UNIQUE(dedupe_key), user_id |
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

通知模块由迁移 v5 引入家庭级渠道/设置；迁移 v7 改为**个人（用户）级**并重建两张表，同时删除历史上由 v6 创建的 `notification_policies` 表（策略/受众暂时搁置）。**升级到 v7 会清空旧的家庭级通知渠道与设置数据。** 迁移 v10 将 v9 的全局事件配置迁入独立的 `notification_event_settings` 表，并删除 `notification_settings` 上的旧事件/时间列。

渠道配置字段由 `pkg/notification` 渠道插件 Schema 动态定义，服务层不硬编码具体渠道类型。

### notification_channels

| 字段 | 类型 | 说明 |
|------|------|------|
| `user_id` | char(36) | 所属用户 |
| `name` | varchar(128) | 渠道实例展示名称（空则使用插件显示名） |
| `channel` | varchar(64) | 渠道插件标识（如 `email`） |
| `enabled` | bool | 是否启用 |
| `config` | text | JSON 对象，由渠道插件 Schema 校验 |
| `sort_order` | int | 列表顺序 |

### notification_settings

迁移 v10 后仅保存全局回退配置。

| 字段 | 类型 | 说明 |
|------|------|------|
| `user_id` | char(36) | 所属用户（唯一） |
| `enabled` | bool | 全局通知总开关 |
| `channel_ids` | text | JSON 字符串数组，引用当前用户的 `notification_channels.id`；事件未单独选择渠道时使用 |
| `quiet_hours` | text | JSON `{enabled, start, end, timezone}`；事件未覆盖免打扰时使用 |

> 迁移 v9 曾在此表增加 `events`、`reminder_lead_minutes`、`digest_time`。迁移 v10 会把这些数据迁移到 `notification_event_settings` 并 DROP 这三列，新库不再创建它们。

### notification_event_settings（迁移 v10）

每个用户、每个通知事件一行，事件配置与全局默认配置分离。

| 字段 | 类型 | 说明 |
|------|------|------|
| `user_id` | char(36) | 所属用户；与 `event` 组成唯一索引 |
| `event` | varchar(64) | `family_join_request` / `family_join_result` / `group_join_request` / `group_join_result` / `chain_next_todo` / `todo_due_soon` / `todo_overdue` / `daily_digest` |
| `enabled` | bool | 事件独立开关，默认 true |
| `channel_ids` | text | JSON 字符串数组；非空时覆盖全局渠道，空数组回退全局 `notification_settings.channel_ids` |
| `quiet_hours` | text | 可选 JSON 免打扰覆盖；空字符串/空值继承全局，非空对象可独立启用或关闭免打扰 |
| `options` | text | JSON 事件专属参数，后端按事件 Schema 校验并补默认值 |

事件专属 `options`：

| 事件 | 参数 | 默认值 | 说明 |
|------|------|--------|------|
| `todo_due_soon` | `lead_minutes` | `1440` | 临期提前分钟数，`1..10080` |
| `todo_overdue` | `repeat_interval_minutes` | `0` | `0` 仅逾期时提醒一次；大于 `0` 按间隔重复，最大 `10080` |
| `todo_overdue` | `max_repeats` | `3` | 最多重复次数，`0..100`；仅在重复间隔大于 0 时生效 |
| `daily_digest` | `send_times` | `09:00` | 多个 `HH:MM`，逗号/分号/空白分隔，后端规范化去重排序 |
| `daily_digest` | `include_overdue` | `true` | 摘要是否包含已逾期待办 |
| `daily_digest` | `include_undated` | `true` | 摘要是否包含无截止时间待办 |
| `daily_digest` | `max_items` | `10` | 摘要最多列出的条目数，`1..100` |

其余 5 个业务事件暂无专属参数，但仍可独立配置开关、渠道与免打扰覆盖。未保存事件设置时，`GetEventSettings` 按默认开启、全局渠道与默认参数返回，不写入数据库。

通知设置按用户解析；`Send`/`SendEvent` 在全局设置启用时逐个渠道发送并收集结果，单个渠道失败不阻断其他渠道。`SendEvent` 额外校验事件开关，关闭或未知事件时静默跳过；事件解析优先使用事件自己的 `channel_ids` 与 `quiet_hours`，否则回退全局。`quiet_hours.enabled=true` 时必须提供合法的 `start`/`end` 且两者不同；时区为空回退 UTC；窗口按本地时间半开区间 `[start, end)` 计算，支持跨午夜（如 `22:00-08:00`），命中窗口时静默跳过投递。个人中心仅提供渠道管理与全局默认设置；各业务模块 UI（待办、任务链、家庭管理、小组）通过 `NotificationEventSettings` 读取事件目录并按事件动态渲染开关、渠道、免打扰覆盖和自定义参数。

### notification_deliveries（迁移 v8）

用于定时提醒与每日摘要的幂等去重；仅成功投递后写入，失败或处于免打扰时下次扫描可重试。

| 字段 | 类型 | 说明 |
|------|------|------|
| `user_id` | char(36) | 接收用户 |
| `kind` | varchar(32) | 通知类型：`todo_due_soon` / `todo_overdue` / `daily_digest` |
| `dedupe_key` | varchar(255) | 幂等键（唯一）：待办 ID+阶段+截止时间（逾期重复追加 `:repeat:<index>`），或摘要 `digest:<user>:<本地日期>:<发送时间点>` |
| `delivered_at` | datetime | 成功投递时间（UTC） |

定时扫描每 5 分钟运行一次：按 `todo_due_soon` 事件的 `lead_minutes` 提前量发送临期提醒；按 `todo_overdue` 事件的重复间隔与最大次数发送/重复逾期提醒；到达 `daily_digest` 的任一 `send_times` 本地时间点后发送当日摘要，并按 `include_overdue` / `include_undated` 过滤、按 `max_items` 截断。对应事件受独立开关控制；事件/全局免打扰与全局通知启用状态由 `NotificationService.SendEvent` 控制。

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
