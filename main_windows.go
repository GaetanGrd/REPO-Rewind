package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	u                                                                    = syscall.NewLazyDLL("user32.dll")
	k                                                                    = syscall.NewLazyDLL("kernel32.dll")
	g                                                                    = syscall.NewLazyDLL("gdi32.dll")
	shell                                                                = syscall.NewLazyDLL("shell32.dll")
	createWindow                                                         = u.NewProc("CreateWindowExW")
	defWindow                                                            = u.NewProc("DefWindowProcW")
	register                                                             = u.NewProc("RegisterClassExW")
	setText                                                              = u.NewProc("SetWindowTextW")
	enable                                                               = u.NewProc("EnableWindow")
	send                                                                 = u.NewProc("SendMessageW")
	messageBox                                                           = u.NewProc("MessageBoxW")
	update                                                               = u.NewProc("UpdateWindow")
	show                                                                 = u.NewProc("ShowWindow")
	postQuit                                                             = u.NewProc("PostQuitMessage")
	setTimer                                                             = u.NewProc("SetTimer")
	killTimer                                                            = u.NewProc("KillTimer")
	getMessage                                                           = u.NewProc("GetMessageW")
	translate                                                            = u.NewProc("TranslateMessage")
	dispatch                                                             = u.NewProc("DispatchMessageW")
	snapshot                                                             = k.NewProc("CreateToolhelp32Snapshot")
	first                                                                = k.NewProc("Process32FirstW")
	next                                                                 = k.NewProc("Process32NextW")
	closeHandle                                                          = k.NewProc("CloseHandle")
	hwnd, status, backupStatus, notice, backupBtn, restoreBtn, launchBtn uintptr
	data                                                                 store
	busy                                                                 bool
	launchUntil                                                          time.Time
)

const (
	wmCreate  = 1
	wmDestroy = 2
	wmCommand = 0x111
	wmTimer   = 0x113
)

