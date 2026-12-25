package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/daemon"
	"github.com/bovinphang/jumpserver-agent-cli/internal/integration"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
)

type app struct {
	cancel                                                            context.CancelFunc
	ctx                                                               context.Context
	cfg                                                               config.Config
	result                                                            daemon.Result
	interactive, agent, json, verbose, quiet, nonInteractive, noColor bool
	path, version                                                     string
	timeout                                                           time.Duration
	err                                                               io.Writer
}

func (a *app) add(parent *cobra.Command, use string, args cobra.PositionalArgs, fn func(*cobra.Command, []string) daemon.Result) *cobra.Command {
	c := &cobra.Command{Use: use, Args: args, Run: func(cmd *cobra.Command, x []string) { a.result = fn(cmd, x) }}
	parent.AddCommand(c)
	return c
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
func (a *app) root() *cobra.Command {
	r := &cobra.Command{Use: "jsa", Short: "JumpServer 资产管理与系统巡检", SilenceUsage: true, SilenceErrors: true}
	f := r.PersistentFlags()
	f.StringVar(&a.path, "config", a.path, "配置文件路径")
	f.BoolVar(&a.json, "json", a.json, "输出单个 JSON 结果")
	f.BoolVar(&a.verbose, "verbose", false, "显示诊断")
	f.BoolVar(&a.quiet, "quiet", false, "精简输出")
	f.BoolVar(&a.nonInteractive, "non-interactive", a.agent, "禁止终端交互")
	f.BoolVar(&a.noColor, "no-color", false, "纯文本输出")
	f.DurationVar(&a.timeout, "timeout", 0, "本次调用的等待上限")
	r.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if a.timeout < 0 {
			return fmt.Errorf("超时必须为正值")
		}
		a.interactive = !a.agent && !a.nonInteractive && !a.json && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
		var e error
		if a.timeout > 0 {
			a.ctx, a.cancel = context.WithTimeout(a.ctx, a.timeout)
			cmd.SetContext(a.ctx)
		}
		if cmd.CommandPath() == "jsa update" {
			return nil
		}
		a.cfg, e = config.Load(a.path)
		if cmd.Name() == "version" || cmd.Name() == "schema" {
			return nil
		}
		if e != nil {
			return fmt.Errorf("读取配置失败，请检查 --config 文件")
		}
		if a.cfg.Output.Format == "json" && cmd.CommandPath() != "jsa mcp serve" {
			a.json = true
			a.interactive = false
		}
		return nil
	}
	a.registerUpdate(r)
	a.add(r, "version", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return daemon.Success("jsa " + a.version) }).Short = "显示版本"
	a.add(r, "schema", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result {
		var list []string
		var walk func(*cobra.Command)
		walk = func(c *cobra.Command) {
			if c.Hidden {
				return
			}
			if c.Runnable() && !c.HasSubCommands() {
				list = append(list, c.UseLine())
			}
			for _, s := range c.Commands() {
				walk(s)
			}
		}
		walk(r)
		return daemon.Success(list)
	}).Short = "列出可用命令"
	var checkStorage bool
	doctor := a.add(r, "doctor", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result {
		_, ce := os.Stat(a.cfg.Path)
		_, ve := a.cfg.Inventory()
		if checkStorage {
			if ve != nil || !storageCompatible(a.cfg.File("jsa.db")) {
				return daemon.Fail("INVALID_CONFIG", "用户数据版本不兼容，已停止安装")
			}
			return daemon.Success("compatible")
		}
		status := a.call(daemon.Request{Op: "status"})
		if !status.OK {
			return status
		}
		matched, detail := a.cfg.Server.HostStatus(a.cfg.Hosts())
		return daemon.Success(map[string]any{"version": a.version, "configured": ce == nil, "gateway": a.cfg.Server.Gateway != "", "known_hosts": matched, "known_hosts_path": a.cfg.Hosts(), "known_hosts_detail": detail, "inventory_valid": ve == nil, "daemon": status.Data})
	})
	doctor.Short = "检查本地配置与运行环境"
	doctor.Flags().BoolVar(&checkStorage, "check-storage", false, "只检查用户数据兼容性")
	a.inventory(r)
	a.operations(r)
	integration.Register(r, func(ctx context.Context, args []string) map[string]any {
		child := &app{ctx: ctx, path: a.cfg.Path, agent: true, json: true, version: a.version, err: io.Discard}
		res, _ := child.execute(args)
		b, _ := json.Marshal(res)
		var v map[string]any
		json.Unmarshal(b, &v)
		return v
	})
	return r
}
func (a *app) execute(args []string) (daemon.Result, string) {
	root := a.root()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(a.err)
	root.SetArgs(args)
	// Cobra captures the output writer when creating shell completion commands.
	root.InitDefaultCompletionCmd()
	root.InitDefaultHelpCmd()
	help, _, _ := root.Find([]string{"help"})
	help.Args = func(cmd *cobra.Command, args []string) error {
		_, rest, err := cmd.Root().Find(args)
		if err != nil {
			return err
		}
		if len(rest) > 0 {
			return fmt.Errorf("未知帮助主题 %q", strings.Join(args, " "))
		}
		return nil
	}
	for _, group := range root.Commands() {
		if group.HasSubCommands() && !group.Runnable() {
			group.Args = cobra.NoArgs
			group.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
		}
	}

	cmd, e := root.ExecuteContextC(a.ctx)
	if a.cancel != nil {
		a.cancel()
	}
	if e == nil && out.Len() == 0 && cmd != nil && cmd.CommandPath() == "jsa mcp serve" {
		a.json = false
		return daemon.Success(nil), ""
	}
	if e != nil {
		// Cobra can reject unknown commands before binding persistent flags.
		if !root.PersistentFlags().Changed("json") {
			for _, arg := range args {
				if arg == "--" {
					break
				}
				if arg == "--json" || arg == "--json=true" {
					a.json = true
				}
				if arg == "--json=false" {
					a.json = false
				}
			}
		}
		return daemon.Fail("INVALID_CONFIG", clean(e.Error())), ""
	}
	if a.result.Status != "" {
		return a.result, ""
	}

	var obj any
	if json.Unmarshal(out.Bytes(), &obj) == nil {
		return daemon.Success(obj), ""
	}
	return daemon.Success(out.String()), out.String()
}
func Run(ctx context.Context, args []string, version string, out, err io.Writer) int {
	a := &app{ctx: ctx, version: version, err: err}
	res, raw := a.execute(args)
	if a.json {
		json.NewEncoder(out).Encode(res)
	} else if raw != "" {
		fmt.Fprint(out, raw)
	} else if !res.OK {
		if res.Data != nil {
			render(out, res.Data, a.quiet)
		}
		fmt.Fprintln(err, clean(res.Code+": "+res.Message))
		if id, ok := res.Meta["task_id"]; ok {
			fmt.Fprintln(err, "jsa tasks status", id)
		}
	} else if res.Data != nil {
		if s, ok := res.Data.(string); ok {
			fmt.Fprintln(out, clean(s))
		} else {
			render(out, res.Data, a.quiet)
		}
	}
	if a.verbose {
		fmt.Fprintln(err, "jsa", version, "exit", res.Exit())
	}
	return res.Exit()
}
func render(out io.Writer, data any, quiet bool) {
	b, _ := json.Marshal(data)
	var rows []map[string]any
	if json.Unmarshal(b, &rows) == nil && len(rows) > 0 && rows[0]["address"] != nil {
		if !quiet {
			fmt.Fprintln(out, "ID\t资产\t地址\t账号")
		}
		for _, r := range rows {
			if quiet {
				fmt.Fprintln(out, clean(fmt.Sprint(r["id"])))
			} else {
				fmt.Fprintln(out, clean(fmt.Sprintf("%v\t%v\t%v\t%v", r["id"], r["name"], r["address"], r["account"])))
			}
		}
		return
	}
	if !quiet {
		b, _ = json.MarshalIndent(data, "", "  ")
	}
	fmt.Fprintln(out, string(b))
}
func (a *app) call(q daemon.Request) daemon.Result {
	q.Interactive = a.interactive
	q.Browser = a.agent
	r := daemon.Call(a.ctx, a.cfg, q)
	if r.Status == "pending" && a.interactive && r.Code != "APPROVAL_PENDING" {
		return a.verify(fmt.Sprint(r.Meta["task_id"]))
	}
	return r
}
func (a *app) verify(id string) daemon.Result {
	if !a.interactive {
		return daemon.Fail("POLICY_DENIED", "请本人在交互终端完成验证")
	}
	r := a.call(daemon.Request{Op: "challenge", ID: id})
	if !r.OK {
		return r
	}
	v, ok := r.Data.(map[string]any)
	if !ok {
		return daemon.Fail("INTERNAL_ERROR", "验证状态无效")
	}
	kind := fmt.Sprint(v["type"])
	fmt.Fprintf(a.err, "任务 %q · 网关 %q · 资产 %q · 账号 %q · 地址 %q\n", id, v["gateway"], v["asset"], v["account"], v["address"])
	if kind == "confirm" {
		fmt.Fprintf(a.err, "权限 %q，请核对操作 %q，输入 yes 确认：", v["mode"], v["command"])
	} else if kind == "password" {
		fmt.Fprint(a.err, "SSH 密码或临时密码：")
	} else {
		fmt.Fprint(a.err, "动态验证码：")
	}
	val, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(a.err)
	if e != nil {
		return daemon.Fail("INVALID_CONFIG", "输入已取消")
	}
	r = a.call(daemon.Request{Op: "verify", ID: id, Mode: kind, Secret: string(val)})
	if !r.OK {
		return r
	}
	deadline := time.NewTimer(a.cfg.Tasks.Wait)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return daemon.Fail("TASK_TIMEOUT", "已停止等待，请查询任务 "+id)
		case <-deadline.C:
			return daemon.Fail("TASK_TIMEOUT", "未确认执行结果，请查询任务 "+id)
		case <-tick.C:
		}
		r = a.call(daemon.Request{Op: "tasks", ID: id})
		if !r.OK {
			return r
		}
		v, ok = r.Data.(map[string]any)
		if !ok {
			break
		}
		switch v["state"] {
		case "running":
			continue
		case "pending_mfa", "pending_confirmation":
			return a.verify(id)
		case "pending_approval":
			return daemon.Result{Status: "pending", Code: "APPROVAL_PENDING", Message: "等待审批", Meta: map[string]any{"task_id": id}}
		}
		var saved daemon.Result
		b, _ := json.Marshal(v["result"])
		if json.Unmarshal(b, &saved) == nil && saved.Status != "" {
			return saved
		}
		break
	}
	return daemon.Fail("INTERNAL_ERROR", "未获得最终结果，请查询任务 "+id)
}
