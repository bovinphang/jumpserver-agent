package integration

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bovinphang/jumpserver-agent-cli/skills"
	"github.com/pelletier/go-toml/v2"
)

type clientPaths struct{ skills, config string }

func paths(home, client string) clientPaths {
	join := func(path string) string { return filepath.Join(home, path) }
	switch client {
	case "codex":
		base := os.Getenv("CODEX_HOME")
		if base == "" || !filepath.IsAbs(base) {
			base = join(".codex")
		}
		return clientPaths{join(".agents/skills"), filepath.Join(base, "config.toml")}
	case "claude":
		return clientPaths{join(".claude/skills"), join(".claude.json")}
	case "cursor":
		return clientPaths{join(".cursor/skills"), join(".cursor/mcp.json")}
	case "openclaw":
		return clientPaths{join(".openclaw/skills"), join(".openclaw/openclaw.json")}
	}
	return clientPaths{}
}

type change struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

func manage(home, client, kind, op string, apply bool) ([]change, error) {
	p := paths(home, client)
	if p.config == "" {
		return nil, errors.New("请选择 --client codex、claude、cursor 或 openclaw")
	}
	var changes []change
	var writes []func() error
	plan := func(path, name string, want []byte) error {
		old, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		exists := err == nil
		current := old
		var edit func(bool) ([]byte, error)
		if kind == "mcp" {
			current, want, edit, err = configEdit(client, old)
			if err != nil {
				return err
			}
			exists = current != nil
		}
		marker := filepath.Join(home, ".jsa", "integration", client, name+".sha256")
		stamp, err := os.ReadFile(marker)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		digest := func(data []byte) []byte {
			return fmt.Appendf(nil, "%x", sha256.Sum256(append([]byte(path+"\x00"), data...)))
		}
		action := "absent"
		switch {
		case exists && !bytes.Equal(stamp, digest(current)):
			action = "conflict"
		case op == "status" || op == "list":
			if exists {
				action = "installed"
			}
		case op == "uninstall":
			if exists {
				action = "uninstall"
			}
		case !exists:
			action = "install"
		case bytes.Equal(current, want):
			action = "unchanged"
		default:
			action = "update"
		}
		changes = append(changes, change{path, action})
		if action != "install" && action != "update" && action != "uninstall" {
			return nil
		}
		remove := action == "uninstall"
		next := want
		if edit != nil {
			next, err = edit(remove)
			if err != nil {
				return err
			}
		}
		writes = append(writes, func() error {
			latest, e := os.ReadFile(path)
			if e != nil && !os.IsNotExist(e) || !bytes.Equal(latest, old) || (e == nil) != (old != nil) {
				return errors.New("文件已变化，请重新预览")
			}
			if remove && kind == "skills" {
				if err := os.Remove(path); err != nil {
					return err
				}
				_ = os.Remove(filepath.Dir(path)) // 仅空目录可移除
			} else if err := replaceFile(path, next); err != nil {
				return err
			}
			if remove {
				return os.Remove(marker)
			}
			return replaceFile(marker, digest(want))
		})
		return nil
	}
	if kind == "mcp" {
		if err := plan(p.config, "mcp", nil); err != nil {
			return nil, err
		}
	} else {
		entries, err := skills.Files.ReadDir(".")
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			data, err := skills.Files.ReadFile(name + "/SKILL.md")
			if err != nil {
				return nil, err
			}
			if err = plan(filepath.Join(p.skills, name, "SKILL.md"), name, data); err != nil {
				return nil, err
			}
		}
	}
	if apply {
		for _, item := range changes {
			if item.Action == "conflict" {
				return nil, fmt.Errorf("保留非受管或已修改的配置 %s", item.Path)
			}
		}
		for _, write := range writes {
			if err := write(); err != nil {
				return nil, err
			}
		}
	}
	return changes, nil
}

func replaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".jsa-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err != nil {
		return err
	} else if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

var invalid = errors.New("无法安全编辑客户端配置，请检查格式和同名配置；JSON 客户端仅支持标准 JSON")

const block = "\n# jsa managed begin\n[mcp_servers.jsa]\ncommand = \"jsa\"\nargs = [\"mcp\", \"serve\"]\n# jsa managed end\n"

func configEdit(client string, old []byte) (current, want []byte, edit func(bool) ([]byte, error), err error) {
	if client == "codex" {
		var cfg struct {
			Servers map[string]any `toml:"mcp_servers"`
		}
		if toml.Unmarshal(old, &cfg) != nil {
			return nil, nil, nil, invalid
		}
		want = []byte(block)
		if _, ok := cfg.Servers["jsa"]; ok {
			current = []byte("unmanaged")
			if bytes.Count(old, want) == 1 {
				without := bytes.Replace(old, want, nil, 1)
				var rest struct {
					Servers map[string]any `toml:"mcp_servers"`
				}
				if toml.Unmarshal(without, &rest) == nil && rest.Servers["jsa"] == nil {
					val, _ := json.Marshal(cfg.Servers["jsa"])
					if string(val) == `{"args":["mcp","serve"],"command":"jsa"}` {
						current = want
					}
				}
			}
		}
		edit = func(remove bool) ([]byte, error) {
			data := bytes.Clone(old)
			if remove {
				data = bytes.Replace(data, want, nil, 1)
			}
			if !remove {
				data = append(data, want...)
			}
			var check map[string]any
			if toml.Unmarshal(data, &check) != nil {
				return nil, invalid
			}
			return data, nil
		}
		return
	}
	root := map[string]any{}
	if old != nil {
		dec := json.NewDecoder(bytes.NewReader(old))
		dec.UseNumber()
		if !json.Valid(old) || dec.Decode(&root) != nil || root == nil {
			return nil, nil, nil, invalid
		}
	}
	keys := []string{"mcpServers"}
	if client == "openclaw" {
		keys = []string{"mcp", "servers"}
	}
	servers := root
	for _, key := range keys {
		if _, ok := servers[key]; !ok {
			servers[key] = map[string]any{}
		}
		var ok bool
		servers, ok = servers[key].(map[string]any)
		if !ok {
			return nil, nil, nil, invalid
		}
	}
	if v, ok := servers["jsa"]; ok {
		current, _ = json.Marshal(v)
	}
	target := map[string]any{"command": "jsa", "args": []string{"mcp", "serve"}}
	want, _ = json.Marshal(target)
	edit = func(remove bool) ([]byte, error) {
		if remove {
			delete(servers, "jsa")
		} else {
			servers["jsa"] = target
		}
		data, e := json.MarshalIndent(root, "", "  ")
		return append(data, '\n'), e
	}
	return
}
