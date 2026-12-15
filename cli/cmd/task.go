package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"github.com/dezhishen/now-and-again/cli/internal/action"
	"github.com/dezhishen/now-and-again/cli/internal/resolver"
	"github.com/dezhishen/now-and-again/cli/internal/state"
	"github.com/dezhishen/now-and-again/cli/internal/taskui"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var taskCmd = &cobra.Command{
	Use:   "task",
	Short: "管理任务",
	Long: `创建、查看、更新和删除活跃家庭中的任务。

所有命令均支持通过 --name 指定任务名称（而非短ID），CLI 会自动查找对应的任务。
也支持通过 --id 使用完整 UUID 或短前缀。`,
}

// ─── task create ──────────────────────────────────────────────────

var taskCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "创建新任务（支持引导式交互）",
	Long: `在活跃家庭中创建新任务。

引导式交互（无参数时自动进入）:
  na task create

快速模式:
  na task create --name "洗碗" --schedule daily --data '{"time":"19:00"}'
  na task create --name "大扫除" --schedule weekly --data '{"time":"09:00","days":[6]}' --group 大人 --location 厨房
  na task create --name "安全检查" --kind inspection --schedule daily --data '{"time":"08:00"}' --extra '{"check_items":[...]}'
  na task create --name "搬家流程" --kind chain --schedule once --data '{"date":"2026-08-01","time":"09:00"}' --extra '{"steps":[...]}'

调度类型 (--schedule) 及对应的 --data 参数：
  daily       {"time":"09:00"}
  weekly      {"time":"09:00","days":[1,3,5]}    (1=周一,7=周日)
  monthly     {"time":"09:00","days":[1,15]}
  yearly      {"time":"09:00","day":6,"month":7}
  interval    {"days":3}
  once        {"date":"2026-07-10","time":"14:00"}

任务类型 (--kind):
  simple      简单定时任务（默认）
  inspection  巡检任务（需配合 --extra 指定 check_items）
  chain       任务链（需配合 --extra 指定 steps）

其他可选参数:
  --duration  完成时长，如 "2h" / "30m" / "1h30m"（不设置则使用默认窗口期）`,
	RunE: runTaskCreate,
}

func runTaskCreate(cmd *cobra.Command, args []string) error {
	if err := autoEnsureFamily(); err != nil {
		return err
	}
	ctx := context.Background()
	actID := string(action.CurrentID())
	cache := resolver.NewCache()

	name, _ := cmd.Flags().GetString("name")
	schedule, _ := cmd.Flags().GetString("schedule")
	dataStr, _ := cmd.Flags().GetString("data")
	duration, _ := cmd.Flags().GetString("duration")
	groupName, _ := cmd.Flags().GetString("group")
	locationName, _ := cmd.Flags().GetString("location")
	groupID, _ := cmd.Flags().GetString("group-id")
	locationID, _ := cmd.Flags().GetString("location-id")
	kind, _ := cmd.Flags().GetString("kind")
	extraStr, _ := cmd.Flags().GetString("extra")
	yes, _ := cmd.Flags().GetBool("yes")

	// ── Interactive mode when required flags are missing ────────
	if name == "" || schedule == "" || dataStr == "" {
		if name != "" || schedule != "" || dataStr != "" {
			return fmt.Errorf("--name, --schedule, --data 三者必须同时提供，或全部省略进入引导模式")
		}
		return runTaskCreateInteractive(ctx, cache, actID, kind, groupName, groupID, locationName, locationID, yes)
	}

	// ── Fast path: flags provided ─────────────────────────────
	var data interface{}
	if err := json.Unmarshal([]byte(dataStr), &data); err != nil {
		return fmt.Errorf("--data JSON格式错误: %w", err)
	}

	// Parse extra data for complex tasks (chain steps / inspection check items)
	var extra interface{}
	if extraStr != "" {
		if err := json.Unmarshal([]byte(extraStr), &extra); err != nil {
			return fmt.Errorf("--extra JSON格式错误: %w", err)
		}
	}

	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         name,
			ScheduleType: schedule,
			ScheduleData: data,
			Duration:     duration,
			Kind:         kind,
		},
		Extra: extra,
	}

	stateArgs := map[string]string{
		"name": name, "schedule": schedule, "data": dataStr, "duration": duration, "kind": kind,
		"group": groupName, "location": locationName,
		"group-id": groupID, "location-id": locationID,
	}

	if groupID != "" {
		req.Task.GroupID = groupID
	} else if groupName != "" {
		gid, err := cache.ResolveGroupIDInteractive(ctx, na, groupName, actID, "task create", stateArgs)
		if err != nil {
			return fmt.Errorf("--group: %w", err)
		}
		req.Task.GroupID = gid
	}

	if locationID != "" {
		req.Task.LocationID = locationID
	} else if locationName != "" {
		lid, err := cache.ResolveLocationIDInteractive(ctx, na, locationName, actID, "task create", stateArgs)
		if err != nil {
			return fmt.Errorf("--location: %w", err)
		}
		req.Task.LocationID = lid
	}

	t, err := na.CreateTask(ctx, req)
	if err != nil {
		return err
	}
	state.Delete(actID)

	action.Printf("✅ 任务已创建: %s (%s)%s%s",
		t.Name, t.ScheduleType,
		groupLabel(groupName, groupID),
		locLabel(locationName, locationID))
	return nil
}

