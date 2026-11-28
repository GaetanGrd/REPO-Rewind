package main

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const levelJSON = `{"dictionaryOfDictionaries":{"value":{"runStats":{"level":12},"playerHealth":{123456789:100}}}}`

func TestES3Levels(t *testing.T) {
	iv := []byte("0123456789abcdef")
	// Independent reference: Python hashlib.pbkdf2_hmac('sha1', password, iv, 100, 16).
	if got := hex.EncodeToString(es3Key(iv)); got != "9be76606db3526bf3b101c07515ddbfa" {
		t.Fatal(got)
	}
	var zipped bytes.Buffer
	z := gzip.NewWriter(&zipped)
	z.Write([]byte(levelJSON))
	z.Close()
	for _, payload := range [][]byte{[]byte(levelJSON), zipped.Bytes()} {
		b, err := aes.NewCipher(es3Key(iv))
		if err != nil {
			t.Fatal(err)
		}
		padding := 16 - len(payload)%16
		raw := append(append([]byte(nil), payload...), bytes.Repeat([]byte{byte(padding)}, padding)...)
		cipher.NewCBCEncrypter(b, iv).CryptBlocks(raw, raw)
		for _, input := range [][]byte{payload, append(append([]byte(nil), iv...), raw...)} {
			if n, ok := decodeLevel(input); !ok || n != 12 {
				t.Fatalf("read %d %v", n, ok)
			}
		}
	}
	for _, bad := range []string{`{"level":12}`, `{"dictionaryOfDictionaries":{"value":{"runStats":{}}}}`, "garbage"} {
		if _, ok := decodeLevel([]byte(bad)); ok {
			t.Fatal("invalid level accepted")
		}
	}
}
func TestSelectableSnapshotsAndLevels(t *testing.T) {
	s := newStore(t.TempDir())
	ok := func() error { return nil }
	if err := s.init(); err != nil {
		t.Fatal(err)
	}
	slot := "REPO_SAVE_2026_11_29_00_01_00"
	path := filepath.Join(s.saves, slot, slot+".es3")
	put(t, path, levelJSON)
	put(t, filepath.Join(s.saves, slot, slot+"_BACKUP1.es3"), strings.Replace(levelJSON, "12}", "99}", 1))
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	first, err := s.latest()
	if err != nil || !strings.HasSuffix(first, "-niveau-12") {
		t.Fatal(first, err)
	}
	put(t, path, strings.Replace(levelJSON, "12}", "16}", 1))
	if _, err := s.backup(ok); err != nil {
		t.Fatal(err)
	}
	second, _ := s.latest()
	if first == second || !strings.HasSuffix(second, "-niveau-16") {
		t.Fatal(second)
	}
	// A legacy backup remains selectable and unchanged.
	legacy := filepath.Join(s.backups, "20250101-010101000-12345678")
	put(t, filepath.Join(legacy, slot, slot+".es3"), levelJSON)
	// Existing recovery from an earlier version stays compatible.
	legacyRecovery := filepath.Join(s.recovery, "20261128-235959000-abcdef12-niveau-16")
	put(t, filepath.Join(legacyRecovery, slot, slot+".es3"), strings.Replace(levelJSON, "12}", "16}", 1))
	if _, err := s.restore(first, ok); err != nil {
		t.Fatal(err)
	}
	if get(t, path) != levelJSON || get(t, filepath.Join(first, slot, slot+".es3")) != levelJSON {
		t.Fatal("backup changed")
	}
	entries, err := s.snapshots()
	if err != nil || len(entries) != 4 {
		t.Fatal(entries, err)
	}
	recovery := ""
	for _, e := range entries {
		if e.recovery {
			recovery = e.path
		}
	}
	if recovery != legacyRecovery {
		t.Fatal(recovery)
	}
	if _, err := s.restore(recovery, ok); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(get(t, path), `"level":16`) {
		t.Fatal("cannot undo restoration")
	}
	if _, err := os.Stat(recovery); err != nil {
		t.Fatal("recovery destroyed", err)
	}
	if entries, err := s.snapshots(); err != nil || len(entries) != 4 {
		t.Fatal("new recovery was created", entries, err)
	}
	if _, err := s.restore(filepath.Join(s.staging, filepath.Base(first)), ok); err == nil {
		t.Fatal("accepted foreign path")
	}
}
func TestMultipleLevels(t *testing.T) {
	d := t.TempDir()
	a := "REPO_SAVE_2026_01_01_00_00_01"
	b := "REPO_SAVE_2026_01_01_00_00_02"
	c := "REPO_SAVE_2026_01_01_00_00_03"
	put(t, filepath.Join(d, a, a+".es3"), levelJSON)
	put(t, filepath.Join(d, b, b+".es3"), strings.Replace(levelJSON, "12}", "2}", 1))
	put(t, filepath.Join(d, c, c+".es3"), "unreadable")
	if suffix := levelSuffix(d); suffix != "-niveau-2_12_inconnu" {
		t.Fatal(suffix)
	}
}
