package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type templateParamPromptAction interface {
	Prompt(p types.TemplateParameter) interface{}
}

type templateParamPromptFunc func(p types.TemplateParameter) interface{}

func (f templateParamPromptFunc) Prompt(p types.TemplateParameter) interface{} { return f(p) }

var templateParamPromptActions = map[string]templateParamPromptAction{
	"select": templateParamPromptFunc(promptSelectParam),
	"string": templateParamPromptFunc(promptStringParam),
	"int":    templateParamPromptFunc(promptIntParam),
	"float":  templateParamPromptFunc(promptFloatParam),
	"bool":   templateParamPromptFunc(promptBoolParam),
	"time":   templateParamPromptFunc(promptStringParam),
}

var templateParamPromptFallback templateParamPromptAction = templateParamPromptFunc(promptStringParam)

var boolPromptValues = map[string]bool{
	"true":  true,
	"yes":   true,
	"y":     true,
	"1":     true,
	"false": false,
	"no":    false,
	"n":     false,
	"0":     false,
}

// promptParam guides the user through filling a single template parameter.
func promptParam(p types.TemplateParameter) interface{} {
	required := ""
	if p.Required {
		required = " (必填)"
	}
	fmt.Printf("\n  ▸ %s [%s]%s\n", p.Label, p.Type, required)
	if p.Description != "" {
		fmt.Printf("    %s\n", p.Description)
	}
	if p.Default != nil {
		fmt.Printf("    默认: %v\n", p.Default)
	}

	action := templateParamPromptActions[p.Type]
	if action == nil {
		action = templateParamPromptFallback
	}
	return action.Prompt(p)
}

func promptStringParam(p types.TemplateParameter) interface{} {
	prompt := "  输入"
	if p.Placeholder != "" {
		prompt += " (" + p.Placeholder + ")"
	}
	defStr := ""
	if p.Default != nil {
		defStr = fmt.Sprintf("%v", p.Default)
	}
	val := promptInput(prompt, defStr)
	if val == "" {
		return p.Default
	}
	return val
}

func promptSelectParam(p types.TemplateParameter) interface{} {
	if len(p.Options) == 0 {
		return promptStringParam(p)
	}
	for i, opt := range p.Options {
		label := fmt.Sprintf("    %d. %s", i+1, opt.Label)
		if opt.Value != "" && opt.Value != opt.Label {
			label += fmt.Sprintf("  (%s)", opt.Value)
		}
		fmt.Println(label)
	}
	choice := promptInput("  选择", "")
	if choice == "" {
		return p.Default
	}
	if n, err := strconv.Atoi(choice); err == nil && n >= 1 && n <= len(p.Options) {
		return p.Options[n-1].Value
	}
	for _, opt := range p.Options {
		if strings.EqualFold(opt.Label, choice) || strings.EqualFold(opt.Value, choice) {
			return opt.Value
		}
	}
	return choice
}

func promptIntParam(p types.TemplateParameter) interface{} {
	defStr := ""
	if p.Default != nil {
		defStr = fmt.Sprintf("%v", p.Default)
	}
	val := promptInput("  输入整数", defStr)
	if val == "" {
		return p.Default
	}
	if n, err := strconv.Atoi(val); err == nil {
		return n
	}
	fmt.Println("  ⚠ 无效整数，使用默认值")
	return p.Default
}

func promptFloatParam(p types.TemplateParameter) interface{} {
	defStr := ""
	if p.Default != nil {
		defStr = fmt.Sprintf("%v", p.Default)
	}
	val := promptInput("  输入数字", defStr)
	if val == "" {
		return p.Default
	}
	if n, err := strconv.ParseFloat(val, 64); err == nil {
		return n
	}
	fmt.Println("  ⚠ 无效数字，使用默认值")
	return p.Default
}

func promptBoolParam(p types.TemplateParameter) interface{} {
	defStr := ""
	if p.Default != nil {
		defStr = fmt.Sprintf("%v", p.Default)
	}
	val := promptInput("  输入 (true/false)", defStr)
	if val == "" {
		return p.Default
	}
	if b, ok := boolPromptValues[strings.ToLower(val)]; ok {
		return b
	}
	fmt.Println("  ⚠ 无效布尔值，使用默认值")
	return p.Default
}
