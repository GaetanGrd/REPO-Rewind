package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var dropList, dropBrush uintptr
var dropOpen bool

const rowHeight = 48

// A custom-painted button plus a native scrolling, owner-drawn list. This
// avoids the default white combobox while retaining keyboard and wheel support.
func makeSelector() uintptr {
	h := makeButton("Sélectionner une backup", 104, 24, 260, 392, 58)
	dropList, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(utf16("LISTBOX"))), 0, 0x44210151, uintptr(px(24)), uintptr(px(322)), uintptr(px(392)), uintptr(px(rowHeight*4)), hwnd, 108, 0, 0)
	if dropList == 0 {
		return 0
	}
	send.Call(dropList, 0x30, fontBody, 1)
	send.Call(dropList, 0x1A0, 0, uintptr(px(rowHeight))) // LB_SETITEMHEIGHT
	dropBrush, _, _ = brushProc.Call(rgb(panel))
	theme := syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")
	if theme.Find() == nil {
		theme.Call(dropList, uintptr(unsafe.Pointer(utf16("DarkMode_Explorer"))), 0)
	}
	return h
}

func selectedEntry() (backupEntry, bool) {
	for _, e := range choices {
		if e.path == selectedPath {
			return e, true
		}
	}
	return backupEntry{}, false
}

func choiceParts(e backupEntry) (string, string) {
	// Keep the date/level separate from the optional custom name.
	_ = choiceLabel(e)
	details := choiceLabels[e.path]
	title := e.alias
	if title == "" {
		title = "Backup"
		if e.manual {
			title = filepath.Base(e.path)
		}
		if e.recovery {
			title = "Copie de secours"
		}
	}
	return title, details
}

func redrawSelector() {
	if selectBackup != 0 {
		invalidate.Call(selectBackup, 0, 0)
	}
}

func closeDrop(focus bool) {
	if !dropOpen {
		return
	}
	dropOpen = false
	show.Call(dropList, 0)
	if focus {
		u.NewProc("SetFocus").Call(selectBackup)
	}
	redrawSelector()
}

func toggleDrop() {
	if dropOpen {
		closeDrop(true)
		return
	}
	if len(choices) == 0 || busy {
		return
	}
	enabled, _, _ := u.NewProc("IsWindowEnabled").Call(selectBackup)
	if enabled == 0 {
		return
	}
	selectChoice()
	dropOpen = true
	positionDrop()
	u.NewProc("SetFocus").Call(dropList)
	redrawSelector()
}

func positionDrop() {
	height := rowHeight * len(choices)
	if height > rowHeight*4 {
		height = rowHeight * 4
	}
	// HWND_TOP; show over the action buttons, with a native scrollbar for long lists.
	u.NewProc("SetWindowPos").Call(dropList, 0, uintptr(px(24)), uintptr(px(322)), uintptr(px(392)), uintptr(px(height)+2), 0x40|0x10)
}

func acceptDrop() {
	idx, _, _ := send.Call(dropList, 0x188, 0, 0) // LB_GETCURSEL
	if idx < uintptr(len(choices)) {
		selectedPath = choices[idx].path
	}
	closeDrop(true)
	refresh()
	redrawSelector()
}

// Called by the main message loop; the actual listbox handles arrow keys and scrolling.
func handleDropMessage(m *msg) bool {
	if !dropOpen {
		return false
	}
	if m.message == 0x100 && m.hwnd == dropList {
		switch m.wparam {
		case 13, 32:
			acceptDrop()
			return true
		case 27:
			closeDrop(true)
			return true
		case 9:
			closeDrop(true)
			moveFocus(hwnd)
			return true
		}
	}
	if (m.message == 0x201 || m.message == 0x204 || m.message == 0xA1) && m.hwnd != dropList && m.hwnd != selectBackup {
		closeDrop(false)
	}
	if m.message == 0x202 && m.hwnd == dropList {
		hit, _, _ := send.Call(dropList, 0x1A9, 0, m.lparam) // LB_ITEMFROMPOINT
		if hit>>16 == 0 && hit&0xffff < uintptr(len(choices)) {
			dispatch.Call(uintptr(unsafe.Pointer(m)))
			send.Call(dropList, 0x186, hit&0xffff, 0) // LB_SETCURSEL
			acceptDrop()
			return true
		}
	}
	return false
}

