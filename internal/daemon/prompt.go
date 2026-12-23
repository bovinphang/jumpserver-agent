package daemon

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

func (s *server) task(q Request) Result {
	s.mu.Lock()
	j := s.active[q.ID]
	s.mu.Unlock()
	if q.Op == "tasks" || q.Op == "logs" || q.Op == "resume" {
		rows, e := s.db.tasks(q.ID)
		if e != nil {
			return Fail("INTERNAL_ERROR", "查询任务失败")
		}
		if q.ID == "" {
			return Success(rows)
		}
		if len(rows) == 0 {
			return Fail("ASSET_NOT_FOUND", "找不到任务")
		}
		if q.Op == "logs" {
			rows[0].Result = nil
		} else if rows[0].State == "completed" {
			s.mu.Lock()
			recent, ok := s.recent[q.ID]
			s.mu.Unlock()
			if ok {
				rows[0].Result, _ = json.Marshal(recent)
			}
		}
		return Success(rows[0])
	}
	if j == nil {
		return Fail("ASSET_NOT_FOUND", "任务不存在或已结束")
	}
	if q.Op == "cancel" {
		j.cancel()
		return Success(q.ID)
	}
	if !q.Interactive {
		return deny()
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.answer == nil || j.ctx.Err() != nil || !s.valid(j) {
		return Fail("INVALID_CONFIG", "当前没有可接手的验证")
	}
	if q.Op == "challenge" {
		v := map[string]string{"type": j.challenge, "asset": j.a.ID, "account": j.a.Account, "address": j.a.Address, "gateway": s.c.Server.Gateway}
		if j.challenge == "confirm" {
			v["command"] = j.q.Command
			v["operation"] = operation(j)
			v["mode"] = s.db.mode(j.scope)
		}
		return Success(v)
	}
	if q.Mode != j.challenge || q.Secret == "" {
		return deny()
	}
	j.answer <- q.Secret
	j.answer = nil
	return Success(q.ID)
}
func (s *server) prompt(j *job, k string) (string, error) {
	j.waited = true
	state, code := "pending_mfa", "MFA_REQUIRED"
	if k == "pending_approval" {
		state, code = k, "APPROVAL_PENDING"
	}
	if k == "confirm" {
		state, code = "pending_confirmation", "CONFIRM_REQUIRED"
	}
	ch := make(chan string, 1)
	j.mu.Lock()
	if !s.db.change(j.id, j.state, state, nil) {
		j.mu.Unlock()
		return "", errors.New("任务不可用")
	}
	j.state = state
	j.challenge = k
	if k != "pending_approval" {
		j.answer = ch
	}
	j.mu.Unlock()
	r := Result{Status: "pending", Code: code, Message: "请在本机验证，使用 jsa tasks status 查看进度", Meta: map[string]any{"task_id": j.id, "retryable": false, "next_action": "wait_for_verification"}}
	if k == "pending_approval" {
		r.Message = "请在 JumpServer 完成审批"
		r.Meta["next_action"] = "wait_for_approval"
	}
	select {
	case j.response <- r:
	default:
	}
	if k == "pending_approval" {
		return "", nil
	}
	if j.q.Browser {
		stop := s.browser(j, k)
		defer stop()
	}
	select {
	case <-j.ctx.Done():
		return "", j.ctx.Err()
	case ans := <-ch:
		j.mu.Lock()
		defer j.mu.Unlock()
		if !s.valid(j) || !s.db.change(j.id, j.state, "running", nil) {
			return "", errors.New("校验失效")
		}
		j.state = "running"
		j.challenge = ""
		return ans, nil
	}
}

func operation(j *job) string {
	if j.q.Sudo {
		return "提权执行命令"
	}
	return "执行命令"
}

var form = template.Must(template.New("verify").Parse(`<!doctype html><html lang="zh"><meta charset="utf-8"><title>jsa 本机验证</title><main style="max-width:38rem;margin:10vh auto;font:18px system-ui"><h1>JumpServer 本机验证</h1><p>网关 {{.Gateway}} · 资产 {{.Asset}} {{.Address}} · 账号 {{.Account}}</p><p>仅在本人发起请求后继续。{{.Label}}</p><pre style="white-space:pre-wrap">{{.Command}}</pre><form method="post"><input name="value" type="password" required autocomplete="off"><button>提交验证</button></form></main></html>`))

func (s *server) browser(j *job, k string) func() {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return func() {}
	}
	host := l.Addr().String()
	path := "/" + rand.Text()
	origin := "http://" + host
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
		if r.Host != host || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" {
			label, cmd := "请输入动态验证码", ""
			if k == "password" {
				label = "请输入 SSH 密码或临时连接密码"
			}
			if k == "confirm" {
				label = fmt.Sprintf("权限 %s，%s，输入 yes 确认执行", s.db.mode(j.scope), operation(j))
				cmd = fmt.Sprintf("%q", j.q.Command)
			}
			form.Execute(w, map[string]string{"Gateway": s.c.Server.Gateway, "Asset": j.a.ID, "Address": j.a.Address, "Account": j.a.Account, "Label": label, "Command": cmd})
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != origin {
			http.Error(w, "拒绝请求", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if !s.task(Request{Op: "verify", ID: j.id, Interactive: true, Mode: k, Secret: r.PostFormValue("value")}).OK {
			http.Error(w, "验证已失效", 410)
			return
		}
		fmt.Fprint(w, "已提交，请关闭本页。")
	})
	go srv.Serve(l)
	url := origin + path
	cmd := exec.Command("xdg-open", url)
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	}
	go cmd.Run()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}
}
