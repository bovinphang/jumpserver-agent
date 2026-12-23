package daemon

import (
	"database/sql"
	"encoding/json"
	"errors"
	_ "modernc.org/sqlite"
	"time"
)

type store struct {
	*sql.DB
	owner string
}
type Task struct {
	ID      string          `json:"task_id"`
	Asset   string          `json:"asset"`
	Kind    string          `json:"kind"`
	State   string          `json:"state"`
	Updated int64           `json:"updated"`
	Result  json.RawMessage `json:"result,omitempty"`
}

func openStore(path string) (*store, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version > 1 {
		db.Close()
		return nil, errors.New("任务数据库格式不兼容")
	}
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY,asset TEXT,kind TEXT,state TEXT,updated INTEGER,result TEXT);
 CREATE TABLE IF NOT EXISTS policies(scope TEXT PRIMARY KEY,mode TEXT);
 UPDATE tasks SET state='failed',result='{"code":"INTERRUPTED","retryable":false}' WHERE state IN ('running','pending_approval','pending_mfa','pending_confirmation');`)
	if e != nil {
		db.Close()
		return nil, e
	}
	// 无法判定旧任务归属，保持为空，不分配给当前登录者。
	var count int
	e = db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name='owner'").Scan(&count)
	if e == nil && count == 0 {
		_, e = db.Exec("ALTER TABLE tasks ADD COLUMN owner TEXT NOT NULL DEFAULT ''")
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	if _, e = db.Exec("PRAGMA user_version=1"); e != nil {
		db.Close()
		return nil, e
	}
	return &store{DB: db}, nil
}
func (s *store) create(id, asset, kind string) error {
	_, e := s.Exec("INSERT INTO tasks VALUES(?,?,?,'running',?,'null',?)", id, asset, kind, time.Now().Unix(), s.owner)
	return e
}
func (s *store) change(id, from, to string, res any) bool {
	data, e := json.Marshal(res)
	if e != nil {
		return false
	}
	r, e := s.Exec("UPDATE tasks SET state=?,updated=?,result=? WHERE id=? AND state=? AND owner=?", to, time.Now().Unix(), string(data), id, from, s.owner)
	if e != nil {
		return false
	}
	n, e := r.RowsAffected()
	return e == nil && n == 1
}
func (s *store) tasks(id string) ([]Task, error) {
	rows, e := s.Query("SELECT id,asset,kind,state,updated,result FROM tasks WHERE owner=? AND (?='' OR id=?) ORDER BY updated DESC LIMIT 100", s.owner, id, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		var raw string
		if e = rows.Scan(&t.ID, &t.Asset, &t.Kind, &t.State, &t.Updated, &raw); e != nil {
			return nil, e
		}
		t.Result = json.RawMessage(raw)
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *store) mode(scope string) string {
	var m string
	if s.QueryRow("SELECT mode FROM policies WHERE scope=?", scope).Scan(&m) != nil {
		return "readonly"
	}
	return m
}
func (s *store) set(scope, m string) error {
	if m != "readonly" && m != "confirm" && m != "full" {
		return errors.New("无效策略")
	}
	_, e := s.Exec("INSERT OR REPLACE INTO policies VALUES(?,?)", scope, m)
	return e
}
