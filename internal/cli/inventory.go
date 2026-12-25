package cli

import (
	"crypto/rand"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/daemon"
	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func (a *app) inventory(root *cobra.Command) {
	auth := &cobra.Command{Use: "auth", Short: "管理 JumpServer API 身份"}
	assets := &cobra.Command{Use: "assets", Short: "管理本地资产登记"}
	gateway := &cobra.Command{Use: "ssh", Short: "管理 SSH 网关信任"}
	root.AddCommand(auth, assets, gateway)
	a.add(gateway, "trust", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.trustHost(a.cfg) }).Short = "核实并保存 SSH 网关主机公钥"
	a.add(auth, "login", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.login() })
	a.add(auth, "logout", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result {
		if !a.interactive {
			return daemon.Fail("POLICY_DENIED", "请本人在交互终端注销")
		}
		return a.call(daemon.Request{Op: "logout"})
	})
	a.add(auth, "status", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.call(daemon.Request{Op: "auth"}) })
	a.add(auth, "verify <任务ID>", cobra.ExactArgs(1), func(_ *cobra.Command, x []string) daemon.Result { return a.verify(x[0]) })
	a.add(assets, "sync", cobra.NoArgs, func(*cobra.Command, []string) daemon.Result { return a.call(daemon.Request{Op: "sync"}) })
	for _, use := range []string{"list", "search <关键词>", "get <资产>", "remove <资产>", "import <文件>", "export <文件>", "add <ID>", "edit <资产>"} {
		c := a.add(assets, use, cobra.ExactArgs(len(strings.Fields(use))-1), a.assetCommand)
		if c.Name() == "add" || c.Name() == "edit" {
			f := c.Flags()
			f.String("name", "", "资产名称")
			f.String("address", "", "目标 IP")
			f.String("account", "", "目标账号")
			f.String("auth", "agent", "SSH 认证方式 agent/password/token/api")
			f.String("route", "", "SSH 路由用户名")
			f.StringSlice("tags", nil, "逗号分隔的标签")
		}
	}
	init := a.add(root, "init", cobra.NoArgs, a.initialize)
	init.Short = "配置网关并登记资产"
	f := init.Flags()
	f.String("gateway", "", "SSH 网关主机名")
	f.Int("port", 2222, "SSH 网关端口")
	f.String("known-hosts", "", "已核实的 OpenSSH known_hosts 文件")
	f.String("username", "", "JumpServer 用户名")
	f.String("url", "", "JumpServer HTTPS 地址")
	f.String("org-id", "", "组织 ID")
	f.String("auth", "access_key", "API 认证方式 access_key/password/token")
	f.String("ssh", "", "解析 ssh [-p 端口] 路由用户@网关")
	f.String("id", "", "资产唯一 ID")
	f.String("name", "", "资产名称")
	f.String("address", "", "目标 IP")
	f.String("account", "", "目标账号")
	f.String("ssh-auth", "agent", "SSH 认证方式 agent/password/token")
	init.MarkFlagsMutuallyExclusive("gateway", "ssh")
	init.MarkFlagsMutuallyExclusive("port", "ssh")
}

func (a *app) login() daemon.Result {
	if !a.interactive {
		return daemon.Fail("POLICY_DENIED", "请本人在交互终端登录")
	}
	s := a.cfg.Server
	if s.URL == "" || s.Username == "" {
		return daemon.Fail("INVALID_CONFIG", "请先用 init 配置 --url 和 --username")
	}
	read := func(label string) string {
		fmt.Fprint(a.err, label, "：")
		b, e := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(a.err)
		if e != nil {
			return ""
		}
		return string(b)
	}
	fmt.Fprintf(a.err, "登录 %q，用户 %q\n", s.URL, s.Username)
	q := daemon.Request{Op: "login"}
	switch s.Auth {
	case "access_key":
		q.Key = read("Access Key ID")
		if q.Key != "" {
			q.Secret = read("Access Key Secret")
		}
	case "token":
		q.Secret = read("API Token")
	case "password":
		q.Secret = read("登录密码")
	}
	if q.Secret == "" {
		return daemon.Fail("INVALID_CONFIG", "登录凭据缺失或输入已取消")
	}
	return a.call(q)
}

func applyStrings(c *cobra.Command, fields map[string]*string) {
	for name, p := range fields {
		if c.Flags().Changed(name) {
			*p, _ = c.Flags().GetString(name)
		}
	}
}

