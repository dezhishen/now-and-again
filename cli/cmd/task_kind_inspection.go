package cmd

import (
	"fmt"
	"strings"

	"github.com/dezhishen/now-and-again/cli/internal/action"
	"github.com/dezhishen/now-and-again/cli/internal/taskui"
)

type inspectionKindUI struct{}

func init() {
	taskui.Register(&inspectionKindUI{})
}

func (inspectionKindUI) Kind() string  { return "inspection" }
func (inspectionKindUI) Label() string { return "🔍 巡检 (inspection)" }
func (inspectionKindUI) MenuLabel() string {
	return "🔍 inspection — 巡检任务 (含检查项+分支+分支任务)"
}
func (inspectionKindUI) Icon() string { return "🔍" }
func (inspectionKindUI) Order() int   { return 1 }
func (inspectionKindUI) EmptyExtraMessage() string {
	return "⚠️  未配置检查项，将创建空巡检任务"
}

func (inspectionKindUI) BuildExtra(prompt taskui.PromptFunc) interface{} {
	return buildInspectionExtra(prompt)
}

func (inspectionKindUI) BuildNestedExtra(prompt taskui.PromptFunc) interface{} {
	return buildInspectionExtraSimple(prompt)
}

func (inspectionKindUI) PrintSummary(extra interface{}) {
	printInspectionSummary(extra)
}

func (inspectionKindUI) PrintInfo(extra map[string]interface{}) {
	printCheckItems(extra)
}

func buildInspectionExtra(prompt taskui.PromptFunc) interface{} {
	action.Println("")
	action.Println("🔍 巡检项配置")
	action.Println("   为每个检查项配置结果分支，不足/异常分支可自动创建任务")

	var items []map[string]interface{}
	for i := 1; ; i++ {
		itemName := prompt(fmt.Sprintf("检查项%d名称", i), "空行结束", "")
		if itemName == "" {
			if i == 1 {
				action.Println("   (跳过，不配置检查项)")
			}
			break
		}

		action.Printf("  📋 检查项: %s", itemName)
		action.Println("     配置结果分支 (逗号分隔多个结果):")

		branchesStr := prompt(fmt.Sprintf("    %s的结果选项", itemName), "逗号分隔", "正常,不足")
		var branches []map[string]interface{}
		branchNames := strings.Split(branchesStr, ",")
		for _, bn := range branchNames {
			bn = strings.TrimSpace(bn)
			if bn == "" {
				continue
			}

			action.Printf("      ── 分支 %q ──", bn)
			createTodoStr := prompt(fmt.Sprintf("      %q是否创建任务?", bn), "y/N", "n")
			createTodo := strings.ToLower(createTodoStr) == "y" || strings.ToLower(createTodoStr) == "yes"

			branch := map[string]interface{}{
				"name":        bn,
				"create_todo": createTodo,
			}

			if createTodo {
				branch["branch_task"] = buildBranchTask(bn)
			}
			branches = append(branches, branch)
		}

		item := map[string]interface{}{
			"name":     itemName,
			"branches": branches,
		}
		items = append(items, item)

		todoBranches := 0
		for _, b := range branches {
			if b["create_todo"].(bool) {
				todoBranches++
			}
		}
		action.Printf("  ✅ 检查项 %q: %d个分支, %d个创建任务", itemName, len(branches), todoBranches)
	}
	if len(items) == 0 {
		return nil
	}
	action.Printf("✅ 巡检项配置完成: %d 项", len(items))
	return map[string]interface{}{"check_items": items}
}

