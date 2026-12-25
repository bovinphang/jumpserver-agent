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
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	t.Setenv("CODEX_HOME", filepath.Join(dir, ".codex"))
	t.Setenv("SSH_AUTH_SOCK", "")
	cfg := filepath.Join(dir, "config.yaml")
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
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
	call(0, "init", "--gateway", "127.0.0.1", "--port", "2222", "--username", "test", "--url", "https://127.0.0.1:1", "--org-id", "test", "--auth", "token", "--known-hosts", "known_hosts", "--id", "demo", "--name", "测试 主机", "--address", "10.0.0.1", "--account", "demo", "--ssh-auth", "password")
	call(0, "daemon", "status")
	call(0, "daemon", "restart")
	call(0, "daemon", "start")
	call(0, "doctor", "--check-storage")
	call(0, "doctor")
	call(0, "auth", "status")
	call(3, "assets", "sync")
	call(4, "ssh", "trust")
	call(0, "policy", "list")
	call(4, "policy", "reset", "demo")
	call(0, "sessions", "list")
	call(0, "sessions", "status", "demo")
	call(0, "sessions", "disconnect", "demo")
	if call(0, "policy", "get", "demo")["data"] != "readonly" {
		t.Fatal("默认权限")
	}
	call(4, "policy", "set", "demo", "full")
	call(4, "exec", "demo", "--command", "hostname")
	call(6, "inspect", "disk", "demo")
	if len(call(0, "tasks", "list")["data"].([]any)) != 1 {
		t.Fatal("任务未记录")
	}
	rows := call(0, "tasks", "list")["data"].([]any)
	task := rows[0].(map[string]any)["task_id"].(string)
	for _, op := range []string{"logs", "status", "resume"} {
		call(0, "tasks", op, task)
	}
	call(5, "tasks", "cancel", "missing")
	call(6, "sessions", "connect", "demo")
	call(5, "inspect", "cpu", "missing", "missing", "other")
	call(4, "exec", "demo", "--sudo", "--script-text", "true")
	path := filepath.Join(dir, "test script.sh")
	if err := os.WriteFile(path, []byte("true"), 0600); err != nil {
		t.Fatal(err)
	}
	call(4, "exec", "demo", "--script", path)
	call(0, "init", "--ssh", "ssh -p 2222 demo@127.0.0.1", "--id", "extra", "--address", "10.0.0.2", "--account", "demo")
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