// ─── task list ────────────────────────────────────────────────────

var taskListCmd = &cobra.Command{
	Use:   "list",
	Short: "列出活跃家庭的任务（默认排除已归档和已禁用的任务）",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		all, _ := cmd.Flags().GetBool("all")

		var tasks []types.Task
		var err error
		if all {
			tasks, err = na.ListTasksFiltered(ctx, "", "", "")
		} else {
			tasks, err = na.ListTasks(ctx)
		}
		if err != nil {
			return err
		}

		if len(tasks) == 0 {
			action.Println("📭 暂无活跃任务")
			return nil
		}

		// Pre-load groups and locations for display
		groups, _ := na.ListGroups(ctx, "")
		locations, _ := na.ListLocations(ctx, "")
		groupMap := make(map[string]string)
		for _, g := range groups {
			groupMap[g.ID] = g.Name
		}
		locMap := make(map[string]string)
		for _, l := range locations {
			locMap[l.ID] = l.Name
		}

		fmt.Printf("📋 任务列表 (%d项):\n\n", len(tasks))
		for _, t := range tasks {
			s := "✅"
			if t.Archived {
				s = "📦"
			} else if !t.Enabled {
				s = "⏸️"
			}

			extra := ""
			if gn, ok := groupMap[t.GroupID]; ok {
				extra += fmt.Sprintf(" [%s]", gn)
			}
			if ln, ok := locMap[t.LocationID]; ok {
				extra += fmt.Sprintf(" @%s", ln)
			}

			fmt.Printf("  %s %-30s %-8s%s\n", s, t.Name, t.ScheduleType, extra)
		}

		fmt.Println("\n💡 使用 na task info --name \"任务名\" 查看详情")
		fmt.Println("💡 使用 na task delete --name \"任务名\" 删除任务")
		return nil
	},
}

// ─── task info ────────────────────────────────────────────────────

var taskInfoCmd = &cobra.Command{
	Use:   "info",
	Short: "查看任务详情（支持名称或ID，自动显示嵌套结构）",
	Example: `  na task info --name "洗碗"
  na task info --id abc123`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		// Resolve group/location names for display
		groupName := "-"
		if task.GroupID != "" {
			groups, _ := na.ListGroups(ctx, "")
			for _, g := range groups {
				if g.ID == task.GroupID {
					groupName = g.Name
					break
				}
			}
		}
		locName := "-"
		if task.LocationID != "" {
			locs, _ := na.ListLocations(ctx, "")
			for _, l := range locs {
				if l.ID == task.LocationID {
					locName = l.Name
					break
				}
			}
		}

		schedData, _ := json.MarshalIndent(task.ScheduleData, "  ", "  ")

		status := "✅ 启用"
		if task.Archived {
			status = "📦 已归档"
		} else if !task.Enabled {
			status = "⏸️  已禁用"
		}

		// Build kind info via registered task-kind UI plugins.
		kindDisplay := kindLabel(task.Kind)

		durationDisplay := task.Duration
		if durationDisplay == "" {
			durationDisplay = "-"
		}

		tzDisplay := task.Timezone
		if tzDisplay == "" {
			tzDisplay = "-"
		}
		fmt.Printf(`
📋 任务详情
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  名称:       %s
  ID:         %s
  类型:       %s
  状态:       %s
  小组:       %s
  地址:       %s
  调度类型:   %s
  时区:       %s（调度参数为墙上时间）
  完成时长:   %s
  调度参数:
%s
  展示摘要:   %s
  创建时间:   %s
  更新时间:   %s
  上次待办:   %s
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
`,
			task.Name,
			task.ID,
			kindDisplay,
			status,
			groupName,
			locName,
			task.ScheduleType,
			tzDisplay,
			durationDisplay,
			string(schedData),
			task.DisplaySummary,
			na.FormatTime(task.CreatedAt, "2006-01-02 15:04"),
			na.FormatTime(task.UpdatedAt, "2006-01-02 15:04"),
			formatLastTodo(task.LastTodoAt),
		)

		// Show nested structure when the registered kind plugin supports it.
		if printer := nestedInfoPrinter(task.Kind); printer != nil {
			printComplexTaskExtra(ctx, task, printer)
		}

		return nil
	},
}

func nestedInfoPrinter(kind string) taskui.NestedInfoPrinter {
	ui := taskui.Get(kind)
	if ui == nil {
		return nil
	}
	printer, _ := ui.(taskui.NestedInfoPrinter)
	return printer
}

