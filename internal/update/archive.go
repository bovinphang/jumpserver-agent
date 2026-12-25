package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const limit = 256 << 20

func asset(v, system, arch string) string {
	ext := ".tar.gz"
	if system == "windows" {
		ext = ".zip"
	}
	return "jsa-" + v + "-" + system + "-" + arch + ext
}
func checkSum(manifest, name, sum string) error {
	matches := 0
	for _, line := range strings.Split(manifest, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[1] == name {
			matches++
			if f[0] != sum {
				return fmt.Errorf("SHA-256 校验失败")
			}
		}
	}
	if matches != 1 {
		return fmt.Errorf("校验清单缺少唯一记录 %s", name)
	}
	return nil
}
func unpack(path string, out io.Writer) error {
	copyBin := func(r io.Reader) error {
		n, e := io.Copy(out, io.LimitReader(r, limit+1))
		if n == 0 || n > limit {
			return fmt.Errorf("程序大小无效")
		}
		return e
	}
	if strings.HasSuffix(path, ".zip") {
		z, e := zip.OpenReader(path)
		if e != nil {
			return e
		}
		defer z.Close()
		for _, f := range z.File {
			if f.Name == "jsa.exe" && f.Mode().IsRegular() {
				src, e := f.Open()
				if e != nil {
					return e
				}
				defer src.Close()
				return copyBin(src)
			}
		}
	} else {
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		defer f.Close()
		gz, e := gzip.NewReader(f)
		if e != nil {
			return e
		}
		defer gz.Close()
		t := tar.NewReader(io.LimitReader(gz, limit))
		for {
			h, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if h.Name == "jsa" && h.Typeflag == tar.TypeReg {
				return copyBin(t)
			}
		}
	}
	return fmt.Errorf("归档缺少 jsa")
}

func install(ctx context.Context, path, v, system, arch string) error {
	dir, e := os.MkdirTemp(filepath.Dir(path), ".jsa-update-")
	if e != nil {
		return e
	}
	defer os.Remove(dir)
	base := "https://github.com/" + repo + "/releases/download/v" + v + "/"
	name := asset(v, system, arch)
	var manifest strings.Builder
	if e = fetch(ctx, base+"checksums.txt", &manifest, 1<<20); e != nil {
		return e
	}
	file := filepath.Join(dir, name)
	f, e := os.Create(file)
	if e != nil {
		return e
	}
	defer os.Remove(file)
	hash := sha256.New()
	e = fetch(ctx, base+name, io.MultiWriter(f, hash), limit)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	if e = checkSum(manifest.String(), name, fmt.Sprintf("%x", hash.Sum(nil))); e != nil {
		return e
	}
	candidate := filepath.Join(dir, filepath.Base(path))
	f, e = os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if e != nil {
		return e
	}
	defer os.Remove(candidate)
	e = unpack(file, f)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	if e = verify(ctx, candidate, v); e != nil {
		return e
	}
	return replace(path, candidate, filepath.Join(dir, "previous"), func() error { return verify(ctx, path, v) })
}

func replace(path, next, backup string, validate func() error) error {
	if e := saveOld(path, backup); e != nil {
		return e
	}
	e := os.Rename(next, path)
	if e == nil {
		e = validate()
	}
	if e != nil {
		if err := os.Rename(backup, path); err != nil {
			return fmt.Errorf("%w，恢复失败，请将 %s 还原至 %s: %v", e, backup, path, err)
		}
		return e
	}
	_ = os.Remove(backup)
	return nil
}
