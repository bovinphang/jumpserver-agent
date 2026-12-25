package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const pkg = "@bovinphang/jumpserver-agent-cli"
const repo = "bovinphang/jumpserver-agent-cli"

type Report struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Channel   string `json:"channel"`
	Available bool   `json:"available"`
	Updated   bool   `json:"updated"`
	Skills    any    `json:"skills,omitempty"`
}

var client = &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) > 8 {
		return fmt.Errorf("无效下载重定向")
	}
	return nil
}}

func fetch(ctx context.Context, url string, w io.Writer, max int64) error {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return e
	}
	res, e := client.Do(req)
	if e != nil {
		return fmt.Errorf("无法连接发布服务，请检查网络")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("发布服务 HTTP %d", res.StatusCode)
	}
	n, e := io.Copy(w, io.LimitReader(res.Body, max+1))
	if n > max {
		return fmt.Errorf("发布文件过大")
	}
	return e
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	b, e := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(b)), e
}

func platformBinary(ctx context.Context, pm string) (string, error) {
	root, e := output(ctx, pm, "root", "-g")
	if e != nil || !filepath.IsAbs(root) {
		return "", fmt.Errorf("无法定位 %s 全局目录", pm)
	}
	// 由 Node 按启动脚本的实际依赖树解析，包括 pnpm 的符号链接。
	return output(ctx, "node", "-e", `const p=require('path'),r=require('module').createRequire(require.resolve(process.argv[1]));
const f=r.resolve(process.argv[2]+'-'+process.platform+'-'+process.arch+'/package.json');
console.log(p.join(p.dirname(f),process.platform==='win32'?'jsa.exe':'jsa'))`, filepath.Join(root, pkg, "package.json"), pkg)
}

func channel(ctx context.Context, path string) string {
	s := strings.ToLower(filepath.ToSlash(path))
	if !strings.Contains(s, "/node_modules/") {
		if strings.Contains(s, "/go-build") || strings.Contains(s, "/jumpserver-agent-cli-") {
			return "unknown"
		}
		return "binary"
	}
	for _, pm := range []string{"pnpm", "npm"} {
		p, e := platformBinary(ctx, pm)
		if e != nil {
			continue
		}
		resolved, e := filepath.EvalSymlinks(p)
		if e == nil && (resolved == path || runtime.GOOS == "windows" && strings.EqualFold(resolved, path)) {
			return pm
		}
	}
	return "unknown"
}

func latest(ctx context.Context, ch string) (string, error) {
	if ch == "npm" || ch == "pnpm" {
		return output(ctx, ch, "view", pkg+"@latest", "version")
	}
	var buf strings.Builder
	if e := fetch(ctx, "https://api.github.com/repos/"+repo+"/releases/latest", &buf, 4<<20); e != nil {
		return "", e
	}
	var data struct {
		Tag string `json:"tag_name"`
	}
	e := json.Unmarshal([]byte(buf.String()), &data)
	return strings.TrimPrefix(data.Tag, "v"), e
}

func verify(ctx context.Context, path, v string) error {
	got, e := output(ctx, path, "version")
	if e != nil || strings.TrimPrefix(got, "jsa ") != v {
		return fmt.Errorf("新版验证失败，期望 %s，实际 %q", v, got)
	}
	return nil
}

func Run(ctx context.Context, r *Report, check, force bool) (string, error) {
	path, e := os.Executable()
	if e != nil {
		return "", e
	}
	path, e = filepath.EvalSymlinks(path)
	if e != nil {
		return "", e
	}
	r.Channel = channel(ctx, path)
	r.Latest, e = latest(ctx, r.Channel)
	if e != nil {
		return "", fmt.Errorf("检查更新失败: %w", e)
	}
	v := "v" + r.Latest
	if semver.Canonical(v) != v || semver.Prerelease(v) != "" {
		return "", fmt.Errorf("无效的稳定版本号")
	}
	cur := "v" + strings.TrimPrefix(r.Current, "v")
	if !semver.IsValid(cur) {
		if check {
			return "", nil
		}
		return "", fmt.Errorf("开发版本无法自动升级，请使用正式发行版")
	}
	cmp := semver.Compare(v, cur)
	r.Available = cmp > 0
	if check || cmp < 0 || cmp == 0 && !force {
		return "", nil
	}
	switch r.Channel {
	case "binary":
		if e = install(ctx, path, r.Latest, runtime.GOOS, runtime.GOARCH); e != nil {
			return "", e
		}
	case "npm", "pnpm":
		pm := r.Channel
		args := []string{"install", "-g", pkg + "@" + r.Latest}
		if pm == "pnpm" {
			args[0] = "add"
		}
		if force {
			args = append(args, "--force")
		}
		_, e = output(ctx, pm, args...)
		if e == nil {
			path, e = platformBinary(ctx, pm)
		}
		if e == nil {
			e = verify(ctx, path, r.Latest)
		}
		if e != nil {
			return "", fmt.Errorf("%s 升级未确认: %w，请执行 jsa version 检查，恢复命令 %s install -g %s@%s", pm, e, pm, pkg, r.Current)
		}
	default:
		return "", fmt.Errorf("无法确认全局安装来源，请通过原渠道升级")
	}
	r.Updated = true
	return path, nil
}