// printComplexTaskExtra fetches extra data and delegates nested display to the
// registered task-kind plugin.
func printComplexTaskExtra(ctx context.Context, task *types.Task, printer taskui.NestedInfoPrinter) {
	twe, err := na.GetTaskWithExtra(ctx, task.ID)
	if err != nil {
		action.Printf("⚠️  无法获取嵌套详情: %v", err)
		return
	}
	if twe == nil || twe.Extra == nil {
		return
	}

	extraMap, ok := twe.Extra.(map[string]interface{})
	if !ok {
		return
	}

	printer.PrintInfo(extraMap)
}

// ─── task update ──────────────────────────────────────────────────

var taskUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "更新任务属性（支持名称或ID定位）",
	Long: `更新任务的名称、调度参数、时长、小组或地址。

示例:
  na task update --name "洗碗" --new-name "晚餐洗碗"
  na task update --name "大扫除" --schedule weekly --data '{"time":"10:00","days":[6,7]}'
  na task update --name "浇花" --duration "30m"
  na task update --name "浇花" --group "大人" --location "阳台"`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		actID := string(action.CurrentID())
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		// Build args snapshot for state persistence.
		stateArgs := map[string]string{"name": input}
		if cmd.Flags().Changed("new-name") {
			n, _ := cmd.Flags().GetString("new-name")
			stateArgs["new-name"] = n
		}
		if cmd.Flags().Changed("schedule") {
			s, _ := cmd.Flags().GetString("schedule")
			stateArgs["schedule"] = s
		}
		if cmd.Flags().Changed("data") {
			d, _ := cmd.Flags().GetString("data")
			stateArgs["data"] = d
		}
		if cmd.Flags().Changed("group") {
			stateArgs["group"], _ = cmd.Flags().GetString("group")
		}
		if cmd.Flags().Changed("group-id") {
			stateArgs["group-id"], _ = cmd.Flags().GetString("group-id")
		}
		if cmd.Flags().Changed("location") {
			stateArgs["location"], _ = cmd.Flags().GetString("location")
		}
		if cmd.Flags().Changed("location-id") {
			stateArgs["location-id"], _ = cmd.Flags().GetString("location-id")
		}
		if cmd.Flags().Changed("duration") {
			stateArgs["duration"], _ = cmd.Flags().GetString("duration")
		}

		// Build update request from flags that are explicitly set
		updateTask := &types.Task{}
		hasUpdate := false

		if cmd.Flags().Changed("new-name") {
			n, _ := cmd.Flags().GetString("new-name")
			updateTask.Name = n
			hasUpdate = true
		}
		if cmd.Flags().Changed("schedule") {
			s, _ := cmd.Flags().GetString("schedule")
			updateTask.ScheduleType = s
			hasUpdate = true
		}
		if cmd.Flags().Changed("data") {
			d, _ := cmd.Flags().GetString("data")
			var sd interface{}
			if err := json.Unmarshal([]byte(d), &sd); err != nil {
				return fmt.Errorf("--data JSON格式错误: %w", err)
			}
			updateTask.ScheduleData = sd
			hasUpdate = true
		}
		if cmd.Flags().Changed("group") || cmd.Flags().Changed("group-id") {
			if cmd.Flags().Changed("group-id") {
				gid, _ := cmd.Flags().GetString("group-id")
				if gid == "" {
					updateTask.GroupID = "" // clear group
				} else {
					updateTask.GroupID = gid
				}
			} else {
				gn, _ := cmd.Flags().GetString("group")
				if gn == "" {
					updateTask.GroupID = "" // clear group
				} else {
					gid, err := cache.ResolveGroupIDInteractive(ctx, na, gn, actID, "task update", stateArgs)
					if err != nil {
						return fmt.Errorf("--group: %w", err)
					}
					updateTask.GroupID = gid
				}
			}
			hasUpdate = true
		}
		if cmd.Flags().Changed("location") || cmd.Flags().Changed("location-id") {
			if cmd.Flags().Changed("location-id") {
				lid, _ := cmd.Flags().GetString("location-id")
				if lid == "" {
					updateTask.LocationID = "" // clear location
				} else {
					updateTask.LocationID = lid
				}
			} else {
				ln, _ := cmd.Flags().GetString("location")
				if ln == "" {
					updateTask.LocationID = "" // clear location
				} else {
					lid, err := cache.ResolveLocationIDInteractive(ctx, na, ln, actID, "task update", stateArgs)
					if err != nil {
						return fmt.Errorf("--location: %w", err)
					}
					updateTask.LocationID = lid
				}
			}
			hasUpdate = true
		}
		if cmd.Flags().Changed("duration") {
			d, _ := cmd.Flags().GetString("duration")
			updateTask.Duration = d
			hasUpdate = true
		}
		if timezone != "" {
			updateTask.Timezone = na.TimezoneName()
			hasUpdate = true
		}

		if !hasUpdate {
			return fmt.Errorf("请指定至少一项要更新的属性: --new-name, --schedule, --data, --tz, --duration, --group, --location")
		}

		_, err = na.UpdateTask(ctx, task.ID, &types.UpdateTaskRequest{Task: updateTask})
		if err != nil {
			return err
		}
		// Clean up state file on success.
		state.Delete(actID)
		action.Printf("✅ 已更新任务: %s", task.Name)
		return nil
	},
}

