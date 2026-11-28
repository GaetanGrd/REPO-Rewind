package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteOnlySelected(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	active := filepath.Join(s.saves, "save.es3")
	put(t, active, "one")
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	first, err := s.latest()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.renameBackup(first, "alias", ok); err != nil {
		t.Fatal(err)
	}
	put(t, active, "two")
	if _, err = s.backup(ok); err != nil {
		t.Fatal(err)
	}
	entries, err := s.snapshots()
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	var second string
	for _, e := range entries {
		if e.path != first {
			second = e.path
		}
	}
	if err = s.deleteBackup(first, ok); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{first, first + ".name"} {
		if _, err = os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("not removed", p, err)
		}
	}
	if get(t, active) != "two" || get(t, filepath.Join(second, "save.es3")) != "two" {
		t.Fatal("unrelated data changed")
	}
	if _, err = s.restore(second, ok); err != nil {
		t.Fatal(err)
	}
	// Existing recovery from an earlier version can still be deleted.
	legacyRecovery := filepath.Join(s.recovery, "20251128-235959000-abcdef12")
	put(t, filepath.Join(legacyRecovery, "save.es3"), "older")
	entries, err = s.snapshots()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.recovery {
			if err = s.deleteBackup(e.path, ok); err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(e.path); !os.IsNotExist(err) {
				t.Fatal("recovery not removed")
			}
			return
		}
	}
	t.Fatal("recovery not found")
}
func TestDeleteRejectsUnsafeTargets(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	p := filepath.Join(s.saves, "save.es3")
	put(t, p, "keep")
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	snap, _ := s.latest()
	for _, target := range []string{s.saves, s.backups, s.recovery, filepath.Join(s.backups, "unknown")} {
		if err := s.deleteBackup(target, ok); err == nil {
			t.Fatal("unsafe target accepted", target)
		}
	}
	calls := 0
	guard := func() error {
		calls++
		if calls == 2 {
			return errors.New("game started")
		}
		return nil
	}
	if err := s.deleteBackup(snap, guard); err == nil {
		t.Fatal("guard ignored")
	}
	if get(t, filepath.Join(snap, "save.es3")) != "keep" {
		t.Fatal("backup changed")
	}
	if err := os.Symlink(p, filepath.Join(snap, "link")); err != nil {
		t.Skip(err)
	}
	if err := s.deleteBackup(snap, ok); err == nil {
		t.Fatal("link accepted")
	}
	if get(t, p) != "keep" {
		t.Fatal("active save changed")
	}
}
