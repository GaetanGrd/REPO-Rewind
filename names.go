package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A nickname is kept beside the snapshot, never inside the copied save tree.
// This also keeps snapshot paths compatible with earlier versions.
func validateAlias(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 48 {
		return "", errors.New("Le nom doit contenir au maximum 48 caractères.")
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", errors.New("Le nom ne doit pas contenir de caractère de contrôle.")
		}
	}
	return name, nil
}

func readAlias(snapshot string) string {
	p := snapshot + ".name"
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() || isLink(info) || info.Size() > 192 {
		return ""
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 193))
	if err != nil || len(b) > 192 {
		return ""
	}
	name, err := validateAlias(string(b))
	if err != nil {
		return ""
	}
	return name
}

func (s store) renameBackup(snapshot, alias string, guard func() error) error {
	if err := guard(); err != nil {
		return err
	}
	if (filepath.Dir(snapshot) != s.backups && filepath.Dir(snapshot) != s.recovery) || !snapshotPattern.MatchString(filepath.Base(snapshot)) {
		return errors.New("Backup invalide.")
	}
	if err := checkDirChain(snapshot); err != nil {
		return err
	}
	alias, err := validateAlias(alias)
	if err != nil {
		return err
	}
	dest := snapshot + ".name"
	if info, e := os.Lstat(dest); e == nil {
		if !info.Mode().IsRegular() || isLink(info) {
			return errors.New("Fichier de nom non standard.")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	// Same-directory temporary file, replace the sidecar only after a complete write.
	f, err := os.CreateTemp(filepath.Dir(snapshot), ".name-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(alias)
	if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := guard(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), dest); err != nil {
		return fmt.Errorf("Impossible d’enregistrer le nom : %w", err)
	}
	return nil
}