func choiceLabel(e backupEntry) string {
	alias := e.alias
	if alias == "" && e.manual {
		alias = filepath.Base(e.path)
	}
	if label, ok := choiceLabels[e.path]; ok {
		return withAlias(alias, label)
	}
	name := filepath.Base(e.path)
	label := e.date.Format("02/01/2006 15:04:05")
	suffix := ""
	if i := strings.Index(name, "-niveau-"); !e.manual && i >= 0 {
		suffix = name[i:]
	} else {
		suffix = levelSuffix(e.path)
	}
	label = fmt.Sprintf("%s · %s", label, levelLabel(suffix))
	if e.recovery {
		label += " · Secours"
	}
	choiceLabels[e.path] = label
	return withAlias(alias, label)
}

func withAlias(alias, label string) string {
	if alias == "" {
		return label
	}
	return alias + " · " + label
}

func choiceIndex(path string) int {
	for i, e := range choices {
		if e.path == path {
			return i
		}
	}
	return -1
}
func selectChoice() {
	send.Call(dropList, 0x186, uintptr(choiceIndex(selectedPath)), 0)
	redrawSelector()
}
func choiceAt(index uintptr) string {
	if index < uintptr(len(choices)) {
		return choices[index].path
	}
	return ""
}

// Refresh even while the selector is open, preserving the highlighted backup
// and scroll position by path rather than row number. Never reshuffle mid-click.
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
	if dropOpen {
		down, _, _ := u.NewProc("GetAsyncKeyState").Call(1)
		if down&0x8000 != 0 {
			return
		}
	}
	highlight, top := "", ""
	if dropOpen {
		idx, _, _ := send.Call(dropList, 0x188, 0, 0)
		highlight = choiceAt(idx)
		idx, _, _ = send.Call(dropList, 0x18E, 0, 0)
		top = choiceAt(idx)
	}
	// Invalidate cached display text for removed or replaced directories.
	current := make(map[string]backupEntry, len(entries))
	for _, e := range entries {
		current[e.path] = e
	}
	for _, e := range choices {
		if c, ok := current[e.path]; !ok || c.modified != e.modified || c.date != e.date {
			delete(choiceLabels, e.path)
		}
	}
	initial := len(choices) == 0 && selectedPath == ""
	wasOpen := dropOpen
	if wasOpen {
		send.Call(dropList, 0xB, 0, 0)
	} // WM_SETREDRAW only when visible
	send.Call(dropList, 0x184, 0, 0)
	choices = make([]backupEntry, 0, len(entries))
	for _, e := range entries {
		idx, _, _ := send.Call(dropList, 0x180, 0, uintptr(unsafe.Pointer(utf16(choiceLabel(e)))))
		if int32(idx) >= 0 {
			choices = append(choices, e)
		}
	}
	if choiceIndex(selectedPath) < 0 {
		selectedPath = ""
		if initial {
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
	}
	if wasOpen {
		send.Call(dropList, 0xB, 1, 0)
	}
	if dropOpen && len(choices) == 0 {
		closeDrop(true)
	}
	if dropOpen {
		if idx := choiceIndex(top); idx >= 0 {
			send.Call(dropList, 0x197, uintptr(idx), 0)
		} // LB_SETTOPINDEX
		send.Call(dropList, 0x186, uintptr(choiceIndex(highlight)), 0)
		positionDrop()
	} else {
		selectChoice()
	}
	if dropOpen {
		invalidate.Call(dropList, 0, 1)
	}
	redrawSelector()
}
