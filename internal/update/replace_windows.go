package update

import "os"

// Windows 运行中的程序必须先改名。
func saveOld(path, backup string) error { return os.Rename(path, backup) }
