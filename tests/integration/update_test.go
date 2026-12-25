package integration_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// 仅在测试构建中把发布请求映射到临时目录，不给正式程序增加下载地址开关。
func TestSelfUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("需要构建两个版本")
	}
	dir := t.TempDir()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	write := func(p string, b []byte) { t.Helper(); must(os.WriteFile(p, b, 0600)) }
	root, e := filepath.Abs("../..")
	must(e)
	stub := filepath.Join(dir, "transport.go")
	write(stub, []byte(`package update
import("net/http";"os";"path/filepath")
type localRelease struct{}
func(localRelease)RoundTrip(r *http.Request)(*http.Response,error){
 f,e:=os.Open(filepath.Join(os.Getenv("FIXTURE"),filepath.Base(r.URL.Path)))
 if e!=nil{return nil,e}
 return &http.Response{Body:f,StatusCode:200},nil
}
func init(){client.Transport=localRelease{}}
`))
	overlay := filepath.Join(dir, "overlay.json")
	b, e := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(root, "internal/update/local.go"): stub}})
	must(e)
	write(overlay, b)
	name := "jsa"
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		name += ".exe"
		ext = ".zip"
	}
	bin := filepath.Join(dir, name)
	next := filepath.Join(dir, "next-"+name)
	build := func(path, v string) {
		cmd := exec.Command("go", "build", "-overlay", overlay, "-ldflags", "-X main.version="+v, "-o", path, "./cmd/jsa")
		cmd.Dir = root
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, out)
		}
	}
	build(bin, "1.0.0")
	build(next, "1.1.0")
	testPackageUpgrade(t, bin, next)
	payload, e := os.ReadFile(next)
	must(e)
	var archive bytes.Buffer
	if ext == ".zip" {
		z := zip.NewWriter(&archive)
		w, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		must(e)
		_, e = w.Write(payload)
		must(e)
		must(z.Close())
	} else {
		g := gzip.NewWriter(&archive)
		w := tar.NewWriter(g)
		must(w.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(payload))}))
		_, e = w.Write(payload)
		must(e)
		must(w.Close())
		must(g.Close())
	}
	asset := "jsa-1.1.0-" + runtime.GOOS + "-" + runtime.GOARCH + ext
	write(filepath.Join(dir, asset), archive.Bytes())
	write(filepath.Join(dir, "latest"), []byte(`{"tag_name":"v1.1.0"}`))
	run := func(success bool, args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "USERPROFILE="+dir, "HOME="+dir, "FIXTURE="+dir)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, e := cmd.Output()
		if (e == nil) != success {
			t.Fatalf("%v: %v %s %s", args, e, out, stderr.String())
		}
		return string(bytes.TrimSpace(out))
	}
	run(true, "skills", "install", "--client", "codex", "--apply")
	run(true, "update", "--check", "--json")
	manifest := filepath.Join(dir, "checksums.txt")
	write(manifest, []byte("invalid  "+asset))
	run(false, "update", "--json")
	if run(true, "version") != "jsa 1.0.0" {
		t.Fatal("错误校验值导致旧版被替换")
	}
	write(manifest, []byte(fmt.Sprintf("%x  %s", sha256.Sum256(archive.Bytes()), asset)))
	out := run(true, "update", "--skills-layout", "suite", "--json")
	if !json.Valid([]byte(out)) || run(true, "version") != "jsa 1.1.0" {
		t.Fatal(out)
	}
	suite := filepath.Join(dir, ".agents", "skills", "jsa-suite", "SKILL.md")
	f, e := os.Open(suite)
	must(e)

	if n, e := io.Copy(io.Discard, f); e != nil || n == 0 {
		t.Fatal(n, e)
	}
	must(f.Close())
	run(true, "update", "--json")
	run(true, "update", "--force", "--skills-layout", "separate", "--json")
	if run(true, "version") != "jsa 1.1.0" {
		t.Fatal("强制更新版本不符")
	}
}
