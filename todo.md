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
- [x] 增加任务级 hook 配置：`types.HookConfig`、`Task.Hooks` JSON 字段、模型与 v4 迁移。
- [x] 增加 Hook 日志模型 `hook_logs`、仓储写入和 `hook.LogStore` 注入。
- [x] 实现内置 `webhook` Hook 插件，按配置 POST JSON 到任务级 URL，支持 headers/timeout。
- [x] 在服务层接入 Hook Manager，完成任务/待办生命周期埋点；不改 taskkind 插件代码。
- [x] 增加 Hook 注册/优先级/事件匹配、sync/async runner、webhook、日志、生命周期集成测试。
- [x] 更新 roadmap/架构文档并运行后端测试。
