package integration_test

import (
	"context"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestAcceptance(t *testing.T) {
	dir, e := os.MkdirTemp("", "jsa-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "jsa")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, "../../cmd/jsa")
	if b, e := build.CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	cfg := filepath.Join(dir, "config.yaml")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	call := func(code int, args ...string) map[string]any {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, append([]string{"--config", cfg, "--json"}, args...)...)
		raw, err := cmd.Output()
		var data map[string]any
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || json.Unmarshal(raw, &data) != nil {
			t.Fatalf("%v %v %s", args, err, raw)
		}
		return data
	}
	defer call(0, "daemon", "stop")
	call(0, "init", "--gateway", "127.0.0.1", "--id", "demo", "--address", "10.0.0.1", "--account", "demo")
	if call(0, "policy", "get", "demo")["data"] != "readonly" {
		t.Fatal("默认权限")
	}
	call(4, "policy", "set", "demo", "full")
	call(4, "exec", "demo", "--command", "hostname")
	call(6, "inspect", "disk", "demo")
	if len(call(0, "tasks", "list")["data"].([]any)) != 1 {
		t.Fatal("任务未记录")
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "jsa-test", Version: "1"}, nil)
	session, e := client.Connect(ctx, &mcp.CommandTransport{Command: exec.CommandContext(ctx, bin, "--config", cfg, "mcp", "serve")}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer session.Close()
	tools, e := session.ListTools(ctx, nil)
	if e != nil || len(tools.Tools) != 12 {
		t.Fatal(e)
	}
	r, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "jsa_exec", Arguments: map[string]any{"asset": "demo", "command": "hostname"}})
	if e != nil || !r.IsError || r.StructuredContent.(map[string]any)["code"] != "POLICY_DENIED" {
		t.Fatal(e, r)
	}
	if e = os.WriteFile(filepath.Join(dir, "assets.yaml"), []byte("version: 99"), 0600); e != nil {
		t.Fatal(e)
	}
	call(2, "doctor", "--check-storage")
}
