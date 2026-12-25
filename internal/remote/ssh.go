package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	connection = &failure{"SSH_CONNECT_FAILED", "无法连接 SSH 网关，请核实公钥、认证方式与资产权限"}
	trust      = &failure{"SSH_CONNECT_FAILED", "无法读取或验证 known_hosts，请检查路径、权限和格式"}
	identity   = &failure{"SSH_CONNECT_FAILED", "目标 IP 或账号校验失败，已停止执行"}
)

func (c *Client) dial(ctx context.Context, a Asset, secret string) (*ssh.Client, error) {
	check, err := knownhosts.New(c.hosts)
	if err != nil {
		return nil, trust
	}
	route := a.Route
	if route == "" {
		route = c.cfg.Username + "@" + a.Account + "@" + a.Address
	}
	var auth []ssh.AuthMethod
	var challengeErr error
	switch a.Auth {
	case "agent":
		sock, err := openAgent(ctx)
		if err != nil {
			return nil, connection
		}
		defer sock.Close()
		stop := context.AfterFunc(ctx, func() { sock.Close() })
		defer stop()
		auth = append(auth, ssh.PublicKeysCallback(agent.NewClient(sock).Signers))
	case "api":
		route, secret, err = c.token(ctx, a)
		if err != nil {
			return nil, err
		}
	case "password", "token":
		if a.Auth == "token" && !strings.HasPrefix(route, "JMS-") {
			return nil, invalid
		}
		if secret == "" {
			secret, err = prompt(ctx, "password")
			if err != nil {
				return nil, err
			}
		}
		if secret == "" {
			return nil, expired
		}
	default:
		return nil, invalid
	}
	if a.Auth != "agent" {
		auth = append(auth, ssh.Password(secret))
	}
	sent := false
	auth = append(auth, ssh.KeyboardInteractive(func(_, _ string, questions []string, echo []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i, q := range questions {
			if echo[i] {
				challengeErr = denied
				return nil, denied
			}
			if !sent && secret != "" && (strings.Contains(strings.ToLower(q), "password") || strings.Contains(q, "密码")) {
				answers[i] = secret
				sent = true
				continue
			}
			answers[i], challengeErr = prompt(ctx, "mfa")
			if challengeErr != nil {
				return nil, challengeErr
			}
		}
		return answers, nil
	}))
	address := net.JoinHostPort(c.cfg.Gateway, strconv.Itoa(c.cfg.Port))
	timeout := c.connectTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	raw, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, connection
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	cfg := &ssh.ClientConfig{User: route, Auth: auth, HostKeyCallback: check}
	conn, chs, rs, err := ssh.NewClientConn(raw, address, cfg)
	if err != nil {
		raw.Close()
		if challengeErr != nil {
			return nil, challengeErr
		}
		var keyErr *knownhosts.KeyError
		var revoked *knownhosts.RevokedError
		if errors.As(err, &keyErr) || errors.As(err, &revoked) {
			return nil, hostError(err)
		}
		return nil, connection
	}
	return ssh.NewClient(conn, chs, rs), nil
}

func (c *Client) Sessions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := make([]string, 0, len(c.pool))
	for id := range c.pool {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
func (c *Client) drop(id string) {
	if s := c.pool[id]; s != nil {
		delete(c.pool, id)
		if s.timer != nil {
			s.timer.Stop()
		}
		if s.client != nil {
			s.client.Close()
		}
	}
}
func (c *Client) Disconnect(id string) { c.mu.Lock(); defer c.mu.Unlock(); c.drop(id) }
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.pool {
		c.drop(id)
	}
}

type reuseOnlyKey struct{}

// ReuseOnly 禁止在执行已确认的操作时重新发起认证或申请连接令牌。
func ReuseOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, reuseOnlyKey{}, true)
}

func (c *Client) acquire(ctx context.Context, a Asset, secret string) (*session, error) {
	hosts, err := os.ReadFile(c.hosts)
	if errors.Is(err, os.ErrNotExist) {
		return nil, missingHost
	}
	if err != nil {
		return nil, trust
	}
	key := fmt.Sprintf("%x:%q", sha256.Sum256(hosts), []string{a.Address, a.Account, a.Auth, a.Route, a.Binding})
	c.mu.Lock()
	s := c.pool[a.ID]
	if s != nil && s.busy {
		c.mu.Unlock()
		return nil, &failure{"SSH_CONNECT_FAILED", "该资产正在执行其他任务"}
	}
	if s != nil && s.key == key {
		s.busy = true
		s.timer.Stop()
		c.mu.Unlock()
		return s, nil
	}
	if ctx.Value(reuseOnlyKey{}) == true {
		c.mu.Unlock()
		return nil, &failure{"SSH_CONNECT_FAILED", "原连接失效，请重新连接并核实操作"}
	}
	c.drop(a.ID)
	s = &session{key: key, busy: true}
	c.pool[a.ID] = s
	c.mu.Unlock()
	client, err := c.dial(ctx, a, secret)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pool[a.ID] != s {
		if client != nil {
			client.Close()
		}
		return nil, connection
	}
	if err != nil {
		delete(c.pool, a.ID)
		return nil, err
	}
	s.client = client
	return s, nil
}
func (c *Client) release(id string, s *session, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pool[id] != s {
		return
	}
	if !ok {
		c.drop(id)
		return
	}
	s.busy = false
	var timer *time.Timer
	timer = time.AfterFunc(c.idle, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.pool[id] == s && !s.busy && s.timer == timer {
			c.drop(id)
		}
	})
	s.timer = timer
}

func (c *Client) Connect(ctx context.Context, a Asset, secret string) error {
	_, err := c.Run(ctx, a, secret, "true")
	return err
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

type bounded struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	overflow bool
}

func (b *bounded) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if left := (8 << 20) - b.buf.Len(); n > left {
		b.overflow = true
		p = p[:left]
	}
	b.buf.Write(p)
	return n, nil
}
func (c *Client) Run(ctx context.Context, a Asset, secret, command string) (out string, err error) {
	if a.ID == "" || a.Account == "" || net.ParseIP(a.Address) == nil || strings.ContainsRune(command, 0) {
		return "", invalid
	}
	defer func() {
		if ctx.Err() != nil {
			err = ctx.Err()
			out = ""
		}
	}()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	s, err := c.acquire(ctx, a, secret)
	if err != nil {
		return "", err
	}
	defer func() { c.release(a.ID, s, err == nil && ctx.Err() == nil) }()
	stop := context.AfterFunc(ctx, func() { s.client.Close() })
	defer stop()
	channel, err := s.client.NewSession()
	if err != nil {
		return "", connection
	}
	defer channel.Close()
	// 在同一通道核验，避免另开通道时路由变更。
	script := `[ "$(id -un)" = ` + quote(a.Account) + ` ] || exit 97
case " $(hostname -I) " in *` + quote(" "+a.Address+" ") + `*) ;; *) exit 97 ;; esac
exec sh -c ` + quote(command)
	var b bounded
	channel.Stdout = &b
	channel.Stderr = &b
	err = channel.Run(script)
	if err != nil {
		var exit *ssh.ExitError
		if errors.As(err, &exit) && exit.ExitStatus() == 97 {
			return "", identity
		}
		return b.buf.String(), &failure{"EXEC_FAILED", "远程执行失败或结果未知，请核实后再操作"}
	}
	if b.overflow {
		return "", &failure{"EXEC_FAILED", "远程输出超过 8 MiB"}
	}
	return b.buf.String(), nil
}
