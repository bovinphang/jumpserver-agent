package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Path    string `yaml:"-"`
	Version int
	Server  remote.Config
	SSH     struct {
		Connect time.Duration `yaml:"connect_timeout"`
		Idle    time.Duration `yaml:"session_idle_timeout"`
		Known   string        `yaml:"known_hosts"`
	}
	Daemon struct {
		Idle time.Duration `yaml:"idle_timeout"`
	}
	Tasks struct {
		Wait time.Duration `yaml:"approval_timeout"`
		Max  int           `yaml:"max_concurrency"`
	}
	Output  struct{ Format, Color, Language string }
	Logging struct {
		Level string
		Days  int `yaml:"retention_days"`
	}
}
type Inventory struct {
	Version int
	Assets  []remote.Asset
}

func (c Config) File(name string) string { return filepath.Join(filepath.Dir(c.Path), name) }
func (c Config) Hosts() string {
	p := c.SSH.Known
	if filepath.IsAbs(p) {
		return p
	}
	return c.File(p)
}
func read(p string, v any) error {
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("配置格式无效或含未知字段")
	}
	return nil
}
func Load(p string) (Config, error) {
	var c Config
	if p == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return c, e
		}
		p = filepath.Join(h, ".jsa", "config.yaml")
	}
	var err error
	c.Path, err = filepath.Abs(p)
	if err != nil {
		return c, err
	}
	c.Version = 1
	c.Server.Port = 2222
	c.Server.Auth = "access_key"
	c.SSH.Connect = 30 * time.Second
	c.SSH.Idle = 10 * time.Minute
	c.SSH.Known = "known_hosts"
	c.Daemon.Idle = time.Minute
	c.Tasks.Wait = 30 * time.Minute
	c.Tasks.Max = 5
	c.Output.Format = "table"
	c.Output.Language = "zh-CN"
	c.Output.Color = "auto"
	c.Logging.Level = "info"
	c.Logging.Days = 7
	if e := read(c.Path, &c); e != nil && !errors.Is(e, os.ErrNotExist) {
		return c, e
	}
	return c, c.validate()
}
func (c Config) validate() error {
	if c.Version != 1 || c.Server.Port < 1 || c.Server.Port > 65535 || c.SSH.Connect <= 0 || c.SSH.Idle <= 0 || c.Daemon.Idle <= 0 || c.Tasks.Max < 1 || c.Tasks.Max > 128 || c.Tasks.Wait <= 0 || c.SSH.Known == "" {
		return errors.New("配置版本、网关端口、并发或超时无效")
	}
	if c.Server.URL != "" {
		u, e := url.Parse(c.Server.URL)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("服务地址必须是无凭据的 HTTPS URL")
		}
	}
	return nil
}
func (c Config) Save() error {
	if e := c.validate(); e != nil {
		return e
	}
	return write(c.Path, c)
}
func write(p string, v any) error {
	data, e := yaml.Marshal(v)
	if e != nil {
		return e
	}
	dir := filepath.Dir(p)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".jsa-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), p)
}
func ReadAssets(path string) (Inventory, error) {
	var inv Inventory
	if e := read(path, &inv); e != nil {
		return inv, e
	}
	return inv, inv.Validate()
}
func (c Config) Inventory() (Inventory, error) {
	v, e := ReadAssets(c.File("assets.yaml"))
	if errors.Is(e, os.ErrNotExist) {
		return Inventory{Version: 1}, nil
	}
	return v, e
}
func (v Inventory) Validate() error {
	if v.Version != 1 {
		return errors.New("不支持的资产版本")
	}
	seen := map[string]bool{}
	for _, a := range v.Assets {
		if net.ParseIP(a.Address) == nil {
			return errors.New("目标资产必须填写有效 IP 地址")
		}
		if a.ID == "" || a.Name == "" || a.Address == "" || a.Account == "" || seen[a.ID] || strings.ContainsAny(a.ID+a.Name+a.Address+a.Account+a.Route, "\x00\r\n\x1b") {
			return fmt.Errorf("资产字段缺失、无效或 ID 重复")
		}
		switch a.Auth {
		case "agent", "password", "token", "api":
		default:
			return errors.New("无效 SSH 认证方式")
		}
		seen[a.ID] = true
	}
	return nil
}
func (v Inventory) Save(p string) error {
	if e := v.Validate(); e != nil {
		return e
	}
	return write(p, v)
}
func (v Inventory) Find(id string) (remote.Asset, error) {
	var m, accounts []remote.Asset
	for _, a := range v.Assets {
		if a.ID == id {
			return a, nil
		}
		if base, suffix, ok := strings.Cut(a.ID, ":"); a.Auth == "api" && ok && suffix != "" && id != "" && base == id {
			accounts = append(accounts, a)
		}
		if a.Name == id {
			m = append(m, a)
		}
	}
	switch len(accounts) {
	case 0:
	case 1:
		return accounts[0], nil
	default:
		return remote.Asset{}, errors.New("该资产有多个授权账号，请运行 jsa assets search 查询并使用完整的 资产ID:账号名称")
	}
	if len(m) != 1 {
		return remote.Asset{}, errors.New("资产不存在或重名，请使用唯一 ID")
	}
	return m[0], nil
}

var sshPattern = regexp.MustCompile(`^ssh\s+(?:-p\s+([0-9]+)\s+)?([a-zA-Z0-9@#_.+%-]+)@([a-zA-Z0-9.-]+)$`)

func ParseSSH(s string) (string, int, string, error) {
	m := sshPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", 0, "", errors.New("仅接受 ssh [-p 端口] 路由用户@网关")
	}
	port := 22
	if m[1] != "" {
		port, _ = strconv.Atoi(m[1])
	}
	if port < 1 || port > 65535 {
		return "", 0, "", errors.New("端口超出范围")
	}
	return m[3], port, m[2], nil
}
