package cli

import (
	"fmt"
	"os"

	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/daemon"
	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
	"github.com/charmbracelet/huh"
	"golang.org/x/crypto/ssh"
)

func (a *app) trustHost(cfg config.Config) daemon.Result {
	if !a.interactive {
		return daemon.Fail("POLICY_DENIED", "请本人在交互终端核实 SSH 网关指纹")
	}
	s := cfg.Server
	fmt.Fprintf(a.err, "正在检查 SSH 网关 %q…\n", s.GatewayAddress())
	key, err := s.ProbeHost(a.ctx, cfg.Hosts(), cfg.SSH.Connect)
	if err != nil {
		return daemon.Fail(remote.Code(err), err.Error())
	}
	if key == nil {
		return daemon.Success("SSH 网关公钥与已有记录一致")
	}
	var ok bool
	detail := fmt.Sprintf("网关 %q\n类型 %s\n%s\n文件 %q\n请通过管理员或可信控制台核对完整指纹，无法核实时请选择跳过。", s.GatewayAddress(), key.Type(), ssh.FingerprintSHA256(key), cfg.Hosts())
	field := huh.NewConfirm().Title(detail + "\n已核实并信任 SSH 网关公钥？").Affirmative("已核实并保存").Negative("跳过").Value(&ok)
	if err := huh.NewForm(huh.NewGroup(field)).WithAccessible(a.noColor || os.Getenv("TERM") == "dumb").WithInput(os.Stdin).WithOutput(a.err).RunWithContext(a.ctx); err != nil || !ok {
		return daemon.Fail("POLICY_DENIED", "未保存 SSH 公钥，可稍后运行 jsa ssh trust")
	}
	if err = s.SaveHost(cfg.Hosts(), key); err != nil {
		return daemon.Fail(remote.Code(err), err.Error())
	}
	return daemon.Success("已保存 SSH 网关公钥")
}
