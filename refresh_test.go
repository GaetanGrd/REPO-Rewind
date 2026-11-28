package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestManualBackupChanges(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	if err := s.init(); err != nil {
		t.Fatal(err)
	}
	manual := filepath.Join(s.backups, "Partie des potes")
	if err := os.Mkdir(manual, 0700); err != nil {
		t.Fatal(err)
	}
	if entries, err := s.snapshots(); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	slot := "REPO_SAVE_2026_11_29_00_01_00"
	save := filepath.Join(slot, slot+".es3")
	put(t, filepath.Join(manual, save), levelJSON)
	put(t, filepath.Join(s.backups, "Other folder", "not-a-save.txt"), "other")
	entries, err := s.snapshots()
	if err != nil || len(entries) != 1 || entries[0].path != manual || !entries[0].manual {
		t.Fatal(entries, err)
	}
	if err := s.renameBackup(manual, "Avant le boss", ok); err != nil {
		t.Fatal(err)
	}
	entries, err = s.snapshots()
	if err != nil || len(entries) != 1 || entries[0].alias != "Avant le boss" {
		t.Fatal(entries, err)
	}
	put(t, filepath.Join(s.saves, save), "old")
	if _, err := s.restore(manual, ok); err != nil {
		t.Fatal(err)
	}
	if get(t, filepath.Join(s.saves, save)) != levelJSON || get(t, filepath.Join(manual, save)) != levelJSON {
		t.Fatal("restore modified original backup or did not replace saves")
	}
	if err := os.RemoveAll(manual); err != nil {
		t.Fatal(err)
	}
	if entries, err := s.snapshots(); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if _, err := s.restore(manual, ok); err == nil {
		t.Fatal("deleted snapshot restored")
	}
	if get(t, filepath.Join(s.saves, save)) != levelJSON {
		t.Fatal("active save changed")
	}
}

func TestManualBackupDelete(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	if err := s.init(); err != nil {
		t.Fatal(err)
	}
	manual := filepath.Join(s.backups, "Copied manually")
	put(t, filepath.Join(manual, "save.es3"), "manual")
	active := filepath.Join(s.saves, "save.es3")
	put(t, active, "active")
	unrelated := filepath.Join(s.backups, "Other directory")
	put(t, filepath.Join(unrelated, "keep.txt"), "keep")
	if err := s.deleteBackup(unrelated, ok); err == nil {
		t.Fatal("unrelated folder accepted")
	}
	if err := s.deleteBackup(manual, ok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(manual); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if get(t, active) != "active" || get(t, filepath.Join(unrelated, "keep.txt")) != "keep" {
		t.Fatal("unrelated data modified")
	}
}

func TestFailedRestorePreservesOldIfRollbackBlocked(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	p := filepath.Join(s.saves, "save.es3")
	put(t, p, "backup")
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	snap, _ := s.latest()
	put(t, p, "old")
	calls := 0
	guard := func() error {
		calls++
		if calls == 3 {
			put(t, p, "new game data")
			return errors.New("game started")
		}
		return nil
	}
	if _, err := s.restore(snap, guard); err == nil {
		t.Fatal("expected failure")
	}
	if get(t, p) != "new game data" || get(t, filepath.Join(snap, "save.es3")) != "backup" {
		t.Fatal("wrong data")
	}
	stage, err := os.ReadDir(s.staging)
	if err != nil || len(stage) != 1 {
		t.Fatal(stage, err)
	}
	if get(t, filepath.Join(s.staging, stage[0].Name(), "previous-saves", "save.es3")) != "old" {
		t.Fatal("old data lost on failure")
	}
	if r, err := os.ReadDir(s.recovery); err != nil || len(r) != 0 {
		t.Fatal(r, err)
	}
}

func TestDeletedRootAndActiveLinks(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	p := filepath.Join(s.saves, "save.es3")
	put(t, p, "backup")
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	snap, _ := s.latest()
	if err := os.RemoveAll(s.recovery); err != nil {
		t.Fatal(err)
	}
	if entries, err := s.snapshots(); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	outside := filepath.Join(filepath.Dir(s.saves), "outside.txt")
	put(t, outside, "keep")
	if err := os.Symlink(outside, filepath.Join(s.saves, "link")); err != nil {
		t.Skip(err)
	}
	put(t, p, "old")
	if _, err := s.restore(snap, ok); err == nil {
		t.Fatal("restore accepted active link")
	}
	if get(t, p) != "old" || get(t, outside) != "keep" {
		t.Fatal("active or outside data changed")
	}
}