func (a *app) assetCommand(c *cobra.Command, x []string) daemon.Result {
	inv, e := a.cfg.Inventory()
	if e != nil {
		return daemon.Fail("INVALID_CONFIG", "无法读取本地资产文件")
	}
	if inv.Assets == nil {
		inv.Assets = []remote.Asset{}
	}
	switch c.Name() {
	case "list":
		return daemon.Success(inv.Assets)
	case "search":
		rows := []remote.Asset{}
		for _, v := range inv.Assets {
			text := strings.Join([]string{v.ID, v.Name, v.Address, v.Account, strings.Join(v.Tags, " ")}, " ")
			if strings.Contains(strings.ToLower(text), strings.ToLower(x[0])) {
				rows = append(rows, v)
			}
		}
		return daemon.Success(rows)
	case "export":
		for i := range inv.Assets {
			inv.Assets[i].Binding = ""
		}
		if _, e := os.Lstat(x[0]); !os.IsNotExist(e) {
			return daemon.Fail("INVALID_CONFIG", "请指定尚不存在的导出文件")
		}
		if e := inv.Save(x[0]); e != nil {
			return daemon.Fail("INVALID_CONFIG", "资产导出失败")
		}
		return daemon.Success(x[0])
	case "import":
		data, e := config.ReadAssets(x[0])
		if e != nil {
			return daemon.Fail("INVALID_CONFIG", "请提供版本 1 的资产文件")
		}
		for i := range data.Assets {
			data.Assets[i].Binding = rand.Text()
		}
		inv.Assets = append(inv.Assets, data.Assets...)
	default:
		v := remote.Asset{ID: x[0], Name: x[0], Auth: "agent"}
		if c.Name() != "add" {
			v, e = inv.Find(x[0])
			if e != nil {
				return daemon.Fail("ASSET_NOT_FOUND", e.Error())
			}
			if c.Name() == "get" {
				return daemon.Success(v)
			}
		}
		if c.Name() != "remove" {
			applyStrings(c, map[string]*string{"name": &v.Name, "address": &v.Address, "account": &v.Account, "auth": &v.Auth, "route": &v.Route})
			if c.Flags().Changed("tags") {
				v.Tags, _ = c.Flags().GetStringSlice("tags")
			}
		}
		if c.Name() == "add" {
			v.Binding = rand.Text()
			inv.Assets = append(inv.Assets, v)
		} else {
			for i, item := range inv.Assets {
				if item.ID == v.ID {
					if c.Name() == "remove" {
						inv.Assets = append(inv.Assets[:i], inv.Assets[i+1:]...)
					} else {
						inv.Assets[i] = v
					}
					break
				}
			}
		}
	}
	if e := inv.Save(a.cfg.File("assets.yaml")); e != nil {
		return daemon.Fail("INVALID_CONFIG", e.Error())
	}
	return daemon.Success(inv.Assets)
}

