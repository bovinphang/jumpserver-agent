package integration

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClients(t *testing.T) {
	for _, client := range []string{"codex", "claude", "cursor", "openclaw"} {
		t.Run(client, func(t *testing.T) {
			t.Setenv("CODEX_HOME", "")
			home := t.TempDir()
			p := paths(home, client)
			os.MkdirAll(filepath.Dir(p.config), 0700)
			original := "{\"existing\": 12345678901234567890}"
			if client == "codex" {
				original = "# keep\nmodel='test'"
			}
			os.WriteFile(p.config, []byte(original), 0600)
			for _, kind := range []string{"skills", "mcp"} {
				run := func(op string, apply bool) []change {
					t.Helper()
					c, err := manage(home, client, kind, op, apply)
					if err != nil {
						t.Fatal(err)
					}
					return c
				}
				changes := run("install", false)
				if kind == "skills" && len(changes) != 6 {
					t.Fatal(changes)
				}
				for _, item := range run("install", true) {
					if item.Action != "install" {
						t.Fatal(item)
					}
				}
				for _, item := range run("install", true) {
					if item.Action != "unchanged" {
						t.Fatal(item)
					}
				}
				run("uninstall", true)
				data, _ := os.ReadFile(p.config)
				if !strings.Contains(string(data), strings.TrimPrefix(strings.TrimSuffix(original, "}"), "{")) && !strings.Contains(string(data), "12345678901234567890") {
					t.Fatal(string(data))
				}
				if strings.Contains(string(data), "jsa") {
					t.Fatal(string(data))
				}
			}
		})
	}
}
func TestMCP(t *testing.T) {
	ctx := t.Context()
	var received []string
	s := server(func(_ context.Context, args []string) map[string]any {
		received = args
		return map[string]any{"status": "pending", "ok": false, "code": "MFA_REQUIRED"}
	})
	a, b := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	list, err := cs.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 12 {
		t.Fatal(list, err)
	}
	r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "jsa_inspect", Arguments: map[string]any{"asset": "web", "kind": "disk"}})
	if err != nil || r.IsError || !slices.Equal(received, []string{"inspect", "disk", "web"}) || r.StructuredContent.(map[string]any)["code"] != "MFA_REQUIRED" {
		t.Fatal(r, err, received)
	}
	_, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "jsa_assets_get", Arguments: map[string]any{"asset": "--config=x"}})
	if len(received) != 3 {
		t.Fatal("参数注入")
	}
}
