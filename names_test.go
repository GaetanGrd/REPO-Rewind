package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRenamePreservesBackup(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	p := filepath.Join(s.saves, "save.es3")
	put(t, p, "first")
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	snap, err := s.latest()
	if err != nil || snap == "" {
		t.Fatal(snap, err)
	}
	if err := s.renameBackup(snap, "  Avec les potes / partie 1 🎮  ", ok); err != nil {
		t.Fatal(err)
	}
	entries, err := s.snapshots()
	if err != nil || len(entries) != 1 || entries[0].path != snap || entries[0].alias != "Avec les potes / partie 1 🎮" {
		t.Fatal(entries, err)
	}
	if get(t, filepath.Join(snap, "save.es3")) != "first" {
		t.Fatal("snapshot changed")
	}
	put(t, p, "second")
	if _, err := s.restore(snap, ok); err != nil {
		t.Fatal(err)
	}
	if get(t, p) != "first" {
		t.Fatal("restore after rename failed")
	}
	// Rename an existing recovery left by an older version.
	legacyRecovery := filepath.Join(s.recovery, "20251128-235959000-abcdef12")
	put(t, filepath.Join(legacyRecovery, "save.es3"), "older")
	entries, err = s.snapshots()
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	for _, e := range entries {
		if e.recovery {
			if err := s.renameBackup(e.path, "Retour", ok); err != nil {
				t.Fatal(err)
			}
			if readAlias(e.path) != "Retour" {
				t.Fatal("recovery name missing")
			}
		}
	}
	if err := s.renameBackup(snap, "", ok); err != nil || readAlias(snap) != "" {
		t.Fatal(err)
	}
}
func TestRenameValidation(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	put(t, filepath.Join(s.saves, "save.es3"), "x")
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	snap, _ := s.latest()
	if err := s.renameBackup(snap, "nom\ninterdit", ok); err == nil {
		t.Fatal("control accepted")
	}
	if err := s.renameBackup(s.saves, "name", ok); err == nil {
		t.Fatal("active save accepted")
	}
	if err := s.renameBackup(snap, "name", func() error { return errors.New("game running") }); err == nil {
		t.Fatal("guard ignored")
	}
	outside := filepath.Join(filepath.Dir(s.backups), "outside.txt")
	put(t, outside, "unchanged")
	if err := os.Symlink(outside, snap+".name"); err != nil {
		t.Skip(err)
	}
	if err := s.renameBackup(snap, "name", ok); err == nil || get(t, outside) != "unchanged" {
		t.Fatal("link overwritten")
	}
}
