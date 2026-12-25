//go:build !windows

package update

import "os"

// 保留旧 inode，直到新程序通过验证。
func saveOld(path, backup string) error { return os.Link(path, backup) }
