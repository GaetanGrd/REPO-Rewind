package main

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Read-only compatibility with the game's documented-by-community ES3 format.
// This is the game's public format password, not a user credential.
const repoES3Password = "Why would you want to cheat?... :o It's no fun. :') :'D"
const maxSaveRead = 32 << 20

// PBKDF2-HMAC-SHA1, 100 rounds, 16 byte key, with the file IV as salt.
func es3Key(iv []byte) []byte {
	mac := hmac.New(sha1.New, []byte(repoES3Password))
	mac.Write(iv)
	mac.Write([]byte{0, 0, 0, 1})
	block := mac.Sum(nil)
	sum := append([]byte(nil), block...)
	for i := 1; i < 100; i++ {
		mac.Reset()
		mac.Write(block)
		block = mac.Sum(nil)
		for j := range sum {
			sum[j] ^= block[j]
		}
	}
	return sum[:16]
}

func uncompressSave(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		return b, nil
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, maxSaveRead+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxSaveRead {
		return nil, fmt.Errorf("save too large")
	}
	return out, nil
}

// ES3 may serialize integer dictionary keys without quotes. Quote only integer
// tokens in object-key position, never text within quoted JSON strings.
func normalizeES3(b []byte) []byte {
	out := make([]byte, 0, len(b))
	inString, escaped := false, false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inString {
			out = append(out, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == '{' || c == ',' {
			out = append(out, c)
			j := i + 1
			for j < len(b) && strings.ContainsRune(" \r\n\t", rune(b[j])) {
				out = append(out, b[j])
				j++
			}
			start := j
			if j < len(b) && b[j] == '-' {
				j++
			}
			digits := j
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			end := j
			for j < len(b) && strings.ContainsRune(" \r\n\t", rune(b[j])) {
				j++
			}
			if end > digits && j < len(b) && b[j] == ':' {
				out = append(out, '"')
				out = append(out, b[start:end]...)
				out = append(out, '"')
				out = append(out, b[end:j]...)
				i = j - 1
				continue
			}
			i = start - 1
			continue
		}
		out = append(out, c)
	}
	return out
}
func parseLevel(b []byte) (int, bool) {
	var parsed struct {
		Dictionaries struct {
			Value struct {
				RunStats struct {
					Level *int `json:"level"`
				} `json:"runStats"`
			} `json:"value"`
		} `json:"dictionaryOfDictionaries"`
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if json.Unmarshal(b, &parsed) != nil {
		parsed.Dictionaries.Value.RunStats.Level = nil
		if json.Unmarshal(normalizeES3(b), &parsed) != nil {
			return 0, false
		}
	}
	p := parsed.Dictionaries.Value.RunStats.Level
	if p == nil || *p < 0 || *p > 2147483647 {
		return 0, false
	}
	return *p, true
}
func decodeLevel(b []byte) (int, bool) {
	// Plain JSON and gzip are also supported, without guessing unrelated fields.
	if raw, err := uncompressSave(b); err == nil {
		if n, ok := parseLevel(raw); ok {
			return n, true
		}
	}
	if len(b) < 32 || (len(b)-16)%16 != 0 {
		return 0, false
	}
	block, err := aes.NewCipher(es3Key(b[:16]))
	if err != nil {
		return 0, false
	}
	raw := make([]byte, len(b)-16)
	cipher.NewCBCDecrypter(block, b[:16]).CryptBlocks(raw, b[16:])
	padding := int(raw[len(raw)-1])
	if padding < 1 || padding > 16 || padding > len(raw) {
		return 0, false
	}
	for _, v := range raw[len(raw)-padding:] {
		if int(v) != padding {
			return 0, false
		}
	}
	raw, err = uncompressSave(raw[:len(raw)-padding])
	if err != nil {
		return 0, false
	}
	return parseLevel(raw)
}
func fileLevel(path string) (int, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || isLink(info) || info.Size() > maxSaveRead {
		return 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSaveRead+1))
	if err != nil || len(b) > maxSaveRead {
		return 0, false
	}
	return decodeLevel(b)
}

var runFolder = regexp.MustCompile(`(?i)^REPO_SAVE_\d{4}_\d{2}_\d{2}_\d{2}_\d{2}_\d{2}$`)

// Only the primary save of each run, never the game's rotating BACKUP files.
func levelSuffix(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "-niveau-inconnu"
	}
	levels := map[int]bool{}
	unknown := false
	for _, e := range entries {
		if !runFolder.MatchString(e.Name()) {
			continue
		}
		p := filepath.Join(root, e.Name())
		if plainDir(p) != nil {
			unknown = true
			continue
		}
		n, ok := fileLevel(filepath.Join(p, e.Name()+".es3"))
		if ok {
			levels[n] = true
		} else {
			unknown = true
		}
	}
	values := make([]int, 0, len(levels))
	for n := range levels {
		values = append(values, n)
	}
	sort.Ints(values)
	parts := []string{}
	for i, n := range values {
		if i == 5 {
			parts = append(parts, "autres")
			break
		}
		parts = append(parts, strconv.Itoa(n))
	}
	if unknown || len(parts) == 0 {
		parts = append(parts, "inconnu")
	}
	return "-niveau-" + strings.Join(parts, "_")
}
func levelLabel(suffix string) string {
	parts := strings.Split(strings.TrimPrefix(suffix, "-niveau-"), "_")
	for i, s := range parts {
		if s == "inconnu" {
			parts[i] = "?"
		} else if s == "autres" {
			parts[i] = "…"
		}
	}
	if len(parts) == 1 && parts[0] == "?" {
		return "Niveau inconnu"
	}
	if len(parts) == 1 {
		return "Niv. " + parts[0]
	}
	return "Niv. " + strings.Join(parts, ", ")
}
