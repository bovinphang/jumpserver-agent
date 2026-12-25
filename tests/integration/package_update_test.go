package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// npm/pnpm 替身只操作临时目录，Node 使用真实模块解析。
func testPackageUpgrade(t *testing.T, old, next string) {
	t.Helper()
	node, e := exec.LookPath("node")
	if e != nil {
		t.Fatal(e)
	}
	for _, pm := range []string{"npm", "pnpm"} {
		t.Run(pm, func(t *testing.T) {
			dir := t.TempDir()
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			write := func(p, s string) { must(os.MkdirAll(filepath.Dir(p), 0700)); must(os.WriteFile(p, []byte(s), 0700)) }
			platform, e := exec.Command(node, "-p", "process.platform+'-'+process.arch").Output()
			must(e)
			pkg := filepath.Join(dir, "node_modules", "@bovinphang", "jumpserver-agent-cli")
			target := pkg + "-" + strings.TrimSpace(string(platform))
			write(filepath.Join(pkg, "package.json"), "{}")
			write(filepath.Join(target, "package.json"), "{}")
			bin := filepath.Join(target, filepath.Base(old))
			copyProgram := func(from, to string) { b, e := os.ReadFile(from); must(e); must(os.WriteFile(to, b, 0700)) }
			copyProgram(old, bin)
			write(filepath.Join(dir, "pm.js"), `const fs=require('fs'),p=require('path');
const [pm,cmd,flag,spec]=process.argv.slice(2);
if(pm!==process.env.PM)process.exit(1);
if(cmd==='root')console.log(p.join(__dirname,'node_modules'));
else if(cmd==='view')console.log('1.1.0');
else if(cmd===(pm==='npm'?'install':'add')&&flag==='-g'&&spec==='@bovinphang/jumpserver-agent-cli@1.1.0'){
const bin=process.env.TARGET;fs.renameSync(bin,bin+'.old');fs.copyFileSync(process.env.NEXT,bin);
}else process.exit(2)`)
			for _, tool := range []string{"npm", "pnpm"} {
				if runtime.GOOS == "windows" {
					write(filepath.Join(dir, tool+".cmd"), "@echo off\r\nnode \"%~dp0pm.js\" "+tool+" %*\r\n")
				} else {
					write(filepath.Join(dir, tool), "#!/bin/sh\nexec node \"$MOCK/pm.js\" "+tool+" \"$@\"\n")
				}
			}
			if runtime.GOOS == "windows" {
				copyProgram(node, filepath.Join(dir, "node.exe"))
			} else {
				must(os.Symlink(node, filepath.Join(dir, "node")))
			}
			cmd := exec.Command(bin, "update", "--json")
			cmd.Env = append(os.Environ(), "USERPROFILE="+dir, "HOME="+dir, "TARGET="+bin, "NEXT="+next, "MOCK="+dir, "PM="+pm, "PATH="+dir)
			out, e := cmd.CombinedOutput()
			if e != nil || !strings.Contains(string(out), `"channel":"`+pm+`"`) || !strings.Contains(string(out), `"updated":true`) {
				t.Fatalf("%s %v", out, e)
			}
		})
	}
}
