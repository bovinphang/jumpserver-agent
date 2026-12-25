package remote

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type Config struct {
	TLSSHA256 string `json:"tls_sha256,omitempty" yaml:"tls_sha256,omitempty"`
	URL       string `json:"url" yaml:"url"`
	Username  string `json:"username" yaml:"username"`
	Gateway   string `json:"gateway" yaml:"gateway"`
	Port      int    `json:"port" yaml:"port"`
	Auth      string `json:"auth" yaml:"auth"`
	OrgID     string `json:"org_id" yaml:"org_id"`
}

type Asset struct {
	Binding string   `json:"-" yaml:"binding,omitempty"`
	ID      string   `json:"id" yaml:"id"`
	Name    string   `json:"name" yaml:"name"`
	Address string   `json:"address" yaml:"address"`
	Account string   `json:"account" yaml:"account"`
	Auth    string   `json:"auth" yaml:"auth"`
	Route   string   `json:"route" yaml:"route"`
	Tags    []string `json:"tags" yaml:"tags"`
}

type Client struct {
	connectTimeout time.Duration
	cfg            Config
	hosts          string
	idle           time.Duration
	http           *http.Client
	mu             sync.Mutex
	auth           credential
	pool           map[string]*session
}

// SetConnectTimeout must be set before sharing the client with worker goroutines.
func (c *Client) SetConnectTimeout(t time.Duration) { c.connectTimeout = t; c.http.Timeout = t }

type credential struct{ ID, Secret string }
type session struct {
	client *ssh.Client
	key    string
	timer  *time.Timer
	busy   bool
}

func New(c Config, knownHosts string, idle time.Duration) *Client {
	if idle <= 0 {
		idle = 10 * time.Minute
	}
	return &Client{cfg: c, hosts: knownHosts, idle: idle, http: &http.Client{Transport: apiTransport(c.TLSSHA256), Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, pool: map[string]*session{}}
}

type failure struct{ code, msg string }

func (f *failure) Error() string { return f.msg }
func Code(err error) string {
	if err == nil {
		return "OK"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "TASK_TIMEOUT"
	}
	var f *failure
	if errors.As(err, &f) {
		return f.code
	}
	return "INTERNAL_ERROR"
}

type promptKey struct{}

func WithPrompt(ctx context.Context, fn func(string) (string, error)) context.Context {
	return context.WithValue(ctx, promptKey{}, fn)
}
func prompt(ctx context.Context, name string) (string, error) {
	if fn, ok := ctx.Value(promptKey{}).(func(string) (string, error)); ok {
		return fn(name)
	}
	switch name {
	case "password":
		return "", &failure{"AUTH_REQUIRED", "请在本机输入 SSH 连接凭据"}
	case "pending_approval":
		return "", approval
	}
	return "", mfa
}

var (
	approval = &failure{"APPROVAL_PENDING", "请在 JumpServer 核实审批状态"}
	mfa      = &failure{"MFA_REQUIRED", "请在本机完成身份验证"}
	denied   = &failure{"POLICY_DENIED", "JumpServer 拒绝访问"}
	expired  = &failure{"AUTH_EXPIRED", "请重新登录 JumpServer"}
	invalid  = &failure{"INVALID_CONFIG", "请检查 JumpServer 配置"}
)
