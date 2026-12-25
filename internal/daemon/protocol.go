package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/gofrs/flock"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type Request struct {
	ExpectedScope                                            string
	Op, Asset, Kind, Service, Command, ID, Secret, Key, Mode string
	Interactive, Browser, Sudo                               bool
}
type envelope struct {
	Request
	Owner string
}
type Result struct {
	OK      bool           `json:"ok"`
	Status  string         `json:"status"`
	Code    string         `json:"code"`
	Message string         `json:"message,omitempty"`
	Data    any            `json:"data,omitempty"`
	Meta    map[string]any `json:"meta,omitempty"`
}

func Success(data any) Result { return Result{OK: true, Status: "ok", Code: "OK", Data: data} }
func Fail(code, msg string) Result {
	return Result{Status: "error", Code: code, Message: msg, Meta: map[string]any{"retryable": false}}
}
func (r Result) Exit() int {
	if r.OK {
		return 0
	}
	switch r.Code {
	case "INVALID_CONFIG":
		return 2
	case "AUTH_REQUIRED", "AUTH_EXPIRED":
		return 3
	case "POLICY_DENIED":
		return 4
	case "ASSET_NOT_FOUND":
		return 5
	case "SSH_CONNECT_FAILED":
		return 6
	case "MFA_REQUIRED", "APPROVAL_PENDING", "CONFIRM_REQUIRED":
		if r.Status != "pending" {
			return 3
		}
		return 7
	case "TASK_TIMEOUT":
		return 8
	case "EXEC_FAILED":
		return 9
	}
	return 1
}
func endpoint(c config.Config) string { return c.File("runtime/jsa.sock") }
func waitExpired(ctx context.Context) bool {
	deadline, ok := ctx.Deadline()
	return ctx.Err() != nil || ok && !time.Now().Before(deadline)
}
func start(ctx context.Context, c config.Config) (net.Conn, error) {
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	cmd := exec.Command(exe, "daemon", "serve", "--config", c.Path)
	detached(cmd)
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	cmd.Process.Release()
	for i := 0; i < 60; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		if conn, e := dial(endpoint(c)); e == nil {
			return conn, nil
		}
	}
	return nil, errors.New("后台进程未就绪，请检查目录权限及配置")
}
func Call(ctx context.Context, c config.Config, q Request) Result {
	if waitExpired(ctx) {
		return Fail("TASK_TIMEOUT", "等待超时，未提交请求")
	}
	conn, e := dial(endpoint(c))
	if e != nil {
		if waitExpired(ctx) {
			return Fail("TASK_TIMEOUT", "等待超时，未提交请求")
		}
		if q.Op == "stop" || q.Op == "status" {
			return Success(map[string]bool{"running": false})
		}
		conn, e = start(ctx, c)
		if e != nil {
			if waitExpired(ctx) {
				return Fail("TASK_TIMEOUT", "等待后台启动超时，请检查 jsa daemon status")
			}
			return Fail("INTERNAL_ERROR", e.Error())
		}
	}
	defer conn.Close()
	if t, ok := ctx.Deadline(); ok {
		conn.SetDeadline(t)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	var r Result
	if json.NewEncoder(conn).Encode(envelope{q, owner(c)}) != nil || json.NewDecoder(io.LimitReader(conn, 16<<20)).Decode(&r) != nil {
		if waitExpired(ctx) {
			return Fail("TASK_TIMEOUT", "等待超时，后台任务可能仍在运行，请用 jsa tasks list 核实")
		}
		return Fail("INTERNAL_ERROR", "后台通信中断，请核实原任务，勿重复提交")
	}
	return r
}
func Serve(c config.Config) error {
	path := endpoint(c)
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	lock := flock.New(path + ".lock")
	ok, e := lock.TryLock()
	if e != nil || !ok {
		return fmt.Errorf("无法取得后台锁")
	}
	defer lock.Unlock()
	db, e := openStore(c.File("jsa.db"))
	if e != nil {
		return e
	}
	defer db.Close()
	if c.Logging.Days > 0 {
		if _, err := db.Exec("DELETE FROM tasks WHERE updated < ? AND state IN ('completed','failed','expired','cancelled')", time.Now().AddDate(0, 0, -c.Logging.Days).Unix()); err != nil {
			return err
		}
	}
	s := newServer(c, db)
	defer s.close()
	listener, e := listen(path)
	if e != nil {
		return e
	}
	defer listener.Close()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				if s.idle() {
					listener.Close()
					return
				}
			}
		}
	}()
	for {
		conn, e := listener.Accept()
		if e != nil {
			return nil
		}
		s.touch()
		go func() {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(c.Tasks.Wait + c.SSH.Connect + time.Minute))
			var q envelope
			if json.NewDecoder(io.LimitReader(conn, 2<<20)).Decode(&q) != nil {
				return
			}
			if q.Owner != db.owner && q.Op != "stop" && q.Op != "status" {
				json.NewEncoder(conn).Encode(Fail("INVALID_CONFIG", "后台实例不匹配，请重启后台"))
				return
			}
			r := s.handle(q.Request)
			json.NewEncoder(conn).Encode(r)
			if q.Op == "stop" {
				listener.Close()
			}
		}()
	}
}
