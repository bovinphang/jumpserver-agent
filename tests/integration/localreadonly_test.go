package integration_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/bovinphang/jumpserver-agent-cli/internal/config"
	"github.com/bovinphang/jumpserver-agent-cli/internal/remote"
)

func TestLocalReadonly(t *testing.T) {
	id, addr, bin := os.Getenv("JSA_TEST_ASSET_ID"), os.Getenv("JSA_TEST_ASSET_IP"), os.Getenv("JSA_TEST_BINARY")
	if id == "" || addr == "" || bin == "" {
		t.Skip("仅显式指定测试资产、地址及程序时运行只读巡检")
	}
	c, e := config.Load("")
	if e != nil {
		t.Fatal(e)
	}
	inv, e := c.Inventory()
	if e != nil {
		t.Fatal(e)
	}

	a, e := inv.Find(id)
	if e != nil || a.Address != addr {
		t.Fatal("地址不符")
	}
	c.SSH.Known = c.Hosts()
	c.Path = filepath.Join(t.TempDir(), "config.yaml")
	inv.Assets = []remote.Asset{a}
	if c.Save() != nil || inv.Save(c.File("assets.yaml")) != nil {
		t.Fatal("隔离配置失败")
	}
	run := func(args ...string) *exec.Cmd {
		return exec.CommandContext(t.Context(), bin, append([]string{"--config", c.Path, "--json", "--timeout", "60s"}, args...)...)
	}
	defer func() { run("daemon", "stop").Run(); time.Sleep(time.Second) }()
	for _, k := range []string{"system", "cpu", "memory", "disk", "network", "service", "all", "all-service"} {
		args := []string{"inspect", k, id}
		if k == "all-service" {
			args[1] = "all"
		}
		if k == "service" || k == "all-service" {
			args = append(args, "--service", "sshd")
		}
		raw, err := run(args...).Output()
		var r struct {
			OK   bool
			Code string
			Data map[string]json.RawMessage
		}
		if json.Unmarshal(raw, &r) != nil {
			t.Fatal("输出非 JSON")
		}
		t.Log(k, r.Code, len(r.Data))
		if err != nil || !r.OK || len(r.Data) == 0 {
			t.Fail()
			if r.Code == "API_RATE_LIMITED" {
				break
			}
		}
	}
}
