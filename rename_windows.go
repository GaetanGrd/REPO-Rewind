package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// Standard in-memory Win32 dialog template, native edit field and OK/Cancel.
func renameDialogTemplate() []byte {
	var b bytes.Buffer
	w16 := func(n uint16) { binary.Write(&b, binary.LittleEndian, n) }
	w32 := func(n uint32) { binary.Write(&b, binary.LittleEndian, n) }
	str := func(s string) {
		for _, n := range syscall.StringToUTF16(s) {
			w16(n)
		}
	}
	w32(0x80C808C0) // WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_MODALFRAME | DS_CENTER | DS_SETFONT
	w32(0)
	w16(4)
	w16(0)
	w16(0)
	w16(248)
	w16(78)
	w16(0)
	w16(0)
	str("Renommer la backup")
	w16(9)
	str("Segoe UI")
	control := func(style uint32, x, y, width, height, id, class uint16, caption string) {
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
		w32(style)
		w32(0)
		w16(x)
		w16(y)
		w16(width)
		w16(height)
		w16(id)
		w16(0xffff)
		w16(class)
		str(caption)
		w16(0)
	}
	control(0x50000000, 10, 8, 228, 16, 0xffff, 0x82, "Nom personnalisé (vide = nom automatique)")
	control(0x50810080, 10, 25, 228, 15, 110, 0x81, "") // WS_BORDER | WS_TABSTOP | ES_AUTOHSCROLL
	control(0x50010001, 124, 54, 54, 15, 1, 0x80, "Enregistrer")
	control(0x50010000, 184, 54, 54, 15, 2, 0x80, "Annuler")
	return b.Bytes()
}

var renameInitial, renameResult string
var renameAccepted bool

func renameDialogProc(h, m, w, l uintptr) uintptr {
	getItem := u.NewProc("GetDlgItem")
	switch m {
	case 0x110: // WM_INITDIALOG
		edit, _, _ := getItem.Call(h, 110)
		send.Call(edit, 0x00C5, 96, 0) // EM_SETLIMITTEXT (UTF-16 units)
		setText.Call(edit, uintptr(unsafe.Pointer(utf16(renameInitial))))
		send.Call(edit, 0x00B1, 0, ^uintptr(0)) // EM_SETSEL
		u.NewProc("SetFocus").Call(edit)
		return 0
	case wmCommand:
		switch w & 0xffff {
		case 1:
			var buf [97]uint16
			edit, _, _ := getItem.Call(h, 110)
			u.NewProc("GetWindowTextW").Call(edit, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			value, err := validateAlias(syscall.UTF16ToString(buf[:]))
			if err != nil {
				messageBox.Call(h, uintptr(unsafe.Pointer(utf16(err.Error()))), uintptr(unsafe.Pointer(utf16("REPO Rewind"))), 0x30)
				return 1
			}
			renameResult, renameAccepted = value, true
			u.NewProc("EndDialog").Call(h, 1)
			return 1
		case 2:
			u.NewProc("EndDialog").Call(h, 0)
			return 1
		}
	case 0x10: // WM_CLOSE
		u.NewProc("EndDialog").Call(h, 0)
		return 1
	}
	return 0
}

func askBackupName(initial string) (string, bool, error) {
	renameInitial, renameResult, renameAccepted = initial, "", false
	template := renameDialogTemplate()
	instance, _, _ := k.NewProc("GetModuleHandleW").Call(0)
	cb := syscall.NewCallback(renameDialogProc)
	result, _, _ := u.NewProc("DialogBoxIndirectParamW").Call(instance, uintptr(unsafe.Pointer(&template[0])), hwnd, cb, 0)
	runtime.KeepAlive(template)
	if result == ^uintptr(0) {
		return "", false, errors.New("Impossible d’ouvrir la fenêtre de renommage.")
	}
	return renameResult, renameAccepted, nil
}
