package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/bovinphang/jumpserver-agent-cli/internal/daemon"
	"github.com/bovinphang/jumpserver-agent-cli/internal/integration"
	"github.com/bovinphang/jumpserver-agent-cli/internal/update"
	"github.com/spf13/cobra"
)

func (a *app) registerUpdate(root *cobra.Command) {
	var check, force, syncOnly bool
	var layout string
	c := a.add(root, "update", cobra.NoArgs, func(c *cobra.Command, _ []string) daemon.Result {
		if c.Flags().Changed("skills-layout") && layout != "separate" && layout != "suite" || check && c.Flags().Changed("skills-layout") {
			return daemon.Fail("INVALID_CONFIG", "--skills-layout 仅支持 separate 或 suite，不能与 --check 共用")
		}
		home, e := os.UserHomeDir()
		if e != nil {
			return daemon.Fail("INVALID_CONFIG", e.Error())
		}
		r := update.Report{Current: a.version}
		var path string
		if !syncOnly {
			path, e = update.Run(a.ctx, &r, check, force)
		}
		if e == nil {
			if path == "" {
				r.Skills, e = integration.Sync(home, layout, force, check)
			} else {
				// 旧进程内嵌的是升级前的技能，交给已验证的目标程序处理。
				args := []string{"update", "--sync-only", "--json"}
				if force {
					args = append(args, "--force")
				}
				if layout != "" {
					args = append(args, "--skills-layout", layout)
				}
				var out bytes.Buffer
				cmd := exec.CommandContext(a.ctx, path, args...)
				cmd.Stdout = &out
				runErr := cmd.Run()
				var child struct {
					OK      bool   `json:"ok"`
					Message string `json:"message"`
					Data    struct {
						Skills []integration.SyncResult `json:"skills"`
					} `json:"data"`
				}
				if err := json.Unmarshal(out.Bytes(), &child); err != nil {
					e = fmt.Errorf("新版 Skills 同步未确认，请重试: %w", err)
				} else {
					r.Skills = child.Data.Skills
					if !child.OK {
						e = fmt.Errorf("Skills 部分失败: %s", child.Message)
					} else {
						e = runErr
					}
				}
			}
		}
		if e != nil {
			res := daemon.Fail("UPDATE_FAILED", e.Error())
			res.Data = r
			return res
		}
		return daemon.Success(r)
	})
	c.Short = "升级 CLI 和已安装的 JumpServer Skills"
	c.Flags().BoolVar(&check, "check", false, "只检查版本和本地 Skills")
	c.Flags().BoolVar(&force, "force", false, "重新安装当前最新版，备份并覆盖已修改的受管 Skills")
	c.Flags().StringVar(&layout, "skills-layout", "", "技能布局 separate 或 suite，默认沿用现有布局")
	c.Flags().BoolVar(&syncOnly, "sync-only", false, "仅同步内嵌技能")
	_ = c.Flags().MarkHidden("sync-only")
	c.MarkFlagsMutuallyExclusive("check", "force")
}
