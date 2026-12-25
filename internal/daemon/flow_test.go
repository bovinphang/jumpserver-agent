package daemon

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 模拟网关只接受测试密码，不执行客户端送来的脚本。
func TestVerifiedDisk(t *testing.T) {
	d := t.TempDir()
	c, e := config.Load(filepath.Join(d, "config.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	c.Server.Gateway = "127.0.0.1"
	c.Server.Port = l.Addr().(*net.TCPAddr).Port
	c.Server.Username = "test"
	if e = c.Save(); e != nil {
		t.Fatal(e)
	}
	asset := remote.Asset{ID: "asset", Name: "test", Address: "10.0.0.1", Account: "demo", Auth: "password"}
	if e = (config.Inventory{Version: 1, Assets: []remote.Asset{asset}}).Save(c.File("assets.yaml")); e != nil {
		t.Fatal(e)
	}
	saved, err := c.Inventory()
	if err != nil {
		t.Fatal(err)
	}
	asset = saved.Assets[0]
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	if e = os.WriteFile(c.Hosts(), []byte(knownhosts.Line([]string{l.Addr().String()}, signer.PublicKey())+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if string(p) != "fixture" {
			return nil, context.Canceled
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	go func() {
		conn, e := l.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		_, chs, reqs, e := ssh.NewServerConn(conn, cfg)
		if e != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		for ch := range chs {
			stream, req, e := ch.Accept()
			if e != nil {
				return
			}
			r := <-req
			if r == nil {
				return
			}
			r.Reply(true, nil)
			if strings.Contains(string(r.Payload), "fixture-command") {
				fmt.Fprint(stream, "fixture-output")
			}
			if strings.Contains(string(r.Payload), "df -Pk") {
				fmt.Fprintln(stream, "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/root 100 62 38 62% /")
			}
			stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			stream.Close()
		}
	}()
	db, e := openStore(c.File("jsa.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := newServer(c, db)
	defer s.close()
	if r := s.handle(Request{Op: "exec", Command: "example", Asset: "asset"}); r.Exit() != 4 {
		t.Fatal(r)
	}
	r := s.handle(Request{Op: "inspect", Kind: "disk", Asset: "asset"})
	if r.Exit() != 7 {
		t.Fatal(r)
	}
	id := r.Meta["task_id"].(string)
	q := Request{Op: "verify", ID: id, Interactive: true, Mode: "password", Secret: "fixture"}
	if r = s.handle(q); !r.OK {
		t.Fatal(r)
	}
	if s.handle(q).OK {
		t.Fatal("重复验证")
	}
	for i := 0; i < 200; i++ {
		v, e := db.tasks(id)
		if e != nil || len(v) != 1 {
			t.Fatal(e)
		}
		if v[0].State == "completed" && strings.Contains(string(v[0].Result), `"usage_percent":62`) {
			for _, mode := range []string{"full", "readonly"} {
				if r := s.handle(Request{Op: "policy", Mode: mode, Interactive: true, ExpectedScope: s.scope(asset), Asset: asset.ID}); !r.OK {
					t.Fatal(r)
				}
				r := s.handle(Request{Op: "exec", Asset: asset.ID, Command: "fixture-command"})
				if mode == "full" && (!r.OK || r.Data != "fixture-output") || mode == "readonly" && r.Exit() != 4 {
					t.Fatal(mode, r)
				}
			}
			if r := s.handle(Request{Op: "disconnect", Asset: asset.ID}); !r.OK || len(s.client.Sessions()) != 0 {
				t.Fatal(r)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("未恢复磁盘查询")
}

func TestPolicyRequiresUnchangedAsset(t *testing.T) {
	s, j := fixture(t)
	q := Request{Op: "policy", Interactive: true, Asset: j.a.ID, Mode: "full", ExpectedScope: j.scope}
	inv, e := s.c.Inventory()
	if e != nil {
		t.Fatal(e)
	}
	inv.Assets[0].Address = "10.0.0.99"
	if e = inv.Save(s.c.File("assets.yaml")); e != nil {
		t.Fatal(e)
	}
	if r := s.handle(q); r.Exit() != 4 {
		t.Fatalf("目标变化后仍可授权: %+v", r)
	}
	q.ExpectedScope = s.scope(inv.Assets[0])
	if r := s.handle(q); !r.OK {
		t.Fatal(r)
	}
	inv.Assets[0].Binding = rand.Text()
	if e = inv.Save(s.c.File("assets.yaml")); e != nil {
		t.Fatal(e)
	}
	if r := s.handle(Request{Op: "policy", Asset: j.a.ID}); r.Data != "readonly" {
		t.Fatal("重新登记不得继承先前授权", r)
	}
}
