package remote

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	missingHost = &failure{"SSH_CONNECT_FAILED", "尚未信任此网关，请运行 jsa ssh trust 核实公钥"}
	changedHost = &failure{"SSH_CONNECT_FAILED", "SSH 网关公钥不匹配或已撤销，已阻止连接，请联系管理员核实"}
	writeHost   = &failure{"INVALID_CONFIG", "无法追加 known_hosts，请检查文件权限或是否有其他进程正在写入"}
)

func (c Config) GatewayAddress() string {
	return net.JoinHostPort(c.Gateway, strconv.Itoa(c.Port))
}

// Use the same OpenSSH matcher as the handshake, including hashed hostnames.
// A placeholder key lets us inspect matching records without a network request.
func (c Config) HostStatus(path string) (bool, string) {
	if c.Gateway == "" {
		return false, "请先运行 jsa init 配置 SSH 网关"
	}
	check, err := knownhosts.New(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, missingHost.Error()
	}
	if err != nil {
		return false, trust.Error()
	}
	key, _ := ssh.NewPublicKey(make(ed25519.PublicKey, ed25519.PublicKeySize))
	err = check(c.GatewayAddress(), &net.TCPAddr{}, key)
	var ke *knownhosts.KeyError
	if err == nil || (errors.As(err, &ke) && len(ke.Want) > 0) {
		return true, "已匹配本地网关记录，连接时验证公钥"
	}
	return false, missingHost.Error()
}

func hostError(err error) error {
	var ke *knownhosts.KeyError
	if errors.As(err, &ke) && len(ke.Want) == 0 {
		return missingHost
	}
	return changedHost
}

func (c Config) checkKey(path string, key ssh.PublicKey) error {
	check, err := knownhosts.New(path)
	if errors.Is(err, os.ErrNotExist) {
		return missingHost
	}
	if err != nil {
		return trust
	}
	if err = check(c.GatewayAddress(), &net.TCPAddr{}, key); err != nil {
		return hostError(err)
	}
	return nil
}

// Stop key exchange at the host key callback, before user authentication.
func (c Config) ProbeHost(ctx context.Context, path string, timeout time.Duration) (ssh.PublicKey, error) {
	if c.Gateway == "" || c.Port < 1 || c.Port > 65535 || strings.ContainsAny(c.Gateway, "*?!,|[]#@/\\") || strings.IndexFunc(c.Gateway, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addr := c.GatewayAddress()
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, connection
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	var key ssh.PublicKey
	done := errors.New("host key received")
	_, _, _, err = ssh.NewClientConn(raw, addr, &ssh.ClientConfig{HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		key = k
		return done
	}})
	if !errors.Is(err, done) || key == nil {
		return nil, connection
	}
	err = c.checkKey(path, key)
	if err == nil {
		return nil, nil
	}
	if err != missingHost {
		return nil, err
	}
	if _, cert := key.(*ssh.Certificate); cert {
		return nil, trust
	}
	return key, nil
}

// Recheck under a writer lock after the user has verified the fingerprint.
func (c Config) SaveHost(path string, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return writeHost
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return writeHost
	}
	defer os.Remove(lock.Name())
	defer lock.Close()
	if err = c.checkKey(path, key); err != missingHost {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return writeHost
	}
	line := knownhosts.Line([]string{c.GatewayAddress()}, key) + "\n"
	if info, e := f.Stat(); e != nil || !info.Mode().IsRegular() {
		f.Close()
		return writeHost
	} else if info.Size() > 0 {
		line = "\n" + line
	}
	_, err = f.WriteString(line)
	if e := f.Close(); err != nil || e != nil {
		return writeHost
	}
	return c.checkKey(path, key)
}