// ─── task delete ──────────────────────────────────────────────────

var taskDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "删除任务（支持名称或ID）",
	Long: `删除任务。使用 -y 或 --output json 可跳过交互式确认。

AI/脚本用法:
  na task delete --name "洗碗" -y
  na task delete --name "洗碗" --output json`,
	Example: `  na task delete --name "洗碗" -y    # 非交互删除
  na task delete --name "洗碗" --output json  # JSON 输出，自动跳过确认`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		skipConfirm, _ := cmd.Flags().GetBool("yes")
		// In structured output mode (AI usage), skip interactive confirmation
		if !skipConfirm && action.OutputFormat() == "text" {
			fmt.Printf("⚠️  确认删除任务 %q ? (y/N): ", task.Name)
			var response string
			fmt.Scanln(&response)
			if strings.ToLower(response) != "y" && strings.ToLower(response) != "yes" {
				action.Println("已取消")
				return nil
			}
		}

		if err := na.DeleteTask(ctx, task.ID); err != nil {
			return err
		}
		action.Printf("🗑️  已删除任务: %s", task.Name)
		return nil
	},
}

// ─── task trigger ─────────────────────────────────────────────────

var taskTriggerCmd = &cobra.Command{
	Use:     "trigger",
	Short:   "手动触发任务（立即生成一条待办，支持名称或ID）",
	Example: `  na task trigger --name "洗碗"`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		if err := na.TriggerTask(ctx, task.ID); err != nil {
			return err
		}
		action.Printf("⚡ 已触发任务: %s", task.Name)
		return nil
	},
}

// ─── task enable ──────────────────────────────────────────────────

var taskEnableCmd = &cobra.Command{
	Use:   "enable",
	Short: "启用任务（支持名称或ID）",
	Example: `  na task enable --name "洗碗"
  na task enable --id abc123`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		if _, err := na.SetTaskEnabled(ctx, task.ID, true); err != nil {
			return err
		}
		action.Printf("✅ 已启用任务: %s", task.Name)
		return nil
	},
}

// ─── task disable ─────────────────────────────────────────────────

var taskDisableCmd = &cobra.Command{
	Use:   "disable",
	Short: "禁用任务（支持名称或ID）",
	Example: `  na task disable --name "洗碗"
  na task disable --id abc123`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		if _, err := na.SetTaskEnabled(ctx, task.ID, false); err != nil {
			return err
		}
		action.Printf("⏸️  已禁用任务: %s", task.Name)
		return nil
	},
}

// ─── task logs ────────────────────────────────────────────────────

var taskLogsCmd = &cobra.Command{
	Use:   "logs",
	Short: "查看任务日志（支持名称或ID）",
	Long: `列出指定任务的执行日志，包括系统自动记录和用户手动记录的日志。

示例:
  na task logs --name "洗碗"
  na task logs --id abc123 --limit 20
  na task logs --name "大扫除" --user`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		limit, _ := cmd.Flags().GetInt("limit")
		userOnly, _ := cmd.Flags().GetBool("user")

		logs, err := na.Task.ListTaskLogs(ctx, uuid.MustParse(task.ID), limit, userOnly)
		if err != nil {
			return err
		}

		if len(logs) == 0 {
			action.Println("📭 暂无日志")
			return nil
		}

		fmt.Printf("📋 任务 %q 的日志 (%d条):\n\n", task.Name, len(logs))
		for _, l := range logs {
			ts := na.FormatTime(l.CreatedAt, "01-02 15:04:05")
			lvl := l.LogType
			fmt.Printf("  [%s] %-5s %s\n", ts, lvl, l.Message)
		}
		fmt.Println()
		return nil
	},
}

// ─── task children ────────────────────────────────────────────────

