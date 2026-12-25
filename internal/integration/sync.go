package integration

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bovinphang/jumpserver-agent-cli/skills"
)

const suite = "jsa-suite"

type skillFile struct {
	name string
	data []byte
}

func bundled(combined bool) ([]skillFile, error) {
	entries, e := skills.Files.ReadDir(".")
	if e != nil {
		return nil, e
	}
	var files []skillFile
	var body strings.Builder
	body.WriteString("---\nname: jsa-suite\ndescription: 使用 JumpServer CLI 进行认证、资产查询、巡检、任务管理与命令执行\n---\n")
	for _, entry := range entries {
		name := entry.Name()
		data, e := skills.Files.ReadFile(name + "/SKILL.md")
		if e != nil {
			return nil, e
		}
		files = append(files, skillFile{name, data})
		_, content, ok := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n---")
		if !ok {
			return nil, fmt.Errorf("无效技能 %s", name)
		}
		fmt.Fprintf(&body, "\n## %s\n%s\n", name, strings.TrimSpace(content))
	}
	if !combined {
		return files, nil
	}
	s := body.String()
	for _, f := range files {
		s = strings.ReplaceAll(s, "../"+f.name+"/SKILL.md", "#"+f.name)
	}
	return []skillFile{{suite, []byte(s)}}, nil
}

type SyncResult struct {
	Client string `json:"client"`
	Layout string `json:"layout"`
	Status string `json:"status"`
	Backup string `json:"backup,omitempty"`
	Error  string `json:"error,omitempty"`
}

func Sync(home, layout string, force, check bool) ([]SyncResult, error) {
	var results []SyncResult
	var failures []error
	for _, client := range []string{"codex", "claude", "cursor", "openclaw"} {
		r := SyncResult{Client: client, Layout: layout, Status: "not_installed"}
		if e := syncClient(home, &r, force, check); e != nil {
			r.Status = "failed"
			r.Error = e.Error()
			failures = append(failures, fmt.Errorf("%s: %w", client, e))
		}
		results = append(results, r)
	}
	return results, errors.Join(failures...)
}

type mutation struct {
	path      string
	old, next []byte
}

func readOptional(path string) ([]byte, error) {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return nil, nil
	}
	return b, e
}
func writeOptional(path string, b []byte) error {
	if b == nil {
		return os.Remove(path)
	}
	return replaceFile(path, b)
}
func applyChanges(changes []mutation) (err error) {
	done := 0
	defer func() {
		if err != nil {
			for i := done - 1; i >= 0; i-- {
				m := changes[i]
				err = errors.Join(err, writeOptional(m.path, m.old))
			}
		}
	}()
	for _, m := range changes {
		now, e := readOptional(m.path)
		if e != nil {
			return e
		}
		if (now == nil) != (m.old == nil) || !bytes.Equal(now, m.old) {
			return fmt.Errorf("文件已变化 %s", m.path)
		}
		if e = writeOptional(m.path, m.next); e != nil {
			return e
		}
		done++
	}
	return nil
}

func syncClient(home string, r *SyncResult, force, check bool) error {
	base := paths(home, r.Client).skills
	state := filepath.Join(home, ".jsa", "integration", r.Client)
	files, e := bundled(false)
	if e != nil {
		return e
	}
	combined, e := bundled(true)
	if e != nil {
		return e
	}
	files = append(files, combined...)
	installed := false
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(state, f.name+".sha256")); err == nil {
			installed = true
			if r.Layout == "" && f.name == suite {
				r.Layout = "suite"
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if !installed {
		return nil
	}
	if r.Layout == "" {
		r.Layout = "separate"
	}
	var changes []mutation
	var conflicts []mutation
	for _, f := range files {
		dir := filepath.Join(base, f.name)
		path := filepath.Join(dir, "SKILL.md")
		marker := filepath.Join(state, f.name+".sha256")
		stamp, e := readOptional(marker)
		if e != nil {
			return e
		}
		wanted := (r.Layout == "suite") == (f.name == suite)
		if !wanted && stamp == nil {
			continue
		}
		for _, p := range []string{dir, path} {
			if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("跳过符号链接 %s", p)
			}
		}
		old, e := readOptional(path)
		if e != nil {
			return e
		}
		var next, tag []byte
		if wanted {
			next = f.data
			tag = skillDigest(path, next)
		}
		if old != nil && !bytes.Equal(stamp, skillDigest(path, old)) {
			if stamp == nil {
				return fmt.Errorf("保留非受管文件 %s", path)
			}
			conflicts = append(conflicts, mutation{path, old, next})
		}
		if !bytes.Equal(old, next) || (old == nil) != (next == nil) {
			changes = append(changes, mutation{path, old, next})
		}
		if !bytes.Equal(stamp, tag) || (stamp == nil) != (tag == nil) {
			changes = append(changes, mutation{marker, stamp, tag})
		}
	}
	r.Status = "unchanged"
	if len(conflicts) > 0 {
		var names []string
		for _, m := range conflicts {
			names = append(names, m.path)
		}
		if !force || check {
			return fmt.Errorf("本地修改 %s，请检查后使用 --force", strings.Join(names, ", "))
		}
		r.Backup, e = os.MkdirTemp(state, "backup-")
		if e != nil {
			return e
		}
		for _, m := range conflicts {
			if e = replaceFile(filepath.Join(r.Backup, filepath.Base(filepath.Dir(m.path)), "SKILL.md"), m.old); e != nil {
				return e
			}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	r.Status = "pending"
	if check {
		return nil
	}
	// 先写入新版，再删除旧布局。只清理受管文件，保留用户的其他内容。
	var ordered []mutation
	for _, remove := range []bool{false, true} {
		for _, m := range changes {
			if (m.next == nil) == remove {
				ordered = append(ordered, m)
			}
		}
	}
	if e = applyChanges(ordered); e != nil {
		return e
	}
	for _, m := range changes {
		if m.next == nil && filepath.Base(m.path) == "SKILL.md" {
			_ = os.Remove(filepath.Dir(m.path))
		}
	}
	r.Status = "updated"
	return nil
}
