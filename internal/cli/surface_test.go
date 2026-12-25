package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestCommandSurface(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "CODEX_HOME"} {
		t.Setenv(key, home)
	}
	root := (&app{ctx: t.Context(), err: io.Discard}).root()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		for _, child := range c.Commands() {
			walk(child)
		}
		if c.HasSubCommands() || !c.Runnable() {
			return
		}
		path := strings.Fields(c.CommandPath())[1:]
		var flags []string
		// Validate each flag independently, without executing commands with side effects.
		samples := map[string]string{"bool": "true", "int": "2222", "string": "demo", "stringSlice": "a,b", "duration": "2s"}
		check := func(f *pflag.Flag) {
			value, ok := samples[f.Value.Type()]
			if !ok || c.ParseFlags([]string{"--" + f.Name + "=" + value}) != nil || !c.Flags().Changed(f.Name) {
				t.Errorf("%v --%s", path, f.Name)
			}
		}
		root.PersistentFlags().VisitAll(check)
		if c.Args != nil {
			n := strings.Count(strings.Split(c.Use, "[")[0], "<")
			args := make([]string, n)
			if err := c.ValidateArgs(args); err != nil {
				t.Errorf("%v %v", path, err)
			}
			if n > 0 && c.ValidateArgs(args[:n-1]) == nil {
				t.Errorf("%v 缺失位置参数", path)
			}
		}

		c.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
			flags = append(flags, "--"+f.Name)
			check(f)
			if f.Value.Type() == "bool" && f.Value.Set("invalid") == nil {
				t.Errorf("%s %s", path, f.Name)
			}
		})
		t.Logf("清单 %s | %s", c.UseLine(), strings.Join(flags, ", "))
		for _, last := range []string{"--help", "--invalid-jsa-flag"} {
			var out, stderr bytes.Buffer
			args := append([]string{"--config", filepath.Join(home, "config.yaml"), "--no-color", "--non-interactive"}, path...)
			code := Run(t.Context(), append(args, last), "test", &out, &stderr)
			if last == "--help" && (code != 0 || out.Len() == 0) || last != "--help" && code != 2 {
				t.Errorf("%v %s: %d %s", path, last, code, stderr.String())
			}
		}
	}
	walk(root)
}

func TestParameterErrors(t *testing.T) {
	home := t.TempDir()
	for _, args := range [][]string{
		{"unknown"}, {"help", "missing"}, {"help", "assets", "unknown"}, {"assets", "unknown"}, {"completion", "unknown"}, {"version", "extra"},
		{"tasks", "status", ""}, {"policy", "set", "a", "invalid"}, {"inspect", "all", "a", "--service="},
		{"inspect", "service", "a"}, {"init", "--gateway", "host", "--ssh-auth", "agent"},
		{"init", "--gateway", "h", "--ssh", "ssh x@h"}, {"init", "--port", "22", "--ssh", "ssh x@h"},
		{"update", "--check", "--force", "--sync-only"}, {"update", "--skills-layout=", "--sync-only"},
		{"exec", "a", "--script-text", "   "}, {"exec", "a", "--script", "missing"}, {"exec", "a"},
		{"version", "--timeout", "-1s"}, {"version", "--timeout", "x"}, {"assets", "get"},
		{"mcp", "install", "--agent", "codex", "--client", "cursor"},
	} {
		var out, stderr bytes.Buffer
		code := Run(t.Context(), append([]string{"--json", "--config", filepath.Join(home, "config.yaml")}, args...), "test", &out, &stderr)
		if code != 2 || !json.Valid(out.Bytes()) {
			t.Errorf("%q: %d %s %s", args, code, out.String(), stderr.String())
		}
	}
}

func TestClientCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	run := inventoryRunner(t)
	for _, client := range []string{"codex", "claude", "cursor", "openclaw"} {
		for _, group := range []string{"skills", "mcp"} {
			run(0, group, "install", "--client", client)
			run(0, group, "install", "--agent", client, "--apply")
			if group == "skills" {
				run(0, group, "list", "--agent", client)
				run(0, group, "update", "--client", client, "--apply")
			} else {
				run(0, group, "status", "--client", client)
			}
			run(0, group, "uninstall", "--client", client, "--apply")
		}
	}
}

func TestOutputAndCompletion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	for _, shell := range []string{"bash", "fish", "zsh", "powershell"} {
		var out, err bytes.Buffer
		if Run(t.Context(), []string{"completion", shell, "--no-descriptions"}, "test", &out, &err) != 0 || !strings.Contains(out.String(), "jsa") {
			t.Fatal(shell, err.String())
		}
	}
	var out, err bytes.Buffer
	run := func(args ...string) int { out.Reset(); err.Reset(); return Run(t.Context(), args, "test", &out, &err) }
	if run("assets", "add", "a", "--address", "10.0.0.1", "--account", "demo", "--auth", "password", "--route", "route") != 0 {
		t.Fatal(err.String())
	}
	if run("assets", "edit", "a", "--name", "demo", "--account", "ops", "--tags", "one,two", "--route", "other") != 0 {
		t.Fatal(err.String())
	}
	if run("assets", "list", "--verbose", "--quiet", "--no-color") != 0 || strings.TrimSpace(out.String()) != "a" || !strings.Contains(err.String(), "exit 0") {
		t.Fatal(out.String(), err.String())
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if Run(ctx, []string{"daemon", "status", "--timeout", "1s"}, "test", &out, &err) != 8 {
		t.Fatal(out.String(), err.String())
	}
	a := &app{ctx: t.Context(), err: io.Discard}
	before := time.Now()
	res, _ := a.execute([]string{"version", "--timeout", "2s"})
	deadline, ok := a.ctx.Deadline()
	if !res.OK || !ok || deadline.Before(before.Add(2*time.Second)) || deadline.After(time.Now().Add(2*time.Second)) {
		t.Fatal("调用截止时间未生效")
	}
	if run("help", "assets") != 0 || !strings.Contains(out.String(), "search") {
		t.Fatal(out.String())
	}
}
