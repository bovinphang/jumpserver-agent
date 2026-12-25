package cli

import (
	"fmt"
	"github.com/bovinphang/jumpserver-agent-cli/internal/daemon"
	"github.com/bovinphang/jumpserver-agent-cli/internal/inspect"
	"github.com/spf13/cobra"
	"os"
	"strings"
	"sync"
	"time"
)

func (a *app) operations(root *cobra.Command) {
	group := func(name, desc string) *cobra.Command {
		c := &cobra.Command{Use: name, Short: desc}
		root.AddCommand(c)
		return c
	}
	d := group("daemon", "管理当前用户的后台进程")
	for _, op := range []string{"start", "stop", "restart", "status", "serve"} {
		c := a.add(d, op, cobra.NoArgs, func(_ *cobra.Command, _ []string) daemon.Result {
			if op == "serve" {
				if e := daemon.Serve(a.cfg); e != nil {
					return daemon.Fail("INTERNAL_ERROR", e.Error())
				}
				return daemon.Success(nil)
			}
			if op == "restart" {
				if r := a.call(daemon.Request{Op: "stop"}); !r.OK {
					return r
				}
				time.Sleep(250 * time.Millisecond)
				return a.call(daemon.Request{Op: "start"})
			}
			return a.call(daemon.Request{Op: op})
		})
		c.Hidden = op == "serve"
	}
	s := group("sessions", "连接或断开资产")
	a.add(s, "list", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.call(daemon.Request{Op: "sessions"}) })
	for name, op := range map[string]string{"status": "session", "connect": "connect", "disconnect": "disconnect"} {
		a.add(s, name+" <资产>", cobra.ExactArgs(1), func(_ *cobra.Command, x []string) daemon.Result { return a.call(daemon.Request{Op: op, Asset: x[0]}) })
	}
	t := group("tasks", "查询、接手或取消任务")
	a.add(t, "list", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.call(daemon.Request{Op: "tasks"}) })
	for name, op := range map[string]string{"status": "tasks", "cancel": "cancel", "resume": "resume", "logs": "logs"} {
		a.add(t, name+" <任务ID>", cobra.ExactArgs(1), func(_ *cobra.Command, x []string) daemon.Result {
			if strings.TrimSpace(x[0]) == "" {
				return daemon.Fail("INVALID_CONFIG", "任务 ID 不能为空")
			}
			r := a.call(daemon.Request{Op: op, ID: x[0]})
			if op == "resume" && a.interactive {
				if data, ok := r.Data.(map[string]any); ok && (data["state"] == "pending_mfa" || data["state"] == "pending_confirmation") {
					return a.verify(x[0])
				}
			}
			return r
		})
	}
	p := group("policy", "管理资产权限，默认只读")
	a.add(p, "list", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.call(daemon.Request{Op: "policies"}) })
	for _, op := range []string{"set", "get", "reset"} {
		use, n := op+" <资产>", 1
		if op == "set" {
			use += " <readonly|confirm|full>"
			n++
		}
		a.add(p, use, cobra.ExactArgs(n), func(_ *cobra.Command, x []string) daemon.Result {
			if op == "set" && x[1] != "readonly" && x[1] != "confirm" && x[1] != "full" {
				return daemon.Fail("INVALID_CONFIG", "无效权限")
			}
			mode := ""
			id, scope := x[0], ""
			if op != "get" {
				if !a.interactive {
					return daemon.Fail("POLICY_DENIED", "权限变更必须在本人终端确认")
				}
				mode = "readonly"
				if op == "set" {
					mode = x[1]
				}

				inv, e := a.cfg.Inventory()
				if e != nil {
					return daemon.Fail("INVALID_CONFIG", "请检查资产文件")
				}
				asset, e := inv.Find(id)
				if e != nil {
					return daemon.Fail("ASSET_NOT_FOUND", e.Error())
				}
				id, scope = asset.ID, daemon.PolicyScope(a.cfg, asset)
				fmt.Fprintf(a.err, "网关 %q，资产 %q，账号 %q，地址 %q。权限改为 %q，输入 yes 确认：", a.cfg.Server.Gateway, id, asset.Account, asset.Address, mode)
				var answer string
				fmt.Fscanln(os.Stdin, &answer)
				if answer != "yes" {
					return daemon.Fail("POLICY_DENIED", "已取消")
				}
			}
			return a.call(daemon.Request{Op: "policy", Asset: id, Mode: mode, ExpectedScope: scope})
		})
	}
	ins := group("inspect", "预设只读巡检")
	for _, kind := range append(append([]string{}, inspect.Kinds...), "all") {
		var service string
		c := a.add(ins, kind+" <资产> [其他资产...]", cobra.MinimumNArgs(1), func(cmd *cobra.Command, x []string) daemon.Result {
			if kind == "service" || cmd.Flags().Changed("service") {
				if _, e := inspect.Query("service", service); e != nil {
					return daemon.Fail("INVALID_CONFIG", e.Error())
				}
			}
			run := func(asset string) daemon.Result {
				return a.call(daemon.Request{Op: "inspect", Asset: asset, Kind: kind, Service: service})
			}
			if len(x) == 1 {
				return run(x[0])
			}
			results := map[string]daemon.Result{}
			var mu sync.Mutex
			var wg sync.WaitGroup
			jobs := make(chan string)
			limit := a.cfg.Tasks.Max
			if a.interactive {
				limit = 1
			}
			for i := 0; i < min(limit, len(x)); i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for id := range jobs {
						r := run(id)
						mu.Lock()
						results[id] = r
						mu.Unlock()
					}
				}()
			}
			seen := map[string]bool{}
			for _, id := range x {
				if !seen[id] {
					jobs <- id
					seen[id] = true
				}
			}
			close(jobs)
			wg.Wait()
			res := daemon.Success(results)
			for _, id := range x {
				r := results[id]
				if !r.OK {
					res = r
					res.Data = results
					res.Message = "部分资产未完成"
					if r.Status == "error" {
						break
					}
				}
			}
			return res
		})
		if kind == "service" || kind == "all" {
			c.Flags().StringVar(&service, "service", "", "指定服务名")
		}
	}
	var command, path, script string
	var sudo bool
	exec := a.add(root, "exec <资产>", cobra.ExactArgs(1), func(_ *cobra.Command, x []string) daemon.Result {
		if path != "" {
			b, e := os.ReadFile(path)
			if e != nil || len(b) > 256<<10 {
				return daemon.Fail("INVALID_CONFIG", "脚本不可读或过大")
			}
			script = string(b)
		}
		if strings.TrimSpace(script) == "" && (path != "" || script != "") {
			return daemon.Fail("INVALID_CONFIG", "脚本内容不能为空")
		}
		if script != "" {
			command = "bash -c " + shellQuote(script)
		}
		if strings.TrimSpace(command) == "" || strings.ContainsRune(command, 0) || len(command) > 512<<10 {
			return daemon.Fail("INVALID_CONFIG", "操作为空或超出限制")
		}
		if sudo {
			command = "sudo -n -- sh -c " + shellQuote(command)
		}
		return a.call(daemon.Request{Op: "exec", Asset: x[0], Command: command, Sudo: sudo})
	})
	exec.Short = "提交授权命令或脚本"
	f := exec.Flags()
	f.StringVar(&command, "command", "", "命令文本")
	f.StringVar(&path, "script", "", "本地脚本路径")
	f.StringVar(&script, "script-text", "", "脚本文本")
	f.BoolVar(&sudo, "sudo", false, "非交互提权")
	exec.MarkFlagsMutuallyExclusive("command", "script", "script-text")
	exec.MarkFlagsOneRequired("command", "script", "script-text")
}
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
