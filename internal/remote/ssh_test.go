package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestSSH(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(privateKey)
	cfg := &ssh.ServerConfig{PasswordCallback: func(m ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		if m.User() != "test@root@10.0.0.1" || string(pw) != "test" {
			return nil, denied
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var count atomic.Int32
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, chs, reqs, e := ssh.NewServerConn(conn, cfg)
				if e != nil {
					return
				}
				count.Add(1)
				go ssh.DiscardRequests(reqs)
				for ch := range chs {
					s, rs, e := ch.Accept()
					if e != nil {
						return
					}
					r := <-rs
					if r == nil {
						return
					}
					var payload struct{ Command string }
					_ = ssh.Unmarshal(r.Payload, &payload)
					status := uint32(0)
					// 地址两侧必须有分隔符，避免将 10.0.0.10 误判为 10.0.0.1。
					if !strings.Contains(payload.Command, "hostname -I") || !strings.Contains(payload.Command, "id -un") || !strings.Contains(payload.Command, "' 10.0.0.1 '") {
						status = 97
					}
					r.Reply(true, nil)
					fmt.Fprint(s, "ok")
					s.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
					s.Close()
				}
			}()
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	p, _ := strconv.Atoi(port)
	file := filepath.Join(t.TempDir(), "known_hosts")
	c := New(Config{Gateway: host, Port: p, Username: "test"}, file, 0)
	defer c.Close()
	a := Asset{ID: "local", Address: "10.0.0.1", Account: "root", Auth: "password"}
	ctx := context.Background()
	if err := c.Connect(ctx, a, "test"); err == nil {
		t.Fatal("未校验网关")
	}
	key, err := c.cfg.ProbeHost(ctx, file, 5*time.Second)
	if err != nil || key == nil || ssh.FingerprintSHA256(key) != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatal("探测失败", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("确认前写入文件")
	}
	if err := c.cfg.SaveHost(file, key); err != nil {
		t.Fatal(err)
	}
	if ok, _ := c.cfg.HostStatus(file); !ok {
		t.Fatal("未匹配网关")
	}
	other := c.cfg
	other.Port++
	if ok, _ := other.HostStatus(file); ok {
		t.Fatal("端口错误")
	}
	if k, e := c.cfg.ProbeHost(ctx, file, 5*time.Second); k != nil || e != nil {
		t.Fatal("重复确认", e)
	}
	before, _ := os.ReadFile(file)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	changed, _ := ssh.NewPublicKey(pub)
	if err := c.cfg.SaveHost(file, changed); err != changedHost {
		t.Fatal("未拦截冲突", err)
	}
	if err := c.cfg.SaveHost(file, key); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(file); string(before) != string(after) {
		t.Fatal("重复写入")
	}
	if err := c.Connect(ctx, a, "test"); err != nil {
		t.Fatal(err)
	}
	if out, err := c.Run(ReuseOnly(ctx), a, "", "true"); err != nil || out != "ok" || count.Load() != 1 {
		t.Fatal(out, err, count.Load())
	}
	c.Disconnect(a.ID)
	if _, err := c.Run(ReuseOnly(ctx), a, "test", "true"); Code(err) != "SSH_CONNECT_FAILED" || count.Load() != 1 {
		t.Fatal("禁止隐式重连", err)
	}
	a.Address = "10.0.0.2"
	a.Route = "test@root@10.0.0.1"
	if _, err := c.Run(ctx, a, "test", "true"); err == nil {
		t.Fatal("目标地址未校验")
	}
}

func TestBoundedConcurrent(t *testing.T) {
	var b bounded
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				b.Write([]byte("abcd"))
			}
		})
	}
	wg.Wait()
	if b.buf.Len() != 32000 || b.overflow {
		t.Fatal(b.buf.Len())
	}
}
