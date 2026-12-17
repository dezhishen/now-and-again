package cmd

import "github.com/dezhishen/now-and-again/cli/internal/taskui"

type simpleKindUI struct{}

func init() {
	taskui.RegisterDefault(&simpleKindUI{})
}

func (simpleKindUI) Kind() string      { return "simple" }
func (simpleKindUI) Label() string     { return "📌 简单 (simple)" }
func (simpleKindUI) MenuLabel() string { return "📌 simple     — 简单定时任务" }
func (simpleKindUI) Icon() string      { return "📌" }
func (simpleKindUI) Order() int        { return 0 }