var taskChildrenCmd = &cobra.Command{
	Use:   "children",
	Short: "列出任务的子任务（适用于任务链/巡检等复杂任务）",
	Long: `列出指定任务的直接子任务。对于任务链，显示每个步骤对应的子任务；
对于巡检任务，显示各检查项分支创建的子任务。

示例:
  na task children --name "大扫除"
  na task children --id abc123`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := autoEnsureFamily(); err != nil {
			return err
		}
		ctx := context.Background()
		cache := resolver.NewCache()

		input, err := resolveTaskInput(cmd)
		if err != nil {
			return err
		}

		task, err := cache.ResolveTask(ctx, na, input)
		if err != nil {
			return err
		}

		// List all tasks and filter by parent_task_id
		allTasks, err := na.ListTasksFiltered(ctx, "", "", "")
		if err != nil {
			return fmt.Errorf("获取任务列表失败: %w", err)
		}

		var children []types.Task
		for _, t := range allTasks {
			if t.ParentTaskID == task.ID {
				children = append(children, t)
			}
		}

		if len(children) == 0 {
			fmt.Printf("\n📭 任务 %q 没有子任务\n", task.Name)
			fmt.Println("💡 复杂任务的子任务会在触发待办后按插件规则创建，可先执行 na task trigger 触发")
			return nil
		}

		// Pre-load groups and locations for display
		groups, _ := na.ListGroups(ctx, "")
		locations, _ := na.ListLocations(ctx, "")
		groupMap := make(map[string]string)
		for _, g := range groups {
			groupMap[g.ID] = g.Name
		}
		locMap := make(map[string]string)
		for _, l := range locations {
			locMap[l.ID] = l.Name
		}

		fmt.Printf("\n📋 %q 的子任务 (%d):\n\n", task.Name, len(children))
		for i, child := range children {
			s := "✅"
			if child.Archived {
				s = "📦"
			} else if !child.Enabled {
				s = "⏸️"
			}

			extra := ""
			if gn, ok := groupMap[child.GroupID]; ok {
				extra += fmt.Sprintf(" [%s]", gn)
			}
			if ln, ok := locMap[child.LocationID]; ok {
				extra += fmt.Sprintf(" @%s", ln)
			}
			if child.DisplaySummary != "" {
				extra += fmt.Sprintf("  %s", child.DisplaySummary)
			}

			fmt.Printf("  %2d. %s %s %-25s %s%s\n", i+1, s, kindIcon(child.Kind), child.Name, child.ScheduleType, extra)
		}
		fmt.Println()
		return nil
	},
}

// ─── Flag registration ────────────────────────────────────────────

// ─── Interactive task creation ───────────────────────────────────
//
// AI 友好设计原则:
//   - 每条输出带 [action: xxx] 前缀，AI 可通过 action-id 跟踪
//   - 输入提示统一 "→ QUESTION: ... [default: ...]" 格式
//   - 复杂任务分步引导，每步确认后进入下一步
//   - 最终确认展示完整嵌套结构，支持回退修改

