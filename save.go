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
	"strings"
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
	manual   bool
	date     time.Time
	modified time.Time
}

// A manually imported folder must contain a recognizable REPO save layout.
// Never follow a junction, and never list ordinary unrelated folders.
func containsSave(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, e := range entries {
		p := filepath.Join(root, e.Name())
		if strings.EqualFold(filepath.Ext(e.Name()), ".es3") {
			if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() && !isLink(info) {
				return true
			}
		}
		if runFolder.MatchString(e.Name()) && plainDir(p) == nil {
			if info, err := os.Lstat(filepath.Join(p, e.Name()+".es3")); err == nil && info.Mode().IsRegular() && !isLink(info) {
				return true
			}
		}
	}
	return false
}
func readSnapshot(path string, recovery bool) (backupEntry, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return backupEntry{}, err
	}
	if !info.IsDir() || isLink(info) {
		return backupEntry{}, errors.New("Dossier de backup non standard.")
	}
	name := filepath.Base(path)
	manual := !snapshotPattern.MatchString(name)
	if manual && (strings.HasPrefix(name, ".") || !containsSave(path)) {
		return backupEntry{}, errors.New("Dossier sans sauvegarde REPO reconnue.")
	}
	date := info.ModTime()
	if !manual {
		if t, err := time.ParseInLocation("20060102-150405.000", name[:15]+"."+name[15:18], time.Local); err == nil {
			date = t
		}
	}
	return backupEntry{path: path, recovery: recovery, alias: readAlias(path), manual: manual, date: date, modified: info.ModTime()}, nil
}
func (s store) validateSnapshot(path string) error {
	if filepath.Clean(path) != path || (filepath.Dir(path) != s.backups && filepath.Dir(path) != s.recovery) {
		return errors.New("Backup invalide.")
	}
	if err := checkDirChain(path); err != nil {
		return err
	}
	_, err := readSnapshot(path, filepath.Dir(path) == s.recovery)
	return err
}
func listSnapshots(root string, recovery bool) ([]backupEntry, error) {
	if err := checkDirChain(root); os.IsNotExist(err) {
		return []backupEntry{}, nil
	} else if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return []backupEntry{}, nil
	} else if err != nil {
		return nil, err
	}
	result := []backupEntry{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		entry, err := readSnapshot(filepath.Join(root, e.Name()), recovery)
		// A manually removed or unrecognized directory is not a snapshot.
		if err == nil {
			result = append(result, entry)
		}
	}
	return result, nil
}
func sortSnapshots(a []backupEntry) {
	sort.Slice(a, func(i, j int) bool {
		if a[i].date.Equal(a[j].date) {
			return a[i].path > a[j].path
		}
		return a[i].date.After(a[j].date)
	})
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
	sortSnapshots(a)
	return a, nil
}
func (s store) latest() (string, error) {
	a, err := listSnapshots(s.backups, false)
	if err != nil || len(a) == 0 {
		return "", err
	}
	sortSnapshots(a)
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
	if err := s.validateSnapshot(snapshot); err != nil {
		return 0, err
	}
	temp, err := os.MkdirTemp(s.staging, "restore-")
	if err != nil {
		return 0, err
	}
	// No persistent recovery snapshot. The old directory is only moved aside
	// during the verified swap, so a failed rename can be rolled back.
	keepTemp := false
	defer func() {
		if !keepTemp {
			_ = os.RemoveAll(temp)
		}
	}()
	stage := filepath.Join(temp, "saves")
	old := filepath.Join(temp, "previous-saves")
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
		if err := checkRegularTree(s.saves); err != nil {
			return 0, err
		}
	}
	if err = guard(); err != nil {
		return 0, err
	}
	if hasOld {
		if err = os.Rename(s.saves, old); err != nil {
			return 0, err
		}
		keepTemp = true // never erase the old saves before the swap succeeds
	}
	err = guard()
	if err == nil {
		err = os.Rename(stage, s.saves)
	}
	if err != nil {
		if hasOld {
			if _, e := os.Lstat(s.saves); !os.IsNotExist(e) {
				return 0, fmt.Errorf("Restauration interrompue : %v ; ancienne sauvegarde conservée temporairement ici : %s", err, old)
			}
			if e := os.Rename(old, s.saves); e != nil {
				return 0, fmt.Errorf("Restauration interrompue : %v ; retour impossible : %v ; ancienne sauvegarde : %s", err, e, old)
			}
			keepTemp = false
		}
		return 0, err
	}
	// The verified snapshot has replaced saves; discard the old directory.
	if err := os.RemoveAll(temp); err != nil {
		keepTemp = true
		return n, fmt.Errorf("Backup restaurée, mais le nettoyage des anciennes sauvegardes a échoué dans %s : %w", temp, err)
	}
	keepTemp = false
	return n, nil
}
