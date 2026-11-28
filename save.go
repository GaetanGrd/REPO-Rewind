package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

type store struct{ saves, backups, recovery, staging string }

var snapshotPattern = regexp.MustCompile(`^\d{8}-\d{9}-[a-f0-9]{8}(-niveau-(\d{1,10}|inconnu|autres)(_(\d{1,10}|inconnu|autres)){0,6})?$`)

func newStore(low string) store {
	root := filepath.Join(low, "RepoRewind")
	return store{filepath.Join(low, "semiwork", "Repo", "saves"), filepath.Join(root, "backups"), filepath.Join(root, "recovery"), filepath.Join(root, "staging")}
}
func plainDir(p string) error {
	info, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !info.IsDir() || isLink(info) {
		return fmt.Errorf("dossier non standard : %s", p)
	}
	return nil
}

// Check existing ancestors as well: a junction must not redirect our operations.
func ensureDir(p string) error {
	parent := filepath.Dir(p)
	if parent != p {
		if err := ensureDir(parent); err != nil {
			return err
		}
	}
	if err := plainDir(p); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Mkdir(p, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	return plainDir(p)
}
func checkDirChain(p string) error {
	for {
		if err := plainDir(p); err != nil {
			return err
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nil
		}
		p = parent
	}
}
func (s store) init() error {
	for _, p := range []string{s.backups, s.recovery, s.staging} {
		if err := ensureDir(p); err != nil {
			return err
		}
	}
	return nil
}
func snapName() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	t := time.Now()
	return fmt.Sprintf("%s%03d-%x", t.Format("20060102-150405"), t.Nanosecond()/1e6, b[:]), nil
}

type backupEntry struct {
	path     string
	recovery bool
	alias    string
}

func listSnapshots(root string, recovery bool) ([]backupEntry, error) {
	if err := checkDirChain(root); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	result := []backupEntry{}
	for _, e := range entries {
		if !snapshotPattern.MatchString(e.Name()) {
			continue
		}
		info, err := os.Lstat(filepath.Join(root, e.Name()))
		if err != nil {
			return nil, err
		}
		if info.IsDir() && !isLink(info) {
			path := filepath.Join(root, e.Name())
			result = append(result, backupEntry{path: path, recovery: recovery, alias: readAlias(path)})
		}
	}
	return result, nil
}
func (s store) snapshots() ([]backupEntry, error) {
	a, err := listSnapshots(s.backups, false)
	if err != nil {
		return nil, err
	}
	b, err := listSnapshots(s.recovery, true)
	if err != nil {
		return nil, err
	}
	a = append(a, b...)
	sort.Slice(a, func(i, j int) bool { return filepath.Base(a[i].path) > filepath.Base(a[j].path) })
	return a, nil
}
func (s store) latest() (string, error) {
	a, err := listSnapshots(s.backups, false)
	if err != nil {
		return "", err
	}
	if len(a) == 0 {
		return "", nil
	}
	sort.Slice(a, func(i, j int) bool { return filepath.Base(a[i].path) > filepath.Base(a[j].path) })
	return a[0].path, nil
}
func copyTree(src, dst string) (int, error) {
	if err := plainDir(src); err != nil {
		return 0, err
	}
	if err := os.Mkdir(dst, 0700); err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, e := range entries {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		info, err := os.Lstat(from)
		if err != nil {
			return count, err
		}
		if isLink(info) {
			return count, fmt.Errorf("lien ou jonction refusé : %s", from)
		}
		if info.IsDir() {
			n, err := copyTree(from, to)
			count += n
			if err != nil {
				return count, err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return count, fmt.Errorf("fichier non standard : %s", from)
		}
		if err := copyVerified(from, to, info); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}
func copyVerified(src, dst string, info os.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), in)
	syncErr := out.Sync()
	closeErr := out.Close()
	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return err
	}
	after, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if n != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) || isLink(after) {
		return fmt.Errorf("fichier modifié pendant la copie : %s", src)
	}
	check, err := os.Open(dst)
	if err != nil {
		return err
	}
	defer check.Close()
	h2 := sha256.New()
	if _, err = io.Copy(h2, check); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), h2.Sum(nil)) {
		return fmt.Errorf("SHA-256 différent : %s", src)
	}
	if err := check.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}
func (s store) backup(guard func() error) (int, error) {
	if err := guard(); err != nil {
		return 0, err
	}
	if err := s.init(); err != nil {
		return 0, err
	}
	if err := checkDirChain(s.saves); err != nil {
		return 0, err
	}
	name, err := snapName()
	if err != nil {
		return 0, err
	}
	temp, err := os.MkdirTemp(s.staging, "backup-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(temp)
	stage := filepath.Join(temp, "saves")
	n, err := copyTree(s.saves, stage)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, errors.New("aucune sauvegarde à copier")
	}
	final := filepath.Join(s.backups, name+levelSuffix(stage))
	if err = guard(); err != nil {
		return 0, err
	}
	if err = os.Rename(stage, final); err != nil {
		return 0, err
	}
	return n, nil
}
func (s store) restore(snapshot string, guard func() error) (int, error) {
	if err := guard(); err != nil {
		return 0, err
	}
	if err := s.init(); err != nil {
		return 0, err
	}
	if (filepath.Dir(snapshot) != s.backups && filepath.Dir(snapshot) != s.recovery) || !snapshotPattern.MatchString(filepath.Base(snapshot)) {
		return 0, errors.New("backup invalide")
	}
	if err := checkDirChain(snapshot); err != nil {
		return 0, err
	}
	name, err := snapName()
	if err != nil {
		return 0, err
	}
	temp, err := os.MkdirTemp(s.staging, "restore-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(temp)
	stage := filepath.Join(temp, "saves")
	old := filepath.Join(s.recovery, name)
	n, err := copyTree(snapshot, stage)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, errors.New("backup vide")
	}
	if err = ensureDir(filepath.Dir(s.saves)); err != nil {
		return 0, err
	}
	hasOld := true
	if err = plainDir(s.saves); os.IsNotExist(err) {
		hasOld = false
	} else if err != nil {
		return 0, err
	}
	if hasOld {
		old = filepath.Join(s.recovery, name+levelSuffix(s.saves))
	}
	if err = guard(); err != nil {
		return 0, err
	}
	if hasOld {
		if err = os.Rename(s.saves, old); err != nil {
			return 0, err
		}
	}
	err = guard()
	if err == nil {
		err = os.Rename(stage, s.saves)
	}
	if err != nil && hasOld {
		if _, e := os.Lstat(s.saves); !os.IsNotExist(e) {
			return 0, fmt.Errorf("restauration interrompue : %v ; ancienne sauvegarde conservée ici : %s", err, old)
		}
		if e := os.Rename(old, s.saves); e != nil {
			return 0, fmt.Errorf("restauration interrompue : %v ; retour impossible : %v ; secours : %s", err, e, old)
		}
	}
	if err != nil {
		return 0, err
	}
	return n, nil
}