type wndClass struct {
	size, style                                               uint32
	proc                                                      uintptr
	clsExtra, wndExtra                                        int32
	instance, icon, cursor, background, menu, name, smallIcon uintptr
}
type msg struct {
	hwnd           uintptr
	message        uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	private        uint32
}
type procEntry struct {
	size, usage, pid        uint32
	heap                    uintptr
	module, threads, parent uint32
	priority                int32
	flags                   uint32
	exe                     [260]uint16
}

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func isLink(info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	v, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && v.FileAttributes&0x400 != 0
}
func gameRunning() (bool, error) {
	h, _, e := snapshot.Call(2, 0)
	if h == ^uintptr(0) {
		return false, e
	}
	defer closeHandle.Call(h)
	entry := procEntry{size: uint32(unsafe.Sizeof(procEntry{}))}
	r, _, e := first.Call(h, uintptr(unsafe.Pointer(&entry)))
	if r == 0 {
		return false, e
	}
	for {
		if strings.EqualFold(syscall.UTF16ToString(entry.exe[:]), "REPO.exe") {
			return true, nil
		}
		r, _, e = next.Call(h, uintptr(unsafe.Pointer(&entry)))
		if r == 0 {
			if e == syscall.Errno(18) {
				return false, nil
			}
			return false, e
		}
	}
}
func guard() error {
	running, err := gameRunning()
	if err != nil {
		return fmt.Errorf("contrôle du processus impossible : %w", err)
	}
	if running || time.Now().Before(launchUntil) {
		return errors.New("Ferme R.E.P.O. et attends la fin du lancement.")
	}
	return nil
}
func text(h uintptr, s string) { setText.Call(h, uintptr(unsafe.Pointer(utf16(s)))) }
func alert(s string, flags uintptr) uintptr {
	r, _, _ := messageBox.Call(hwnd, uintptr(unsafe.Pointer(utf16(s))), uintptr(unsafe.Pointer(utf16("REPO Rewind"))), flags)
	return r
}
func toggle(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	enable.Call(h, v)
}
func refresh() {
	running, err := gameRunning()
	latest, le := data.latest()
	locked := busy || running || err != nil || le != nil || time.Now().Before(launchUntil)
	if running {
		launchUntil = time.Time{}
	}
	switch {
	case err != nil:
		text(status, "Contrôle du processus impossible")
	case running:
		text(status, "Jeu ouvert — actions bloquées")
	case time.Now().Before(launchUntil):
		text(status, "Lancement Steam en cours…")
	default:
		text(status, "Jeu fermé")
	}
	if le != nil {
		text(backupStatus, "Backups inaccessibles")
	} else if latest == "" {
		text(backupStatus, "Dernière backup : aucune")
	} else {
		name := filepath.Base(latest)
		if t, e := time.ParseInLocation("20060102-150405", name[:15], time.Local); e == nil {
			text(backupStatus, "Dernière backup : "+t.Format("02/01/2006 15:04:05"))
		} else {
			text(backupStatus, "Dernière backup : "+name)
		}
	}
	toggle(backupBtn, !locked && plainDir(data.saves) == nil)
	toggle(restoreBtn, !locked && latest != "")
	toggle(launchBtn, !locked)
}
func action(id uintptr) {
	if busy {
		return
	}
	if err := guard(); err != nil {
		alert(err.Error(), 0x30)
		refresh()
		return
	}
	busy = true
	refresh()
	defer func() { busy = false; refresh() }()
	text(notice, "Opération en cours…")
	update.Call(hwnd)
	var n int
	var err error
	switch id {
	case 101:
		n, err = data.backup(guard)
		if err == nil {
			text(notice, fmt.Sprintf("Backup créée : %d fichier(s) vérifié(s).", n))
		}
	case 102:
		var latest string
		latest, err = data.latest()
		if err == nil {
			if latest == "" {
				err = errors.New("Aucune backup disponible.")
			} else if alert("Restaurer la dernière backup ?\nLa sauvegarde actuelle sera conservée en secours.", 0x34|0x100) != 6 {
				text(notice, "Restauration annulée.")
				return
			} else {
				n, err = data.restore(latest, guard)
			}
		}
		if err == nil {
			text(notice, fmt.Sprintf("Backup restaurée : %d fichier(s) vérifié(s).", n))
		}
	case 103:
		r, _, _ := shell.NewProc("ShellExecuteW").Call(hwnd, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16("steam://rungameid/3241660"))), 0, 0, 1)
		if r <= 32 {
			err = fmt.Errorf("Steam n’a pas pu lancer le jeu (code %d).", r)
		} else {
			launchUntil = time.Now().Add(20 * time.Second)
			text(notice, "Demande de lancement envoyée à Steam.")
		}
	}
	if err != nil {
		text(notice, "Action interrompue.")
		alert(err.Error(), 0x10)
	}
}
func control(class, label string, style, id uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(label))), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), hwnd, id, 0, 0)
	font, _, _ := g.NewProc("GetStockObject").Call(17)
	send.Call(r, 0x30, font, 1)
	return r
}
func windowProc(h, m, w, l uintptr) uintptr {
	switch m {
	case wmCreate:
		hwnd = h
		control("STATIC", "REPO REWIND", 0x50000000, 0, 20, 16, 360, 24)
		status = control("STATIC", "Vérification du jeu…", 0x50000000, 0, 20, 44, 360, 22)
		backupStatus = control("STATIC", "", 0x50000000, 0, 20, 68, 360, 22)
		backupBtn = control("BUTTON", "Créer une backup", 0x50010000, 101, 20, 102, 360, 43)
		restoreBtn = control("BUTTON", "Restaurer la dernière backup", 0x50010000, 102, 20, 153, 360, 43)
		launchBtn = control("BUTTON", "Lancer R.E.P.O.", 0x50010000, 103, 20, 204, 360, 43)
		notice = control("STATIC", "Prêt.", 0x50000000, 0, 20, 262, 360, 46)
		setTimer.Call(h, 1, 750, 0)
		refresh()
		return 0
	case wmCommand:
		id := w & 0xffff
		if w>>16 == 0 && id >= 101 && id <= 103 {
			action(id)
			return 0
		}
	case wmTimer:
		refresh()
		return 0
	case wmDestroy:
		killTimer.Call(h, 1)
		postQuit.Call(0)
		return 0
	}
	r, _, _ := defWindow.Call(h, m, w, l)
	return r
}
func main() {
	runtime.LockOSThread()
	mutex, _, err := k.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(utf16("Local\\RepoRewind-v1"))))
	if mutex == 0 {
		alert(fmt.Sprint(err), 0x10)
		return
	}
	defer closeHandle.Call(mutex)
	if err == syscall.Errno(183) {
		alert("REPO Rewind est déjà ouvert.", 0x40)
		return
	}
	appdata := os.Getenv("APPDATA")
	if !filepath.IsAbs(appdata) {
		alert("APPDATA introuvable.", 0x10)
		return
	}
	data = newStore(filepath.Join(appdata, "..", "LocalLow"))
	if err := data.init(); err != nil {
		alert(err.Error(), 0x10)
		return
	}
	instance, _, _ := k.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := u.NewProc("LoadCursorW").Call(0, 32512)
	name, _ := syscall.UTF16PtrFromString("RepoRewindWindow")
	wc := wndClass{size: uint32(unsafe.Sizeof(wndClass{})), proc: syscall.NewCallback(windowProc), instance: instance, cursor: cursor, background: 16, name: uintptr(unsafe.Pointer(name))}
	r, _, e := register.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(name)
	if r == 0 {
		alert(fmt.Sprint(e), 0x10)
		return
	}
	screenW, _, _ := u.NewProc("GetSystemMetrics").Call(0)
	screenH, _, _ := u.NewProc("GetSystemMetrics").Call(1)
	const width = 416
	const height = 356
	h, _, e := createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16("REPO Rewind"))), 0x00CA0000, uintptr((int(screenW)-width)/2), uintptr((int(screenH)-height)/2), width, height, 0, 0, instance, 0)
	if h == 0 {
		alert(fmt.Sprint(e), 0x10)
		return
	}
	show.Call(h, 1)
	update.Call(h)
	var m msg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