func runTaskCreateInteractive(ctx context.Context, cache *resolver.Cache, actID, kind, groupName, groupID, locationName, locationID string, yes bool) error {
	action.Println("📝 引导式任务创建")
	action.Printf("💡 提示: 所有输入回车为空则使用默认值或跳过")

	// ── STEP 1: 任务名称 ─────────────────────────────────────
	name := promptAI("任务名称", "例如: 洗碗、安全检查", "")
	if name == "" {
		return fmt.Errorf("任务名称不能为空")
	}
	action.Printf("✅ 名称: %s", name)

	// ── STEP 2: 任务类型 ─────────────────────────────────────
	if kind == "" {
		action.Println("")
		kind = selectKindUI("任务类型:", "选择类型", "  ", "1")
	}
	action.Printf("✅ 类型: %s", kindLabel(kind))

	// ── STEP 3: 调度配置 ─────────────────────────────────────
	action.Println("")
	action.Println("调度类型:")
	action.Println("  1. daily    — 每天")
	action.Println("  2. weekly   — 每周")
	action.Println("  3. monthly  — 每月")
	action.Println("  4. yearly   — 每年")
	action.Println("  5. interval — 间隔N天")
	action.Println("  6. once     — 仅一次")
	schedChoice := promptAI("选择调度", "1/2/3/4/5/6", "1")

	schedule, schedData := buildScheduleData(schedChoice)
	if schedule == "" {
		return fmt.Errorf("无效的调度类型")
	}
	action.Printf("✅ 调度: %s", schedule)

	// ── STEP 4: 任务类型专属 extra 配置（由已注册插件驱动） ──
	var extra interface{}
	if ui := taskui.Get(kind); ui != nil {
		if builder, ok := ui.(taskui.InteractiveExtraBuilder); ok {
			extra = builder.BuildExtra(promptAI)
			if extra == nil {
				if msg := builder.EmptyExtraMessage(); msg != "" {
					action.Println(msg)
				}
			}
		}
	}

	// ── STEP 5: 小组 (可选) ──────────────────────────────────
	var gid string
	if groupID != "" {
		gid = groupID
	} else if groupName != "" {
		stateArgs := map[string]string{"name": name, "kind": kind, "schedule": schedule, "group": groupName}
		var err error
		gid, err = cache.ResolveGroupIDInteractive(ctx, na, groupName, actID, "task create", stateArgs)
		if err != nil {
			return err
		}
	} else if !yes {
		gInput := promptAI("分配到小组 (可选)", "回车跳过", "")
		if gInput != "" {
			stateArgs := map[string]string{"name": name, "kind": kind, "schedule": schedule, "group": gInput}
			var err error
			gid, err = cache.ResolveGroupIDInteractive(ctx, na, gInput, actID, "task create", stateArgs)
			if err != nil {
				return err
			}
		}
	}
	if gid != "" {
		action.Printf("✅ 小组: %s", gid[:min(8, len(gid))])
	}

	// ── STEP 6: 地址 (可选) ──────────────────────────────────
	var lid string
	if locationID != "" {
		lid = locationID
	} else if locationName != "" {
		stateArgs := map[string]string{"name": name, "kind": kind, "schedule": schedule, "location": locationName}
		var err error
		lid, err = cache.ResolveLocationIDInteractive(ctx, na, locationName, actID, "task create", stateArgs)
		if err != nil {
			return err
		}
	} else if !yes {
		lInput := promptAI("关联地址 (可选)", "回车跳过", "")
		if lInput != "" {
			stateArgs := map[string]string{"name": name, "kind": kind, "schedule": schedule, "location": lInput}
			var err error
			lid, err = cache.ResolveLocationIDInteractive(ctx, na, lInput, actID, "task create", stateArgs)
			if err != nil {
				return err
			}
		}
	}
	if lid != "" {
		action.Printf("✅ 地址: %s", lid[:min(8, len(lid))])
	}

	// ── STEP 7: 完成时长 (可选) ──────────────────────────────
	var duration string
	if !yes {
		duration = promptAI("完成时长 (可选)", "如 2h / 30m / 1h30m，回车跳过", "")
	}
	if duration != "" {
		action.Printf("✅ 时长: %s", duration)
	}

	// ── STEP 8: 最终确认 (增强版) ────────────────────────────
	schedJSON, _ := json.MarshalIndent(schedData, "  ", "  ")
	if !yes {
		fmt.Println()
		fmt.Println("┌──────────────────────────────────────────────┐")
		action.Printf("│ 📋 确认任务摘要                                │")
		fmt.Println("│                                              │")
		fmt.Printf("│  名称:   %-36s │\n", truncateStr(name, 36))
		fmt.Printf("│  类型:   %-36s │\n", kindLabel(kind))
		fmt.Printf("│  调度:   %-36s │\n", schedule)
		schedLines := strings.Split(string(schedJSON), "\n")
		for _, line := range schedLines {
			fmt.Printf("│          %-36s │\n", truncateStr(line, 36))
		}
		if duration != "" {
			fmt.Printf("│  时长:   %-36s │\n", duration)
		}
		if gid != "" {
			fmt.Printf("│  小组:   %-36s │\n", gid[:min(8, len(gid))])
		}
		if lid != "" {
			fmt.Printf("│  地址:   %-36s │\n", lid[:min(8, len(lid))])
		}
		fmt.Println("│                                              │")

		// 展示任务类型专属 extra 摘要（由已注册插件驱动）
		if ui := taskui.Get(kind); ui != nil {
			if printer, ok := ui.(taskui.SummaryPrinter); ok {
				printer.PrintSummary(extra)
			}
		}

		fmt.Println("└──────────────────────────────────────────────┘")

		confirm := promptAI("确认创建?", "Y/n/s=改步骤/c=改检查项/q=取消", "y")
		switch strings.ToLower(confirm) {
		case "q", "quit", "exit":
			state.CleanupIfDone(actID)
			action.Println("已取消")
			return nil
		case "y", "yes", "":
			// proceed
		default:
			action.Println("已取消")
			return nil
		}
	}

	// ── STEP 9: 创建 ────────────────────────────────────────
	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         name,
			ScheduleType: schedule,
			ScheduleData: schedData,
			Duration:     duration,
			Kind:         kind,
			GroupID:      gid,
			LocationID:   lid,
		},
		Extra: extra,
	}

	t, err := na.CreateTask(ctx, req)
	if err != nil {
		return err
	}
	state.Delete(actID)

	action.Printf("✅ 任务已创建: %s (%s) [%s]", t.Name, t.ScheduleType, kind)
	return nil
}

// ─── AI-friendly prompt helper ────────────────────────────────────
// promptAI 输出统一格式: → QUESTION: <label> [default: <defaultVal>]
func promptAI(label, hint, defaultVal string) string {
	if defaultVal != "" {
		fmt.Printf("→ %s [default: %s]: ", label, defaultVal)
	} else if hint != "" {
		fmt.Printf("→ %s (%s): ", label, hint)
	} else {
		fmt.Printf("→ %s: ", label)
	}
	var input string
	fmt.Scanln(&input)
	input = strings.TrimSpace(input)
	if input == "" {
		return defaultVal
	}
	return input
}

// ─── buildScheduleData ────────────────────────────────────────────

