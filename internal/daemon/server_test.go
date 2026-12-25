package daemon

import (
	"context"
	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T) (*server, *job) {
	t.Helper()
	c, e := config.Load(filepath.Join(t.TempDir(), "config.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	c.Server.Username = "u"
	c.Server.Gateway = "gateway"
	c.Tasks.Max = 1
	c.Tasks.Wait = 100 * time.Millisecond
	if e = c.Save(); e != nil {
		t.Fatal(e)
	}
	a := remote.Asset{ID: "a", Name: "asset", Address: "10.0.0.1", Account: "ops", Auth: "password"}
	inv := config.Inventory{Version: 1, Assets: []remote.Asset{a}}
	if e = inv.Save(c.File("assets.yaml")); e != nil {
		t.Fatal(e)
	}
	inv, e = c.Inventory()
	if e != nil {
		t.Fatal(e)
	}
	a = inv.Assets[0]
	db, e := openStore(c.File("jsa.db"))
	if e != nil {
		t.Fatal(e)
	}
	s := newServer(c, db)
	t.Cleanup(func() { s.close(); db.Close() })
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	t.Cleanup(cancel)
	j := &job{id: "job", ctx: ctx, cancel: cancel, a: a, scope: s.scope(a), q: Request{Op: "exec", Command: "date", Sudo: true}, state: "running", response: make(chan Result, 2)}
	if e = db.create(j.id, a.ID, j.q.Op); e != nil {
		t.Fatal(e)
	}
	s.active[j.id] = j
	return s, j
}
func TestApprovalPolicy(t *testing.T) {
	s, j := fixture(t)
	if e := s.db.set(j.scope, "full"); e != nil {
		t.Fatal(e)
	}
	if !s.canExecute(j, false) {
		t.Fatal("full")
	}
	if _, e := s.prompt(j, "pending_approval"); e != nil {
		t.Fatal(e)
	}
	if (<-j.response).Code != "APPROVAL_PENDING" || s.canExecute(j, false) {
		t.Fatal("审批后仍需人工确认")
	}
	done := make(chan bool, 1)
	go func() { ans, e := s.prompt(j, "confirm"); done <- ans == "yes" && e == nil }()
	select {
	case <-j.response:
	case <-j.ctx.Done():
		t.Fatal("等待确认超时")
	}
	q := Request{Op: "challenge", ID: j.id, Interactive: true}
	v := s.handle(q).Data.(map[string]string)
	if v["account"] != "ops" || v["operation"] != "提权执行命令" || v["command"] != "date" {
		t.Fatal(v)
	}
	q.Op = "verify"
	q.Mode = "confirm"
	q.Secret = "yes"
	if !s.handle(q).OK || !<-done || !s.canExecute(j, true) {
		t.Fatal("确认失败")
	}
	if e := s.db.set(j.scope, "readonly"); e != nil || s.canExecute(j, true) {
		t.Fatal("撤权后禁止执行")
	}
	j.waited = false
	if e := s.db.set(j.scope, "confirm"); e != nil || s.canExecute(j, false) {
		t.Fatal("策略变更后须确认")
	}
}
func TestOwnerAndConfig(t *testing.T) {
	s, j := fixture(t)
	q := Request{Op: "tasks", ID: j.id}
	if !s.handle(q).OK {
		t.Fatal("未找到任务")
	}
	for _, k := range []string{"username", "gateway"} {
		c := s.c
		if k == "username" {
			c.Server.Username = "v"
		} else {
			c.Server.Gateway = "new"
		}
		if e := c.Save(); e != nil {
			t.Fatal(e)
		}
		if s.handle(q).Code != "INVALID_CONFIG" {
			t.Fatal("应拒绝已变更配置")
		}
		s.db.owner = owner(c)
		rows, e := s.db.tasks("")
		if e != nil || len(rows) != 0 || s.db.change(j.id, "running", "failed", nil) {
			t.Fatal("任务归属异常", e)
		}
	}
}
func TestAll(t *testing.T) {
	s, j := fixture(t)
	r := s.handle(Request{Op: "inspect", Asset: j.a.ID, Kind: "all", Service: "--bad"})
	if r.Code != "INVALID_CONFIG" || r.Meta["task_id"] != nil {
		t.Fatal(r)
	}
	r = inspectAll("", func(kind string) Result {
		if kind == "cpu" {
			return Fail("EXEC_FAILED", "失败")
		}
		return Success(kind)
	})
	m := r.Data.(map[string]Result)
	if r.OK || r.Code != "EXEC_FAILED" || !m["memory"].OK || m["cpu"].OK {
		t.Fatal(r)
	}
}
func TestQueueTimeout(t *testing.T) {
	s, j := fixture(t)
	if !s.enter(j) {
		t.Fatal("槽位申请失败")
	}
	defer s.leave(j)
	r := s.spawn(Request{Op: "connect"}, j.a)
	if r.Code != "TASK_TIMEOUT" || r.Meta["task_id"] == nil {
		t.Fatal(r)
	}
	for {
		s.mu.Lock()
		n := len(s.active)
		s.mu.Unlock()
		if n == 1 {
			break
		}
		if j.ctx.Err() != nil {
			t.Fatal("队列未退出")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCancelRunningTask(t *testing.T) {
	s, j := fixture(t)
	if r := s.handle(Request{Op: "cancel", ID: j.id}); !r.OK || j.ctx.Err() != context.Canceled {
		t.Fatal(r)
	}
}
