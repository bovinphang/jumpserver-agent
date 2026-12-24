package integration

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/bovinphang/jumpserver-agent-cli/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

func Register(root *cobra.Command, call invoke) {
	for _, kind := range []string{"skills", "mcp"} {
		group := &cobra.Command{Use: kind, Short: "管理 Agent 接入"}
		root.AddCommand(group)
		ops := []string{"list", "install", "update", "uninstall"}
		if kind == "mcp" {
			ops = []string{"install", "uninstall", "status"}
			group.AddCommand(&cobra.Command{Use: "serve", Short: "通过标准输入输出提供 MCP 服务", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
				return server(call).Run(cmd.Context(), &mcp.StdioTransport{})
			}})
		}
		for _, op := range ops {
			var client, agent string
			var apply bool
			cmd := &cobra.Command{Use: op, Short: "查看状态或预览改动，使用 --apply 写入", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
				if client != "" && agent != "" && client != agent {
					return errors.New("--client 与 --agent 不一致")
				}
				if client == "" {
					client = agent
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				if op == "list" && client == "" {
					entries, err := skills.Files.ReadDir(".")
					if err != nil {
						return err
					}
					var names []string
					for _, entry := range entries {
						names = append(names, entry.Name())
					}
					return enc.Encode(names)
				}
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				items, err := manage(home, client, kind, op, apply)
				if err != nil {
					return err
				}
				return enc.Encode(items)
			}}
			cmd.Flags().StringVar(&client, "client", "", "codex、claude、cursor 或 openclaw")
			cmd.Flags().StringVar(&agent, "agent", "", "--client 的别名")
			if op != "list" && op != "status" {
				cmd.Flags().BoolVar(&apply, "apply", false, "应用预览的更改")
			}
			group.AddCommand(cmd)
		}
	}
}
