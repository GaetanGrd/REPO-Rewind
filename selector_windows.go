package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

func makeSelector() uintptr {
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(utf16("COMBOBOX"))), 0, 0x50210003, uintptr(px(24)), uintptr(px(260)), uintptr(px(392)), uintptr(px(220)), hwnd, 104, 0, 0)
	send.Call(h, 0x30, fontBody, 1)                   // WM_SETFONT
	send.Call(h, 0x153, ^uintptr(0), uintptr(px(26))) // CB_SETITEMHEIGHT, selection field
	send.Call(h, 0x153, 0, uintptr(px(26)))
	send.Call(h, 0x160, uintptr(px(690)), 0) // CB_SETDROPPEDWIDTH
	return h
}

func choiceLabel(e backupEntry) string {
	if label, ok := choiceLabels[e.path]; ok {
		return withAlias(e.alias, label)
	}
	name := filepath.Base(e.path)
	label := name
	if len(name) >= 18 {
		if t, err := time.ParseInLocation("20060102-150405", name[:15], time.Local); err == nil {
			label = t.Format("02/01/2006 15:04:05") + "." + name[15:18]
		}
	}
	suffix := ""
	if i := strings.Index(name, "-niveau-"); i >= 0 {
		suffix = name[i:]
	} else {
		suffix = levelSuffix(e.path)
	}
	label = fmt.Sprintf("%s · %s", label, levelLabel(suffix))
	if e.recovery {
		label += " · Secours"
	}
	choiceLabels[e.path] = label
	return withAlias(e.alias, label)
}

func withAlias(alias, label string) string {
	if alias == "" {
		return label
	}
	return alias + " · " + label
}

func selectChoice() {
	for i, e := range choices {
		if e.path == selectedPath {
			send.Call(selectBackup, 0x14e, uintptr(i), 0)
			return
		}
	}
}

// Keep selection stable across timer refreshes. Do not repopulate an open list.
func syncChoices(entries []backupEntry) {
	if selectBackup == 0 {
		return
	}
	same := choices != nil && len(entries) == len(choices)
	if same {
		for i, e := range entries {
			if choices[i] != e {
				same = false
				break
			}
		}
	}
	if same {
		return
	}
	dropped, _, _ := send.Call(selectBackup, 0x157, 0, 0)
	if dropped != 0 {
		return
	}
	send.Call(selectBackup, 0x14b, 0, 0) // CB_RESETCONTENT
	choices = make([]backupEntry, 0, len(entries))
	for _, e := range entries {
		idx, _, _ := send.Call(selectBackup, 0x143, 0, uintptr(unsafe.Pointer(utf16(choiceLabel(e)))))
		if int32(idx) >= 0 {
			choices = append(choices, e)
		}
	}
	found := false
	for _, e := range choices {
		if e.path == selectedPath {
			found = true
			break
		}
	}
	if !found {
		selectedPath = ""
		// Prefer the latest manually created backup over automatic recovery copies.
		for _, e := range choices {
			if !e.recovery {
				selectedPath = e.path
				break
			}
		}
		if selectedPath == "" && len(choices) > 0 {
			selectedPath = choices[0].path
		}
	}
	if len(choices) == 0 {
		send.Call(selectBackup, 0x143, 0, uintptr(unsafe.Pointer(utf16("Aucune backup disponible"))))
		send.Call(selectBackup, 0x14e, 0, 0)
	} else {
		selectChoice()
	}
}
