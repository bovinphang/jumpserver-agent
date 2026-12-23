package daemon

import (
	"path/filepath"
	"testing"
)

func TestRecovery(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db")
	s, e := openStore(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.create("one", "a", "disk"); e != nil {
		t.Fatal(e)
	}
	if !s.change("one", "running", "pending_mfa", nil) || s.change("one", "running", "completed", nil) {
		t.Fatal("state")
	}
	s.Close()
	s, e = openStore(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if s.change("one", "pending_mfa", "running", nil) {
		t.Fatal("replayed")
	}
}
