package integration

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/bovinphang/jumpserver-agent-cli/internal/inspect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type invoke = func(context.Context, []string) map[string]any
type assetInput struct {
	Asset string `json:"asset"`
}
type taskInput struct {
	ID string `json:"task_id"`
}
type keywordInput struct {
	Keyword string `json:"keyword"`
}
type inspectInput struct {
	Asset   string `json:"asset"`
	Kind    string `json:"kind" jsonschema:"system cpu memory disk network service 或 all"`
	Service string `json:"service,omitempty"`
}
type execInput struct {
	Asset   string `json:"asset"`
	Command string `json:"command,omitempty"`
	Script  string `json:"script_text,omitempty"`
}

func registerTool[T any](s *mcp.Server, call invoke, name, desc string, build func(T) []string) {
	mcp.AddTool(s, &mcp.Tool{Name: "jsa_" + name, Description: desc}, func(ctx context.Context, _ *mcp.CallToolRequest, in T) (*mcp.CallToolResult, map[string]any, error) {
		args := build(in)
		if len(args) == 0 {
			return nil, nil, errors.New("无效的工具参数")
		}
		data := call(ctx, args)
		if data["status"] == "error" {
			// SDK 不会为 IsError 的响应自动序列化工具输出。
			raw, e := json.Marshal(data)
			if e != nil {
				return nil, nil, e
			}
			return &mcp.CallToolResult{IsError: true, StructuredContent: data, Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
		}
		return &mcp.CallToolResult{}, data, nil
	})
}

func positional(prefix, value string) []string {
	if strings.TrimSpace(value) == "" || strings.HasPrefix(value, "-") || strings.ContainsRune(value, 0) {
		return nil
	}
	return append(strings.Fields(prefix), value)
}

func server(call invoke) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "jsa", Version: "1"}, nil)
	for name, desc := range map[string]string{"auth_status": "查看登录状态", "assets_list": "列出资产", "sessions_list": "列出会话", "tasks_list": "列出任务"} {
		registerTool(s, call, name, desc, func(struct{}) []string { return strings.Split(name, "_") })
	}
	for name, desc := range map[string]string{"assets_get": "查询资产", "sessions_connect": "连接资产", "sessions_disconnect": "断开资产连接"} {
		registerTool(s, call, name, desc, func(in assetInput) []string { return positional(strings.ReplaceAll(name, "_", " "), in.Asset) })
	}
	for name, desc := range map[string]string{"tasks_status": "查询原任务，不重复执行", "tasks_cancel": "取消任务，无法撤销已执行的操作"} {
		registerTool(s, call, name, desc, func(in taskInput) []string { return positional(strings.ReplaceAll(name, "_", " "), in.ID) })
	}
	registerTool(s, call, "assets_search", "按关键字搜索资产", func(in keywordInput) []string { return positional("assets search", in.Keyword) })
	registerTool(s, call, "inspect", "执行预设只读巡检", func(in inspectInput) []string {
		if in.Kind != "all" && !slices.Contains(inspect.Kinds, in.Kind) {
			return nil
		}
		args := positional("inspect "+in.Kind, in.Asset)
		if args != nil && in.Service != "" {
			if in.Kind != "service" {
				return nil
			}
			args = append(args, "--service", in.Service)
		}
		return args
	})
	registerTool(s, call, "exec", "按授权执行命令或脚本，仅提供 command 或 script_text 之一", func(in execInput) []string {
		args := positional("exec", in.Asset)
		if args == nil || (in.Command == "") == (in.Script == "") {
			return nil
		}
		if in.Command != "" {
			return append(args, "--command", in.Command)
		}
		return append(args, "--script-text", in.Script)
	})
	return s
}
