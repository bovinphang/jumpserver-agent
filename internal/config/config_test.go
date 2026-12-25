package config

import (
	"path/filepath"
	"testing"

	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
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

func TestFindAPIAssetID(t *testing.T) {
	v := Inventory{Assets: []remote.Asset{{ID: "node:通用推送账号", Auth: "api", Name: "linux"}, {ID: "manual:local", Auth: "agent"}}}
	for _, id := range []string{"node", "node:通用推送账号", "linux"} {
		if a, err := v.Find(id); err != nil || a.ID != v.Assets[0].ID {
			t.Fatal(id, err)
		}
	}
	for _, id := range []string{"nod", "manual", "node:other"} {
		if _, err := v.Find(id); err == nil {
			t.Fatal(id)
		}
	}
	v.Assets = append(v.Assets, remote.Asset{ID: "node:second", Auth: "api"})
	if _, err := v.Find("node"); err == nil {
		t.Fatal("多账号必须明确指定")
	}
	if a, err := v.Find("node:second"); err != nil || a.ID != "node:second" {
		t.Fatal(err)
	}
	v.Assets = append(v.Assets, remote.Asset{ID: "node"})
	if a, err := v.Find("node"); err != nil || a.ID != "node" {
		t.Fatal(err)
	}
}
