package daemon

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/inspect"
	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
	"os"
	"sync"
	"time"
)

type server struct {
	recent map[string]Result
	order  []string
	c      config.Config
	db     *store
	client *remote.Client
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	active map[string]*job
	last   time.Time
	slots  chan struct{}
}
type job struct {
	ctx              context.Context
	cancel           context.CancelFunc
	q                Request
	a                remote.Asset
	id, scope        string
	response         chan Result
	mu               sync.Mutex
	state, challenge string
	answer           chan string
	waited, hasSlot  bool
}

func owner(c config.Config) string {
	b, _ := json.Marshal([]any{c.Path, c.Server})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func newServer(c config.Config, db *store) *server {
	db.owner = owner(c)
	ctx, cancel := context.WithCancel(context.Background())
	client := remote.New(c.Server, c.Hosts(), c.SSH.Idle)
	client.SetConnectTimeout(c.SSH.Connect)
	return &server{c: c, db: db, client: client, ctx: ctx, cancel: cancel, active: map[string]*job{}, recent: map[string]Result{}, last: time.Now(), slots: make(chan struct{}, c.Tasks.Max)}
}
func (s *server) close() { s.cancel(); s.client.Close() }
func (s *server) touch() { s.mu.Lock(); s.last = time.Now(); s.mu.Unlock() }
func (s *server) idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.active) == 0 && len(s.client.Sessions()) == 0 && time.Since(s.last) > s.c.Daemon.Idle
}
func (s *server) scope(a remote.Asset) string {
	return PolicyScope(s.c, a)
}
func PolicyScope(c config.Config, a remote.Asset) string {
	b, _ := json.Marshal([]any{c.Server, a, a.Binding})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func failure(e error) Result {
	code := remote.Code(e)
	if code == "INTERNAL_ERROR" {
		return Fail(code, "操作失败，请检查服务配置及连接")
	}
	return Fail(code, e.Error())
}
func deny() Result { return Fail("POLICY_DENIED", "当前权限不允许此操作") }
func (s *server) handle(q Request) Result {
	ctx, cancel := context.WithTimeout(s.ctx, s.c.SSH.Connect)
	defer cancel()
	switch q.Op {
	case "status", "start", "stop":
		return Success(map[string]any{"running": q.Op != "stop", "pid": os.Getpid()})

	}
	current, e := config.Load(s.c.Path)
	if e != nil || current != s.c {
		return Fail("INVALID_CONFIG", "配置已改变，请运行 jsa daemon restart")
	}
	switch q.Op {
	case "tasks", "logs", "resume", "cancel", "verify", "challenge":
		return s.task(q)
	case "login":
		if !q.Interactive {
			return deny()
		}
		return s.spawn(q, remote.Asset{})
	case "logout":
		if !q.Interactive {
			return deny()
		}
		s.mu.Lock()
		clear(s.recent)
		s.order = nil
		for _, j := range s.active {
			j.cancel()
		}
		s.mu.Unlock()
		if e := s.client.Logout(); e != nil {
			return failure(e)
		}
		return Success("已退出")
	case "auth":
		return Success(map[string]any{"logged_in": s.client.LoggedIn(), "username": s.c.Server.Username})
	case "sync":
		assets, e := s.client.Assets(ctx)
		if e != nil {
			return failure(e)
		}
		v, e := s.c.Inventory()
		if e != nil {
			return Fail("INVALID_CONFIG", e.Error())
		}
		bindings := map[string]string{}
		for _, a := range v.Assets {
			if a.Auth == "api" {
				bindings[a.ID] = a.Binding
			}
		}
		for i := range assets {
			assets[i].Binding = bindings[assets[i].ID]
			if assets[i].Binding == "" {
				assets[i].Binding = rand.Text()
			}
		}
		for _, a := range v.Assets {
			if a.Auth != "api" {
				assets = append(assets, a)
			}
		}
		v.Assets = assets
		if e = v.Save(s.c.File("assets.yaml")); e != nil {
			return Fail("INVALID_CONFIG", e.Error())
		}
		return Success(assets)
	case "sessions":
		return Success(s.client.Sessions())
	}
	v, e := s.c.Inventory()
	if e != nil {
		return Fail("INVALID_CONFIG", e.Error())
	}
	if q.Op == "policies" {
		m := map[string]string{}
		for _, a := range v.Assets {
			m[a.ID] = s.db.mode(s.scope(a))
		}
		return Success(m)
	}
	a, e := v.Find(q.Asset)
	if e != nil {
		return Fail("ASSET_NOT_FOUND", e.Error())
	}
	scope := s.scope(a)
	switch q.Op {
	case "policy":
		if q.Mode != "" {
			if !q.Interactive || q.ExpectedScope != scope {
				return deny()
			}
			if e = s.db.set(scope, q.Mode); e != nil {
				return Fail("INVALID_CONFIG", "策略更新失败")
			}
		}
		return Success(s.db.mode(scope))
	case "disconnect":
		s.client.Disconnect(a.ID)
		return Success(a.ID)
	case "session":
		for _, id := range s.client.Sessions() {
			if a.ID == id {
				return Success(true)
			}
		}
		return Success(false)
	case "exec":
		if s.db.mode(scope) == "readonly" || q.Command == "" {
			return deny()
		}
	case "inspect":
		kind := q.Kind
		if kind == "all" && q.Service != "" {
			kind = "service"
		}
		if kind != "all" {
			if _, e := inspect.Query(kind, q.Service); e != nil {
				return Fail("INVALID_CONFIG", e.Error())
			}
		}
	case "connect":
	default:
		return Fail("INVALID_CONFIG", "未知操作")
	}
	return s.spawn(q, a)
}
func (s *server) spawn(q Request, a remote.Asset) Result {
	id := rand.Text()
	ctx, cancel := context.WithTimeout(s.ctx, s.c.Tasks.Wait)
	j := &job{id: id, ctx: ctx, cancel: cancel, a: a, scope: s.scope(a), q: q, state: "running", response: make(chan Result, 8)}
	if e := s.db.create(id, a.ID, q.Op); e != nil {
		cancel()
		return Fail("INTERNAL_ERROR", "任务创建失败")
	}
	s.mu.Lock()
	s.active[id] = j
	s.mu.Unlock()
	go func() {
		defer cancel()
		r := s.run(j)
		j.mu.Lock()
		state := "completed"
		if !r.OK {
			state = "failed"
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			state = "expired"
			r = Fail("TASK_TIMEOUT", "任务超时，请核实执行结果")
		} else if ctx.Err() != nil {
			state = "cancelled"
			r = Fail("EXEC_FAILED", "已停止等待，远程结果需核实")
		}
		if r.Meta == nil {
			r.Meta = map[string]any{}
		}
		r.Meta["task_id"] = id
		saved := r
		if q.Op == "exec" {
			saved.Data = nil
			// 人工确认后原始调用可能已返回。只在本进程短期保留最近的输出。
			if j.waited && r.OK && ctx.Err() == nil {
				s.mu.Lock()
				if len(s.order) >= 4 {
					delete(s.recent, s.order[0])
					s.order = s.order[1:]
				}
				s.recent[id] = r
				s.order = append(s.order, id)
				s.mu.Unlock()
			}
		}
		if !s.db.change(id, j.state, state, saved) {
			r = Fail("INTERNAL_ERROR", "无法写入结果，请核实原任务")
			r.Meta["task_id"] = id
		}
		j.state = state
		j.mu.Unlock()
		s.mu.Lock()
		delete(s.active, id)
		s.last = time.Now()
		s.mu.Unlock()
		select {
		case j.response <- r:
		default:
		}
	}()
	select {
	case r := <-j.response:
		return r
	case <-ctx.Done():
		r := Fail("TASK_TIMEOUT", "请查询任务状态")
		r.Meta["task_id"] = id
		return r
	}
}

// 槽位由任务的执行协程管理，人工等待不占用远程并发额度。
func (s *server) enter(j *job) bool {
	if !j.hasSlot {
		select {
		case s.slots <- struct{}{}:
			j.hasSlot = true
		case <-j.ctx.Done():
			return false
		}
	}
	return j.ctx.Err() == nil && s.valid(j)
}
func (s *server) leave(j *job) {
	if j.hasSlot {
		<-s.slots
		j.hasSlot = false
	}
}
func (s *server) canExecute(j *job, confirmed bool) bool {
	if j.ctx.Err() != nil || !s.valid(j) {
		return false
	}
	switch s.db.mode(j.scope) {
	case "full":
		return !j.waited || confirmed
	case "confirm":
		return confirmed
	default:
		return false
	}
}
func (s *server) run(j *job) Result {
	defer s.leave(j)
	if !s.enter(j) {
		return deny()
	}
	q, a := j.q, j.a
	ctx := remote.WithPrompt(j.ctx, func(k string) (string, error) {
		if k == "approved" {
			if !s.enter(j) || !s.db.change(j.id, "pending_approval", "running", nil) {
				return "", errors.New("审批期间目标或任务已变更")
			}
			j.mu.Lock()
			j.state = "running"
			j.mu.Unlock()
			return "", nil
		}
		s.leave(j)
		ans, err := s.prompt(j, k)
		if err == nil && k != "pending_approval" && !s.enter(j) {
			return "", errors.New("任务不可用")
		}
		return ans, err
	})
	if q.Op == "login" {
		if e := s.client.Login(ctx, q.Key, q.Secret); e != nil {
			return failure(e)
		}
		return Success("登录成功")
	}
	if s.c.Server.Gateway == "" {
		return Fail("INVALID_CONFIG", "缺少网关地址")
	}
	if e := s.client.Connect(ctx, a, ""); e != nil {
		return failure(e)
	}
	confirmed := false
	if q.Op == "exec" {
		mode := s.db.mode(j.scope)
		if mode != "full" && mode != "confirm" {
			return deny()
		}
		if mode == "confirm" || j.waited {
			s.leave(j)
			answer, e := s.prompt(j, "confirm")
			if e != nil || answer != "yes" {
				return deny()
			}
			confirmed = true
		}
		ctx = remote.WithPrompt(remote.ReuseOnly(ctx), func(string) (string, error) {
			return "", errors.New("变更操作禁止再次验证")
		})
	}
	if !s.enter(j) {
		return deny()
	}
	if a.Auth == "api" {
		assets, e := s.client.Assets(ctx)
		if e != nil {
			return failure(e)
		}
		allowed := false
		for _, x := range assets {
			if x.ID == a.ID && x.Address == a.Address && x.Account == a.Account {
				allowed = true
			}
		}
		if !allowed {
			s.client.Disconnect(a.ID)
			return deny()
		}
	}
	if q.Op == "connect" {
		return Success(a.ID)
	}
	if q.Op == "exec" {
		if !s.canExecute(j, confirmed) {
			return deny()
		}
		out, e := s.client.Run(ctx, a, "", q.Command)
		if e != nil {
			return failure(e)
		}
		return Success(out)
	}
	query := func(k string) Result {
		if !s.enter(j) {
			return deny()
		}
		cmd, e := inspect.Query(k, q.Service)
		if e != nil {
			return Fail("INVALID_CONFIG", e.Error())
		}
		raw, e := s.client.Run(ctx, a, "", cmd)
		if e != nil {
			return failure(e)
		}
		v, e := inspect.Parse(k, raw)
		if e != nil {
			return Fail("EXEC_FAILED", e.Error())
		}
		v["asset"] = a.ID
		return Success(v)
	}
	if q.Kind != "all" {
		return query(q.Kind)
	}
	return inspectAll(q.Service, query)
}
func inspectAll(service string, query func(string) Result) Result {
	m := map[string]Result{}
	r := Success(m)
	for _, k := range inspect.Kinds {
		if k == "service" && service == "" {
			continue
		}
		m[k] = query(k)
		if !m[k].OK && r.OK {
			r = Fail(m[k].Code, "巡检存在失败项，请查看各项结果")
			r.Data = m
		}
	}
	return r
}
func (s *server) valid(j *job) bool {
	c, e := config.Load(s.c.Path)
	if e != nil || c != s.c {
		return false
	}
	if j.q.Op == "login" {
		return true
	}
	v, e := c.Inventory()
	if e != nil {
		return false
	}
	a, e := v.Find(j.a.ID)
	return e == nil && s.scope(a) == j.scope
}
