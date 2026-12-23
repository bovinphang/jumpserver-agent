package cli

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func storageCompatible(path string) bool {
	if _, e := os.Stat(path); os.IsNotExist(e) {
		return true
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return false
	}
	defer db.Close()
	var v int
	return db.QueryRow("PRAGMA user_version").Scan(&v) == nil && v <= 1
}
