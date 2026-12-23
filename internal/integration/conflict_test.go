package integration

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPreserveConflicts(t *testing.T) {
	for _, kind := range []string{"mcp", "skills"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			changes, err := manage(home, "cursor", kind, "install", false)
			if err != nil {
				t.Fatal(err)
			}
			path := changes[0].Path
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("预览写入了文件")
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			user := []byte(`{"mcpServers":{"jsa":{"command":"mine"}}}`)
			check := func(op string) {
				t.Helper()
				if err := os.WriteFile(path, user, 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := manage(home, "cursor", kind, op, true); err == nil {
					t.Fatal("未检测到冲突")
				}
				if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, user) {
					t.Fatal("用户配置被修改")
				}
			}
			check("install")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if _, err := manage(home, "cursor", kind, "install", true); err != nil {
				t.Fatal(err)
			}
			check("uninstall")
		})
	}
}
