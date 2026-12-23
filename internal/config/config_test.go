package config

import (
	"path/filepath"
	"testing"
)

func TestConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cfg.yaml")
	c, e := Load(p)
	if e != nil || c.Tasks.Max != 5 {
		t.Fatal(e)
	}
	c.Server.URL = "http://example.org"
	if c.Save() == nil {
		t.Fatal("insecure")
	}
	c.Server.URL = "https://example.org"
	if e = c.Save(); e != nil {
		t.Fatal(e)
	}
	if _, e = Load(p); e != nil {
		t.Fatal(e)
	}
}
func TestParseSSH(t *testing.T) {
	host, port, user, e := ParseSSH("ssh -p 2222 user#linux#id@jump.test")
	if host != "jump.test" || port != 2222 || user != "user#linux#id" || e != nil {
		t.Fatal(host, port, user, e)
	}
	for _, bad := range []string{"ssh a@b cmd", "ssh -o ProxyCommand=x a@b", "ssh user@host;evil", "ssh -p -1 a@b"} {
		if _, _, _, e := ParseSSH(bad); e == nil {
			t.Fatal(bad)
		}
	}
}