func buildScheduleData(choice string) (scheduleType string, data map[string]interface{}) {
	data = make(map[string]interface{})
	switch choice {
	case "1", "daily":
		scheduleType = "daily"
		t := promptAI("时间", "HH:MM", "09:00")
		data["time"] = t
	case "2", "weekly":
		scheduleType = "weekly"
		t := promptAI("时间", "HH:MM", "09:00")
		data["time"] = t
		daysStr := promptAI("星期几", "1-7逗号分隔,1=周一", "1,3,5")
		var days []int
		for _, s := range strings.Split(daysStr, ",") {
			s = strings.TrimSpace(s)
			if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 7 {
				days = append(days, n)
			}
		}
		data["days"] = days
	case "3", "monthly":
		scheduleType = "monthly"
		t := promptAI("时间", "HH:MM", "09:00")
		data["time"] = t
		daysStr := promptAI("几号", "1-31逗号分隔", "1,15")
		var days []int
		for _, s := range strings.Split(daysStr, ",") {
			s = strings.TrimSpace(s)
			if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 31 {
				days = append(days, n)
			}
		}
		data["days"] = days
	case "4", "yearly":
		scheduleType = "yearly"
		t := promptAI("时间", "HH:MM", "09:00")
		data["time"] = t
		mStr := promptAI("月份", "1-12", "7")
		m, _ := strconv.Atoi(mStr)
		data["month"] = m
		dStr := promptAI("日期", "1-31", "6")
		d, _ := strconv.Atoi(dStr)
		data["day"] = d
	case "5", "interval":
		scheduleType = "interval"
		dStr := promptAI("间隔天数", "", "3")
		d, _ := strconv.Atoi(dStr)
		data["days"] = d
	case "6", "once":
		scheduleType = "once"
		dateStr := promptAI("日期", "YYYY-MM-DD", time.Now().Format("2006-01-02"))
		data["date"] = dateStr
		tStr := promptAI("时间", "HH:MM", "09:00")
		data["time"] = tStr
	default:
		return "", nil
	}
	return
}

// buildBranchTask 引导配置分支任务（可用类型来自 taskui 注册表）
func buildBranchTask(branchName string) map[string]interface{} {
	action.Println("        📋 分支任务配置:")

	// 任务名称
	taskName := promptAI("        任务名称", fmt.Sprintf("修复%s", branchName), fmt.Sprintf("处理%s", branchName))

	// 任务类型
	kind := selectKindUI("        任务类型:", "        选择类型", "          ", "1")
	var subExtra interface{}
	if ui := taskui.Get(kind); ui != nil {
		if builder, ok := ui.(taskui.NestedExtraBuilder); ok {
			subExtra = builder.BuildNestedExtra(promptAI)
		}
	}

	// 调度
	schedule, schedData := buildSimpleSchedule()

	task := map[string]interface{}{
		"name":          taskName,
		"kind":          kind,
		"schedule_type": schedule,
		"schedule_data": schedData,
	}

	result := map[string]interface{}{
		"task": task,
	}
	if subExtra != nil {
		result["extra"] = subExtra
	}
	return result
}

// selectKindUI renders registered task kinds and returns the selected kind.
func selectKindUI(title, promptLabel, indent, defaultChoice string) string {
	options := taskui.All()
	if len(options) == 0 {
		return ""
	}
	if title != "" {
		action.Println(title)
	}
	for i, opt := range options {
		action.Printf("%s%d. %s", indent, i+1, opt.MenuLabel())
	}
	choice := promptAI(promptLabel, fmt.Sprintf("1-%d", len(options)), defaultChoice)
	idx, err := strconv.Atoi(strings.TrimSpace(choice))
	if err != nil || idx < 1 || idx > len(options) {
		idx = 1
	}
	return options[idx-1].Kind()
}

// buildSimpleSchedule 引导配置简单调度（用于分支任务/链步骤）
func buildSimpleSchedule() (string, map[string]interface{}) {
	action.Println("        调度:")
	action.Println("          1. daily    2. weekly    3. once")
	c := promptAI("        选择", "1/2/3", "3")
	switch c {
	case "1":
		t := promptAI("        时间", "HH:MM", "09:00")
		return "daily", map[string]interface{}{"time": t}
	case "2":
		t := promptAI("        时间", "HH:MM", "09:00")
		ds := promptAI("        星期几", "1-7逗号分隔", "1,3,5")
		var days []int
		for _, s := range strings.Split(ds, ",") {
			s = strings.TrimSpace(s)
			if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 7 {
				days = append(days, n)
			}
		}
		return "weekly", map[string]interface{}{"time": t, "days": days}
	default:
		d := promptAI("        日期", "YYYY-MM-DD", time.Now().AddDate(0, 0, 1).Format("2006-01-02"))
		t := promptAI("        时间", "HH:MM", "09:00")
		return "once", map[string]interface{}{"date": d, "time": t}
	}
}

// ─── Label / icon helpers ─────────────────────────────────────────

func kindLabel(kind string) string {
	if ui := taskui.Get(kind); ui != nil {
		return ui.Label()
	}
	return kind
}

func kindIcon(kind string) string {
	if ui := taskui.Get(kind); ui != nil {
		return ui.Icon()
	}
	return "📌"
}

