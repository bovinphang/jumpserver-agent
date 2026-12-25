package integration

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncLayoutsAndConflict(t *testing.T) {
	home := t.TempDir()
	for _, client := range []string{"codex", "cursor"} {
		if _, e := manage(home, client, "skills", "install", true); e != nil {
			t.Fatal(e)
		}
	}
	path := filepath.Join(paths(home, "codex").skills, "jsa-assets", "SKILL.md")
	if e := os.WriteFile(path, []byte("local"), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := Sync(home, "suite", false, false)
	if e == nil || r[0].Status != "failed" || r[2].Status != "updated" || r[1].Status != "not_installed" {
		t.Fatal(r, e)
	}
	if b, _ := os.ReadFile(path); string(b) != "local" {
		t.Fatal("本地修改丢失")
	}
	r, e = Sync(home, "suite", true, false)
	if e != nil || r[2].Status != "unchanged" {
		t.Fatal(r, e)
	}
	if b, _ := os.ReadFile(filepath.Join(r[0].Backup, "jsa-assets", "SKILL.md")); string(b) != "local" {
		t.Fatal("备份错误")
	}
	suitePath := filepath.Join(paths(home, "codex").skills, suite, "SKILL.md")
	if b, e := os.ReadFile(suitePath); e != nil || !bytes.Contains(b, []byte("## jsa-assets")) || bytes.Contains(b, []byte("../jsa-shared")) {
		t.Fatal("合集错误", e)
	}
	if items, e := manage(home, "codex", "skills", "list", false); e != nil || len(items) != 1 {
		t.Fatal(items, e)
	}
	if _, e = Sync(home, "separate", false, true); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("检查改动了文件")
	}
	if _, e = Sync(home, "separate", false, false); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(suitePath); !os.IsNotExist(e) {
		t.Fatal("旧布局残留")
	}
}
func TestSkillRollback(t *testing.T) {
	p := filepath.Join(t.TempDir(), "skill")
	if e := applyChanges([]mutation{{p, nil, []byte("new")}, {p, nil, []byte("other")}}); e == nil {
		t.Fatal("未识别并发改动")
	}
	if _, e := os.Stat(p); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
