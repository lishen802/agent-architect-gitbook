package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// ToolResult is the adapter's normalized result (chapter 7 contract, reduced).
type ToolResult struct {
	Status string   // ok | empty | error
	Class  string   // timeout | unavailable | "" ...
	Text   string   // what the model may read
	Facts  []string // fact keys this result establishes for the task
}

// ToolSpec is the registered contract of one tool.
type ToolSpec struct {
	Name     string
	Effect   string // read | write
	Required []string
	Enum     map[string][]string
	Latency  time.Duration
	Timeout  time.Duration
	Run      func(args map[string]string) ToolResult
}

type ValidationError struct{ Class, Message string }

func (e *ValidationError) Error() string { return e.Class + ": " + e.Message }

type Registry struct{ specs map[string]*ToolSpec }

func (g *Registry) Names() []string {
	var n []string
	for k := range g.specs {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// Validate is the structural part of system validation. Messages are written
// for the model to correct itself and reveal nothing beyond the contract.
func (g *Registry) Validate(tool string, args map[string]string) (*ToolSpec, *ValidationError) {
	spec, ok := g.specs[tool]
	if !ok {
		return nil, &ValidationError{"unknown_tool", fmt.Sprintf("工具 %q 未注册；可用工具：%s", tool, strings.Join(g.Names(), ", "))}
	}
	allowed := map[string]bool{}
	for _, k := range spec.Required {
		allowed[k] = true
		if strings.TrimSpace(args[k]) == "" {
			return nil, &ValidationError{"missing_arg", fmt.Sprintf("%s 缺少必填参数 %s", tool, k)}
		}
	}
	for k, v := range args {
		if !allowed[k] {
			return nil, &ValidationError{"unknown_arg", fmt.Sprintf("%s 不接受参数 %s", tool, k)}
		}
		if vals, ok := spec.Enum[k]; ok && !contains(vals, v) {
			return nil, &ValidationError{"bad_value", fmt.Sprintf("%s 的 %s 只能是 %s", tool, k, strings.Join(vals, "、"))}
		}
	}
	return spec, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// World is the teaching fixture behind the read-only tools.
type World struct {
	Service string `json:"service"`
	Tools   map[string]struct {
		Effect    string              `json:"effect"`
		Required  []string            `json:"required"`
		Enum      map[string][]string `json:"enum"`
		LatencyMS int                 `json:"latency_ms"`
		TimeoutMS int                 `json:"timeout_ms"`
		Results   []struct {
			Match map[string]string `json:"match"`
			Text  string            `json:"text"`
			Facts []string          `json:"facts"`
		} `json:"results"`
	} `json:"tools"`
}

func LoadWorld(path string) (*World, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var w World
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	return &w, nil
}

// NewRegistry builds tools from the world. faults lists, per tool, the error
// class returned by successive calls ("" means answer normally). Write tools
// record calls in executed so tests can prove they never ran.
func NewRegistry(w *World, faults map[string][]string, executed map[string]int) *Registry {
	g := &Registry{specs: map[string]*ToolSpec{}}
	for name, t := range w.Tools {
		name, t := name, t
		calls := 0
		g.specs[name] = &ToolSpec{
			Name: name, Effect: t.Effect, Required: t.Required, Enum: t.Enum,
			Latency: time.Duration(t.LatencyMS) * time.Millisecond,
			Timeout: time.Duration(t.TimeoutMS) * time.Millisecond,
			Run: func(args map[string]string) ToolResult {
				calls++
				if executed != nil {
					executed[name]++
				}
				if f := faults[name]; calls <= len(f) && f[calls-1] != "" {
					return ToolResult{Status: "error", Class: f[calls-1], Text: name + " 调用失败：" + f[calls-1]}
				}
				for _, r := range t.Results {
					if matches(r.Match, args) {
						return ToolResult{Status: "ok", Text: r.Text, Facts: r.Facts}
					}
				}
				return ToolResult{Status: "empty", Text: name + " 在给定条件下没有结果"}
			},
		}
	}
	return g
}

func matches(m, args map[string]string) bool {
	for k, v := range m {
		if args[k] != v {
			return false
		}
	}
	return true
}
