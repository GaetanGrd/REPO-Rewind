package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Only a recognized snapshot, never the active saves or the backup root.
func (s store) deleteBackup(path string, guard func() error) error {
	if err := guard(); err != nil {
		return err
	}
	if err := s.validateSnapshot(path); err != nil {
		return err
	}
	if err := checkDirChain(s.staging); err != nil {
		return err
	}
	if err := checkRegularTree(path); err != nil {
		return err
	}
	alias := path + ".name"
	hasAlias := false
	if info, err := os.Lstat(alias); err == nil {
		if !info.Mode().IsRegular() || isLink(info) {
			return errors.New("Fichier de nom non standard.")
		}
		hasAlias = true
	} else if !os.IsNotExist(err) {
		return err
	}
	temp, err := os.MkdirTemp(s.staging, "delete-")
	if err != nil {
		return err
	}
	staged := filepath.Join(temp, filepath.Base(path))
	if err := guard(); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := os.Rename(path, staged); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if hasAlias {
		if err := os.Rename(alias, staged+".name"); err != nil {
			if rollback := os.Rename(staged, path); rollback != nil {
				return fmt.Errorf("Suppression interrompue ; backup conservée dans %s : %v", temp, rollback)
			}
			_ = os.Remove(temp)
			return err
		}
	}
	if err := os.RemoveAll(temp); err != nil {
		return fmt.Errorf("Suppression incomplète ; fichiers restants dans %s : %w", temp, err)
	}
	return nil
}

// Do not remove a tree containing a junction, symlink or special file.
func checkRegularTree(path string) error {
	return filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if isLink(info) || (!info.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("Fichier non standard : %s", p)
		}
		return nil
	})
}