func (a *app) initialize(c *cobra.Command, _ []string) daemon.Result {
	cfg := a.cfg
	s := &cfg.Server
	f := c.Flags()
	applyStrings(c, map[string]*string{"gateway": &s.Gateway, "username": &s.Username, "auth": &s.Auth, "url": &s.URL, "org-id": &s.OrgID, "known-hosts": &cfg.SSH.Known})
	if f.Changed("port") {
		s.Port, _ = f.GetInt("port")
	}
	var v remote.Asset
	applyStrings(c, map[string]*string{"id": &v.ID, "name": &v.Name, "address": &v.Address, "account": &v.Account})
	v.Auth, _ = f.GetString("ssh-auth")
	line, _ := f.GetString("ssh")
	flow := ""
	wizard := !f.Changed("gateway") && !f.Changed("ssh")
	if wizard && (f.Changed("id") || f.Changed("account") || f.Changed("name") || f.Changed("address") || f.Changed("ssh-auth")) {
		return daemon.Fail("INVALID_CONFIG", "指定资产参数时请提供 --gateway 或 --ssh")
	}
	if f.Changed("ssh-auth") && line == "" && v.ID == "" && v.Name == "" && v.Address == "" && v.Account == "" {
		return daemon.Fail("INVALID_CONFIG", "--ssh-auth 需要指定资产")
	}
	ask := func(fields ...huh.Field) bool {
		return a.interactive && huh.NewForm(huh.NewGroup(fields...)).WithAccessible(a.noColor || os.Getenv("TERM") == "dumb").WithInput(os.Stdin).WithOutput(a.err).RunWithContext(a.ctx) == nil
	}
	input := func(label string, p *string) *huh.Input { return huh.NewInput().Title(label).Value(p) }
	cancelled := daemon.Fail("INVALID_CONFIG", "已取消初始化")
	if wizard {
		if !a.interactive {
			return daemon.Fail("INVALID_CONFIG", "非交互初始化请提供 --gateway 或 --ssh")
		}
		if !ask(huh.NewSelect[string]().Title("选择资产来源").Options(
			huh.NewOption("API 自动发现", "api"), huh.NewOption("粘贴 SSH 命令", "ssh"),
			huh.NewOption("手动登记", "manual"), huh.NewOption("导入新版资产文件", "import"),
		).Value(&flow)) {
			return cancelled
		}
		if flow == "ssh" && !ask(input("SSH 命令（仅解析，请勿包含密码）", &line)) {
			return cancelled
		}
	}
	if flow == "ssh" || f.Changed("ssh") {
		host, port, route, e := config.ParseSSH(line)
		if e != nil {
			return daemon.Fail("INVALID_CONFIG", e.Error())
		}
		s.Gateway, s.Port, v.Route = host, port, route
	}
	if wizard {
		port := fmt.Sprint(s.Port)
		if !ask(input("网关主机名", &s.Gateway), input("网关端口", &port), input("JumpServer 用户名", &s.Username), input("known_hosts 文件（可在保存后核实公钥）", &cfg.SSH.Known)) {
			return cancelled
		}
		s.Port, _ = strconv.Atoi(port)
		if flow == "api" {
			if !ask(input("JumpServer HTTPS 地址", &s.URL), huh.NewSelect[string]().Title("API 登录方式").Options(huh.NewOptions("access_key", "password", "token")...).Value(&s.Auth)) {
				return cancelled
			}
			if s.Username == "" || s.URL == "" {
				return daemon.Fail("INVALID_CONFIG", "API 发现需要用户名和 HTTPS 地址")
			}
		}
	}
	if s.Gateway == "" || strings.ContainsAny(s.Gateway, " /@\r\n\t") || (s.Auth != "access_key" && s.Auth != "password" && s.Auth != "token") {
		return daemon.Fail("INVALID_CONFIG", "请核实网关及 API 认证方式")
	}
	if s.URL != a.cfg.Server.URL {
		s.TLSSHA256 = ""
	}
	if flow == "api" {
		pin, err := remote.CheckCertificate(a.ctx, *s, cfg.SSH.Connect)
		if err != nil {
			return daemon.Fail(remote.Code(err), err.Error())
		}
		if pin != "" {
			var trust bool
			detail := fmt.Sprintf("服务 %q 无法通过系统证书验证。\nSHA-256\n%s\n请通过独立渠道向管理员核对完整指纹。无法核实时请选择取消。", s.URL, pin)
			if !ask(huh.NewConfirm().Title(detail+"\n已核实指纹并信任此地址的证书？").Affirmative("已核实并信任").Negative("取消").Value(&trust)) || !trust {
				return cancelled
			}
			s.TLSSHA256 = pin
		}
	}
	inv, e := cfg.Inventory()
	if e != nil {
		return daemon.Fail("INVALID_CONFIG", "无法读取本地资产文件")
	}
	count := len(inv.Assets)
	if flow == "import" {
		var path string
		if !ask(input("版本 1 资产 YAML 文件", &path)) {
			return cancelled
		}
		data, e := config.ReadAssets(path)
		if e != nil {
			return daemon.Fail("INVALID_CONFIG", "无法读取版本 1 资产文件")
		}
		inv.Assets = append(inv.Assets, data.Assets...)
	} else if flow == "manual" || flow == "ssh" || line != "" || v.ID != "" || v.Name != "" || v.Address != "" || v.Account != "" {
		if wizard && !ask(input("资产唯一 ID", &v.ID), input("名称（默认同 ID）", &v.Name), input("目标 IP", &v.Address), input("目标账号", &v.Account), input("SSH 路由用户名（可选）", &v.Route), huh.NewSelect[string]().Title("SSH 认证方式").Options(huh.NewOptions("agent", "password", "token")...).Value(&v.Auth)) {
			return cancelled
		}
		if v.Name == "" {
			v.Name = v.ID
		}
		inv.Assets = append(inv.Assets, v)
	}
	for i := count; i < len(inv.Assets); i++ {
		inv.Assets[i].Binding = rand.Text()
	}
	if e := inv.Validate(); e != nil {
		return daemon.Fail("INVALID_CONFIG", e.Error())
	}
	if wizard {
		var summary strings.Builder
		fmt.Fprintf(&summary, "网关 %q:%d，可信公钥文件 %q，连接前请向管理员核实公钥。", s.Gateway, s.Port, cfg.Hosts())
		for _, item := range inv.Assets[count:] {
			fmt.Fprintf(&summary, "\n%q %q@%q", item.ID, item.Account, item.Address)
		}
		var ok bool
		if !ask(huh.NewConfirm().Title("确认保存并重启后台？").Description(summary.String()).Affirmative("保存").Negative("取消").Value(&ok)) || !ok {
			return cancelled
		}
	}
	if e := cfg.Save(); e != nil {
		return daemon.Fail("INVALID_CONFIG", e.Error())
	}
	if len(inv.Assets) > count {
		if e := inv.Save(cfg.File("assets.yaml")); e != nil {
			return daemon.Fail("INVALID_CONFIG", "配置已保存，但资产写入失败，请检查权限并重启后台")
		}
	}
	a.cfg = cfg
	if wizard {
		if result := a.trustHost(cfg); !result.OK {
			fmt.Fprintln(a.err, "SSH 信任检查未完成：", result.Message)
		} else {
			fmt.Fprintln(a.err, result.Data)
		}
	}
	if r := a.call(daemon.Request{Op: "stop"}); !r.OK {
		return r
	}
	time.Sleep(250 * time.Millisecond)
	if r := a.call(daemon.Request{Op: "start"}); !r.OK {
		return r
	}
	if flow == "api" {
		if r := a.login(); !r.OK {
			return r
		}
		return a.call(daemon.Request{Op: "sync"})
	}
	return daemon.Success(map[string]any{"config": cfg.Path, "known_hosts": cfg.Hosts(), "added": len(inv.Assets) - count})
}
