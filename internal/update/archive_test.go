package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestArchives(t *testing.T) {
	for _, system := range []string{"linux", "darwin", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := asset("1.2.3", system, arch)
			var b bytes.Buffer
			if system == "windows" {
				z := zip.NewWriter(&b)
				w, _ := z.Create("jsa.exe")
				w.Write([]byte("bin"))
				z.Close()
			} else {
				g := gzip.NewWriter(&b)
				w := tar.NewWriter(g)
				w.WriteHeader(&tar.Header{Name: "jsa", Size: 3, Mode: 0755})
				w.Write([]byte("bin"))
				w.Close()
				g.Close()
			}
			p := filepath.Join(t.TempDir(), name)
			if e := os.WriteFile(p, b.Bytes(), 0600); e != nil {
				t.Fatal(e)
			}
			var got bytes.Buffer
			if e := unpack(p, &got); e != nil || got.String() != "bin" {
				t.Fatal(name, e)
			}
			line := "sum  " + name + "\n"
			if checkSum(line, name, "sum") != nil || checkSum(line+line, name, "sum") == nil || checkSum(line, name, "bad") == nil {
				t.Fatal(name)
			}
		}
	}
}
func TestReplaceRollback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jsa")
	next := path + ".next"
	for _, fail := range []bool{true, false} {
		if e := os.WriteFile(path, []byte("old"), 0600); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(next, []byte("new"), 0600); e != nil {
			t.Fatal(e)
		}
		e := replace(path, next, path+".bak", func() error {
			if fail {
				return errors.New("version")
			}
			return nil
		})
		got, _ := os.ReadFile(path)
		if fail != (e != nil) || fail && string(got) != "old" || !fail && string(got) != "new" {
			t.Fatal(string(got), e)
		}
	}
}