func truncateStr(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

// groupLabel returns a human-readable group label.
func groupLabel(name, id string) string {
	if name != "" {
		return fmt.Sprintf(" 小组: %s", name)
	}
	if id != "" {
		return fmt.Sprintf(" 小组: %s", id[:min(8, len(id))])
	}
	return ""
}

// locLabel returns a human-readable location label.
func locLabel(name, id string) string {
	if name != "" {
		return fmt.Sprintf(" 地址: %s", name)
	}
	if id != "" {
		return fmt.Sprintf(" 地址: %s", id[:min(8, len(id))])
	}
	return ""
}

func init() {
	// task create
	taskCreateCmd.Flags().String("name", "", "任务名称（快速模式必填）")
	taskCreateCmd.Flags().String("schedule", "", "调度类型: daily|weekly|monthly|yearly|interval|once")
	taskCreateCmd.Flags().String("data", "", "调度数据 JSON（见 --help 示例）")
	taskCreateCmd.Flags().String("group", "", "分配小组名称")
	taskCreateCmd.Flags().String("group-id", "", "分配小组ID（精确UUID，跳过名称解析）")
	taskCreateCmd.Flags().String("location", "", "分配地址名称")
	taskCreateCmd.Flags().String("location-id", "", "分配地址ID（精确UUID，跳过名称解析）")
	taskCreateCmd.Flags().String("duration", "", "完成时长，如 2h, 30m, 1h30m（可选）")
	taskCreateCmd.Flags().String("kind", "", "任务类型（由注册的 CLI 插件提供，空值进入引导选择）")
	taskCreateCmd.Flags().String("extra", "", "额外数据 JSON（链步骤/巡检项，快速模式使用）")
	taskCreateCmd.Flags().BoolP("yes", "y", false, "跳过确认提示（引导模式）")

	// task list
	taskListCmd.Flags().Bool("all", false, "显示全部任务（包括已归档和已禁用的）")

	// task info
	taskInfoCmd.Flags().String("name", "", "任务名称")
	taskInfoCmd.Flags().String("id", "", "任务ID（完整UUID或≥3位前缀）")

	// task update
	taskUpdateCmd.Flags().String("name", "", "要更新的任务名称")
	taskUpdateCmd.Flags().String("id", "", "要更新的任务ID（完整UUID或≥3位前缀）")
	taskUpdateCmd.Flags().String("new-name", "", "新的任务名称")
	taskUpdateCmd.Flags().String("schedule", "", "新的调度类型")
	taskUpdateCmd.Flags().String("data", "", "新的调度数据 JSON")
	taskUpdateCmd.Flags().String("duration", "", "新的完成时长，如 2h, 30m, 1h30m（可选）")
	taskUpdateCmd.Flags().String("group", "", "新的小组名称（传空字符串清除）")
	taskUpdateCmd.Flags().String("location", "", "新的地址名称（传空字符串清除）")

	// task delete
	taskDeleteCmd.Flags().String("name", "", "任务名称")
	taskDeleteCmd.Flags().String("id", "", "任务ID（完整UUID或≥3位前缀）")
	taskDeleteCmd.Flags().BoolP("yes", "y", false, "跳过确认提示")

	// task trigger
	taskTriggerCmd.Flags().String("name", "", "任务名称")
	taskTriggerCmd.Flags().String("id", "", "任务ID（完整UUID或≥3位前缀）")

	// task enable
	taskEnableCmd.Flags().String("name", "", "任务名称")
	taskEnableCmd.Flags().String("id", "", "任务ID（完整UUID或≥3位前缀）")

	// task disable
	taskDisableCmd.Flags().String("name", "", "任务名称")
	taskDisableCmd.Flags().String("id", "", "任务ID（完整UUID或≥3位前缀）")

	// task logs
	taskLogsCmd.Flags().String("name", "", "任务名称")
	taskLogsCmd.Flags().String("id", "", "任务ID（完整UUID或≥3位前缀）")
	taskLogsCmd.Flags().Int("limit", 20, "日志条数上限")
	taskLogsCmd.Flags().Bool("user", false, "仅显示用户操作日志")

	// task children
	taskChildrenCmd.Flags().String("name", "", "父任务名称")
	taskChildrenCmd.Flags().String("id", "", "父任务ID（完整UUID或≥3位前缀）")

	taskCmd.AddCommand(taskCreateCmd)
	taskCmd.AddCommand(taskListCmd)
	taskCmd.AddCommand(taskInfoCmd)
	taskCmd.AddCommand(taskUpdateCmd)
	taskCmd.AddCommand(taskDeleteCmd)
	taskCmd.AddCommand(taskEnableCmd)
	taskCmd.AddCommand(taskDisableCmd)
	taskCmd.AddCommand(taskTriggerCmd)
	taskCmd.AddCommand(taskLogsCmd)
	taskCmd.AddCommand(taskChildrenCmd)
}

// ─── Helpers ──────────────────────────────────────────────────────

// resolveTaskInput reads --name or --id flag (name takes priority) and returns a non-empty input.
func resolveTaskInput(cmd *cobra.Command) (string, error) {
	name, _ := cmd.Flags().GetString("name")
	if name != "" {
		return name, nil
	}
	id, _ := cmd.Flags().GetString("id")
	if id != "" {
		return id, nil
	}
	return "", fmt.Errorf("请指定 --name 或 --id")
}

func formatLastTodo(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02 15:04")
}
