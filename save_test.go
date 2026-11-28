package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, p, v string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(v), 0600); e != nil {
		t.Fatal(e)
	}
}
func get(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestBackupRestore(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	p := filepath.Join(s.saves, "slot", "save.es3")
	other := filepath.Join(filepath.Dir(s.saves), "settings.json")
	put(t, p, "first")
	put(t, other, "settings")
	if n, e := s.backup(ok); e != nil || n != 1 {
		t.Fatalf("backup %d %v", n, e)
	}
	snap, e := s.latest()
	if e != nil || snap == "" {
		t.Fatal(snap, e)
	}
	put(t, p, "second")
	put(t, filepath.Join(s.saves, "new.es3"), "new")
	if n, e := s.restore(snap, ok); e != nil || n != 1 {
		t.Fatalf("restore %d %v", n, e)
	}
	if get(t, p) != "first" || get(t, other) != "settings" {
		t.Fatal("wrong data")
	}
	if _, e = os.Stat(filepath.Join(s.saves, "new.es3")); !os.IsNotExist(e) {
		t.Fatal("extra file retained")
	}
	if get(t, filepath.Join(snap, "slot", "save.es3")) != "first" {
		t.Fatal("backup changed")
	}
	for _, root := range []string{s.recovery, s.staging} {
		entries, e := os.ReadDir(root)
		if e != nil || len(entries) != 0 {
			t.Fatal("unexpected recovery or staging data", root, entries, e)
		}
	}

}
func TestGuardAndRollback(t *testing.T) {
	s := newStore(t.TempDir())
	p := filepath.Join(s.saves, "save.es3")
	put(t, p, "first")
	ok := func() error { return nil }
	denied := func() error { return errors.New("game running") }
	if _, e := s.backup(denied); e == nil {
		t.Fatal("guard ignored")
	}
	if _, e := s.backup(ok); e != nil {
		t.Fatal(e)
	}
	snap, _ := s.latest()
	put(t, p, "second")
	calls := 0
	guard := func() error {
		calls++
		if calls == 3 {
			return denied()
		}
		return nil
	}
	if _, e := s.restore(snap, guard); e == nil {
		t.Fatal("restore should fail")
	}
	if get(t, p) != "second" {
		t.Fatal("rollback failed")
	}
	for _, root := range []string{s.recovery, s.staging} {
		entries, e := os.ReadDir(root)
		if e != nil || len(entries) != 0 {
			t.Fatal(root, entries, e)
		}
	}
}
func TestEmptyAndLinks(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	if e := os.MkdirAll(s.saves, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := s.backup(ok); e == nil {
		t.Fatal("empty backup accepted")
	}
	target := filepath.Join(filepath.Dir(s.saves), "outside")
	put(t, target, "private")
	if e := os.Symlink(target, filepath.Join(s.saves, "link")); e != nil {
		t.Skip(e)
	}
	if _, e := s.backup(ok); e == nil {
		t.Fatal("link accepted")
	}
	if snap, e := s.latest(); e != nil || snap != "" {
		t.Fatal("invalid snapshot published", snap, e)
	}
}
