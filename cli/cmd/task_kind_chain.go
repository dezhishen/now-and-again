package cmd

import (
	"fmt"

	"github.com/dezhishen/now-and-again/backend/pkg/taskkind"
	"github.com/dezhishen/now-and-again/cli/internal/action"
	"github.com/dezhishen/now-and-again/cli/internal/taskui"
)

type chainKindUI struct{}

func init() {
	taskui.Register(&chainKindUI{})
}

func (chainKindUI) Kind() string  { return "chain" }
func (chainKindUI) Label() string { return "🔗 任务链 (chain)" }
func (chainKindUI) MenuLabel() string {
	return "🔗 chain      — 任务链 (多步骤，每步可独立配置)"
}
func (chainKindUI) Icon() string { return "🔗" }
func (chainKindUI) Order() int   { return 2 }
func (chainKindUI) EmptyExtraMessage() string {
	return "⚠️  未配置步骤，将创建空任务链"
}

func (chainKindUI) BuildExtra(prompt taskui.PromptFunc) interface{} {
	return buildChainExtra(prompt)
}

func (chainKindUI) BuildNestedExtra(prompt taskui.PromptFunc) interface{} {
	return buildChainExtraSimple(prompt)
}

func (chainKindUI) PrintSummary(extra interface{}) {
	printChainSummary(extra)
}

func (chainKindUI) PrintInfo(extra map[string]interface{}) {
	printChainSteps(extra)
}

func buildChainExtra(prompt taskui.PromptFunc) interface{} {
	action.Println("")
	action.Println("🔗 任务链步骤配置")
	action.Println("   每步可独立设置类型和调度，链式执行")

	var steps []map[string]interface{}
	for i := 1; ; i++ {
		action.Println("")
		stepName := prompt(fmt.Sprintf("步骤%d名称", i), "空行结束", "")
		if stepName == "" {
			if i == 1 {
				action.Println("   (跳过，不配置步骤)")
			}
			break
		}

		// 简化交互: 用编号选择类型（由注册的 taskui 插件驱动）
		stepKind := selectKindUI("  步骤类型:", "  选择类型", "    ", "1")
		var stepExtra interface{}
		if ui := taskui.Get(stepKind); ui != nil {
			if builder, ok := ui.(taskui.NestedExtraBuilder); ok {
				stepExtra = builder.BuildNestedExtra(prompt)
			}
		}

		// 步骤调度
		schedule, schedData := buildSimpleSchedule()

		step := map[string]interface{}{
			"name":          stepName,
			"kind":          stepKind,
			"schedule_type": schedule,
			"schedule_data": schedData,
		}
		if stepExtra != nil {
			step["extra"] = stepExtra
		}

		steps = append(steps, step)
		action.Printf("  ✅ 步骤%d: %s %s (%s)", i, kindIcon(stepKind), stepName, schedule)
	}
	if len(steps) == 0 {
		return nil
	}
	action.Printf("✅ 任务链配置完成: %d 步", len(steps))
	return map[string]interface{}{"steps": steps}
}

// buildChainExtraSimple 简化版任务链配置（分支任务内使用）
func buildChainExtraSimple(prompt taskui.PromptFunc) interface{} {
	action.Println("    🔗 子任务链步骤:")
	var steps []map[string]interface{}
	for i := 1; i <= 10; i++ {
		stepName := prompt(fmt.Sprintf("    子步骤%d名称", i), "空行结束", "")
		if stepName == "" {
			break
		}
		stepKind := selectKindUI("", "    类型", "    ", "1")
		steps = append(steps, map[string]interface{}{
			"name": stepName,
			"kind": stepKind,
		})
	}
	if len(steps) == 0 {
		return nil
	}
	return map[string]interface{}{"steps": steps}
}

// printChainSteps displays chain step details from extra data.
func printChainSteps(extra map[string]interface{}) {
	stepsRaw, ok := extra["steps"]
	if !ok {
		return
	}
	steps, ok := stepsRaw.([]interface{})
	if !ok || len(steps) == 0 {
		return
	}

	fmt.Printf("\n🔗 任务链步骤 (%d):\n", len(steps))
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	for i, s := range steps {
		step, ok := s.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := step["name"].(string)
		kind, _ := step["kind"].(string)
		if kind == "" {
			kind = taskkind.DefaultKind
		}
		fmt.Printf("  %d. %s %s  [%s]\n", i+1, kindIcon(kind), name, kind)
	}
	fmt.Println()
}

func printChainSummary(extra interface{}) {
	if extra == nil {
		return
	}
	em, ok := extra.(map[string]interface{})
	if !ok {
		return
	}
	stepsRaw, ok := em["steps"]
	if !ok {
		return
	}
	steps, ok := stepsRaw.([]interface{})
	if !ok || len(steps) == 0 {
		return
	}
	fmt.Printf("│  步骤 (%d):                                     │\n", len(steps))
	for i, s := range steps {
		step, ok := s.(map[string]interface{})
		if !ok {
			continue
		}
		sn, _ := step["name"].(string)
		sk, _ := step["kind"].(string)
		if sk == "" {
			sk = taskkind.DefaultKind
		}
		st, _ := step["schedule_type"].(string)
		fmt.Printf("│    %d. %s %-31s │\n", i+1, kindIcon(sk), truncateStr(sn, 28))
		if st != "" {
			fmt.Printf("│       调度: %-33s │\n", truncateStr(st, 33))
		}
	}
}