// buildInspectionExtraSimple 简化版巡检配置（链步骤内使用）
func buildInspectionExtraSimple(prompt taskui.PromptFunc) interface{} {
	action.Println("    🔍 子巡检项配置:")
	var items []map[string]interface{}
	for i := 1; i <= 5; i++ {
		itemName := prompt(fmt.Sprintf("    检查项%d名称", i), "空行跳过", "")
		if itemName == "" {
			break
		}

		branchesStr := prompt(fmt.Sprintf("    %q的结果选项", itemName), "逗号分隔", "合格,不合格")
		var branches []map[string]interface{}
		for _, bn := range strings.Split(branchesStr, ",") {
			bn = strings.TrimSpace(bn)
			if bn == "" {
				continue
			}
			createTodoStr := prompt(fmt.Sprintf("    %q是否创建任务?", bn), "y/N", "n")
			createTodo := strings.ToLower(createTodoStr) == "y" || strings.ToLower(createTodoStr) == "yes"

			branch := map[string]interface{}{
				"name":        bn,
				"create_todo": createTodo,
			}
			if createTodo {
				branch["branch_task"] = buildBranchTask(bn)
			}
			branches = append(branches, branch)
		}
		items = append(items, map[string]interface{}{
			"name":     itemName,
			"branches": branches,
		})
	}
	if len(items) == 0 {
		return nil
	}
	return map[string]interface{}{"check_items": items}
}

// printCheckItems displays inspection check items from extra data.
func printCheckItems(extra map[string]interface{}) {
	itemsRaw, ok := extra["check_items"]
	if !ok {
		return
	}
	items, ok := itemsRaw.([]interface{})
	if !ok || len(items) == 0 {
		return
	}

	fmt.Printf("\n🔍 巡检项目 (%d):\n", len(items))
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	for i, ci := range items {
		item, ok := ci.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := item["name"].(string)
		fmt.Printf("  %d. %s\n", i+1, name)

		branchesRaw, ok := item["branches"]
		if !ok {
			continue
		}
		branches, ok := branchesRaw.([]interface{})
		if !ok {
			continue
		}
		for _, b := range branches {
			branch, ok := b.(map[string]interface{})
			if !ok {
				continue
			}
			bName, _ := branch["name"].(string)
			createTodo, _ := branch["create_todo"].(bool)
			mark := "  "
			if createTodo {
				mark = "📋"
			}
			fmt.Printf("     %s %s", mark, bName)
			if createTodo {
				if bt, ok := branch["branch_task"].(map[string]interface{}); ok {
					if btTask, ok := bt["task"].(map[string]interface{}); ok {
						if tname, ok := btTask["name"].(string); ok {
							fmt.Printf(" → 创建任务: %s", tname)
						}
					}
				}
			}
			fmt.Println()
		}
	}
	fmt.Println()
}

func printInspectionSummary(extra interface{}) {
	if extra == nil {
		return
	}
	em, ok := extra.(map[string]interface{})
	if !ok {
		return
	}
	itemsRaw, ok := em["check_items"]
	if !ok {
		return
	}
	items, ok := itemsRaw.([]interface{})
	if !ok || len(items) == 0 {
		return
	}
	fmt.Printf("│  检查项 (%d):                                    │\n", len(items))
	for _, ci := range items {
		item, ok := ci.(map[string]interface{})
		if !ok {
			continue
		}
		in, _ := item["name"].(string)
		fmt.Printf("│    📋 %-37s │\n", truncateStr(in, 37))
		branches, _ := item["branches"].([]interface{})
		for _, b := range branches {
			br, ok := b.(map[string]interface{})
			if !ok {
				continue
			}
			bn, _ := br["name"].(string)
			ct, _ := br["create_todo"].(bool)
			if ct {
				bt, _ := br["branch_task"].(map[string]interface{})
				tn := ""
				if btt, ok := bt["task"].(map[string]interface{}); ok {
					tn, _ = btt["name"].(string)
				}
				if tn != "" {
					fmt.Printf("│      %s → 📋 %-31s │\n", truncateStr(bn, 6), truncateStr(tn, 31))
				} else {
					fmt.Printf("│      %s → 📋 (创建任务)%-22s │\n", truncateStr(bn, 6), "")
				}
			} else {
				fmt.Printf("│      %s (无任务)%-29s │\n", truncateStr(bn, 8), "")
			}
		}
	}
}
