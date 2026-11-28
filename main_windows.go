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
	u                                                                                     = syscall.NewLazyDLL("user32.dll")
	k                                                                                     = syscall.NewLazyDLL("kernel32.dll")
	g                                                                                     = syscall.NewLazyDLL("gdi32.dll")
	shell                                                                                 = syscall.NewLazyDLL("shell32.dll")
	createWindow                                                                          = u.NewProc("CreateWindowExW")
	defWindow                                                                             = u.NewProc("DefWindowProcW")
	register                                                                              = u.NewProc("RegisterClassExW")
	setText                                                                               = u.NewProc("SetWindowTextW")
	enable                                                                                = u.NewProc("EnableWindow")
	send                                                                                  = u.NewProc("SendMessageW")
	messageBox                                                                            = u.NewProc("MessageBoxW")
	update                                                                                = u.NewProc("UpdateWindow")
	show                                                                                  = u.NewProc("ShowWindow")
	postQuit                                                                              = u.NewProc("PostQuitMessage")
	setTimer                                                                              = u.NewProc("SetTimer")
	killTimer                                                                             = u.NewProc("KillTimer")
	getMessage                                                                            = u.NewProc("GetMessageW")
	translate                                                                             = u.NewProc("TranslateMessage")
	dispatch                                                                              = u.NewProc("DispatchMessageW")
	snapshot                                                                              = k.NewProc("CreateToolhelp32Snapshot")
	first                                                                                 = k.NewProc("Process32FirstW")
	next                                                                                  = k.NewProc("Process32NextW")
	closeHandle                                                                           = k.NewProc("CloseHandle")
	hwnd, backupBtn, restoreBtn, launchBtn, selectBackup, renameBtn, deleteBtn, folderBtn uintptr
	choices                                                                               []backupEntry
	selectedPath                                                                          string
	choiceLabels                                                                          = map[string]string{}
	data                                                                                  store
	busy                                                                                  bool
	launchUntil                                                                           time.Time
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
	entries, le := data.snapshots()
	if le == nil {
		syncChoices(entries)
	}
	var latest backupEntry
	for _, e := range entries {
		if !e.recovery {
			latest = e
			break
		}
	}
	// The timer may defer repaint during a mouse click; still disable actions
	// against a backup that has disappeared from disk.
	hasSelection := false
	for _, e := range entries {
		if e.path == selectedPath {
			hasSelection = true
			break
		}
	}
	locked := busy || running || err != nil || le != nil || time.Now().Before(launchUntil)
	if running {
		launchUntil = time.Time{}
	}
	switch {
	case err != nil:
		statusKind = 2
		setStatus("Contrôle du processus impossible")
	case running:
		statusKind = 2
		setStatus("Jeu ouvert — actions bloquées")
	case time.Now().Before(launchUntil):
		statusKind = 1
		setStatus("Lancement Steam en cours…")
	default:
		statusKind = 0
		setStatus("Jeu fermé")
	}
	if le != nil {
		setBackupStatus("Backups inaccessibles")
	} else if latest.path == "" {
		setBackupStatus("Aucune sauvegarde disponible")
	} else {
		setBackupStatus(latest.date.Format("02/01/2006 15:04:05"))
	}
	toggle(backupBtn, !locked && plainDir(data.saves) == nil)
	toggle(restoreBtn, !locked && hasSelection)
	toggle(renameBtn, !locked && hasSelection)
	toggle(deleteBtn, !locked && hasSelection)
	toggle(folderBtn, !busy && le == nil)
	if dropOpen && (le != nil || busy) {
		closeDrop(false)
	}
	toggle(selectBackup, !busy && le == nil && len(choices) > 0)
	toggle(launchBtn, !locked)
}
func action(id uintptr) {
	if busy {
		return
	}
	if id == 107 {
		if err := ensureDir(data.backups); err != nil {
			alert(err.Error(), 0x30)
			return
		}
		r, _, _ := shell.NewProc("ShellExecuteW").Call(hwnd, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(data.backups))), 0, 0, 1)
		if r <= 32 {
			alert(fmt.Sprintf("Impossible d’ouvrir le dossier (code %d).", r), 0x30)
		}
		return
	}
	if err := guard(); err != nil {
		alert(err.Error(), 0x30)
		refresh()
		return
	}
	chosen := selectedPath // Preserve exactly what the user selected when clicking.
	chosenEntry, _ := selectedEntry()
	busy = true
	refresh()
	defer func() { busy = false; refresh() }()
	setNotice("Opération en cours…")
	update.Call(hwnd)
	var n int
	var err error
	switch id {
	case 101:
		n, err = data.backup(guard)
		if err == nil {
			setNotice(fmt.Sprintf("Backup créée : %d fichier(s) vérifié(s).", n))
			if newest, e := data.latest(); e == nil {
				selectedPath = newest
				selectChoice()
			}
		}
	case 102:
		path := chosen
		if path == "" {
			err = errors.New("Sélectionne d’abord une backup.")
		} else {
			label := choiceLabel(chosenEntry)
			if alert("Restaurer cette backup ?\n\n"+label+"\n\nLa backup sélectionnée restera intacte : elle ne sera ni modifiée ni supprimée.\n\nToutes les sauvegardes actives de R.E.P.O. seront remplacées par une copie de cette backup. ATTENTION : aucune copie de secours ne sera créée. Les sauvegardes actives actuelles seront perdues après la restauration.\n\nContinuer ?", 0x34|0x100) != 6 {
				setNotice("Restauration annulée.")
				return
			}
			n, err = data.restore(path, guard)
		}
		if err == nil {
			setNotice(fmt.Sprintf("Backup restaurée : %d fichier(s) vérifié(s).", n))
		}
	case 105:
		if chosen == "" {
			err = errors.New("Sélectionne d’abord une backup.")
			break
		}
		var name string
		var accepted bool
		name, accepted, err = askBackupName(readAlias(chosen))
		if err != nil {
			break
		}
		if !accepted {
			setNotice("Renommage annulé.")
			return
		}
		err = data.renameBackup(chosen, name, guard)
		if err == nil {
			setNotice("Nom de la backup enregistré.")
		}
	case 106:
		if chosen == "" {
			err = errors.New("Sélectionne d’abord une backup.")
			break
		}
		label := choiceLabel(chosenEntry)
		if alert("Supprimer définitivement cette backup ?\n\n"+label+"\n\nSeule cette backup sera supprimée. La sauvegarde active du jeu et les autres backups resteront intactes.\n\nCette suppression est irréversible.", 0x34|0x100) != 6 {
			setNotice("Suppression annulée.")
			return
		}
		err = data.deleteBackup(chosen, guard)
		if err == nil {
			delete(choiceLabels, chosen)
			selectedPath = ""
			setNotice("Backup supprimée.")
		}
	case 103:
		r, _, _ := shell.NewProc("ShellExecuteW").Call(hwnd, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16("steam://rungameid/3241660"))), 0, 0, 1)
		if r <= 32 {
			err = fmt.Errorf("Steam n’a pas pu lancer le jeu (code %d).", r)
		} else {
			launchUntil = time.Now().Add(20 * time.Second)
			setNotice("Demande de lancement envoyée à Steam.")
		}
	}
	if err != nil {
		setNotice("Action interrompue.")
		alert(err.Error(), 0x10)
	}
}
func windowProc(h, m, w, l uintptr) uintptr {
	switch m {
	case wmCreate:
		hwnd = h
		initUI(h)
		backupBtn = makeButton("Créer une backup", 101, 24, 162, 392, 64)
		selectBackup = makeSelector()
		if selectBackup == 0 {
			return ^uintptr(0)
		}
		renameBtn = makeButton("Renommer", 105, 24, 326, 115, 34)
		deleteBtn = makeButton("Supprimer", 106, 147, 326, 115, 34)
		folderBtn = makeButton("Ouvrir dossier", 107, 270, 326, 146, 34)
		restoreBtn = makeButton("Restaurer la backup sélectionnée", 102, 24, 374, 392, 64)
		launchBtn = makeButton("Lancer R.E.P.O.", 103, 24, 448, 392, 60)
		setNotice("Prêt.")
		setTimer.Call(h, 1, 750, 0)
		refresh()
		return 0
	case 0x000F: // WM_PAINT
		paintWindow(h)
		return 0
	case 0x0014: // WM_ERASEBKGND; WM_PAINT fills the client area
		return 1
	case 0x002C: // WM_MEASUREITEM
		if w == 108 && l != 0 {
			(*measureItem)(unsafe.Pointer(l)).height = uint32(px(rowHeight))
			return 1
		}
	case 0x0134: // WM_CTLCOLORLISTBOX
		if l == dropList && dropBrush != 0 {
			setColor.Call(w, rgb(foreground))
			g.NewProc("SetBkColor").Call(w, rgb(panel))
			return dropBrush
		}
	case 0x002B: // WM_DRAWITEM
		if w == 108 && l != 0 {
			drawChoice((*drawItem)(unsafe.Pointer(l)))
			return 1
		}
		if w >= 101 && w <= 107 && l != 0 {
			drawButton((*drawItem)(unsafe.Pointer(l)))
			return 1
		}
	case wmCommand:
		id := w & 0xffff
		if id == 104 && w>>16 == 0 {
			if !dropOpen {
				refresh()
			}
			toggleDrop()
			return 0
		}
		if w>>16 == 0 && (id >= 101 && id <= 103 || id >= 105 && id <= 107) {
			closeDrop(false)
			action(id)
			return 0
		}
	case 0x0006: // WM_ACTIVATE
		if w&0xffff == 0 {
			closeDrop(false)
		}
	case wmTimer:
		refresh()
		return 0
	case wmDestroy:
		killTimer.Call(h, 1)
		if dropBrush != 0 {
			deleteObj.Call(dropBrush)
		}
		freeUI()
		postQuit.Call(0)
		return 0
	}
	r, _, _ := defWindow.Call(h, m, w, l)
	return r
}
func main() {
	runtime.LockOSThread()
	initDPI()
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
	// Resource group 1 is embedded in the executable by icon_windows_amd64.syso.
	loadImage := u.NewProc("LoadImageW")
	large, _, _ := loadImage.Call(instance, 1, 1, 0, 0, 0x8040) // LR_DEFAULTSIZE | LR_SHARED
	small, _, _ := loadImage.Call(instance, 1, 1, uintptr(px(16)), uintptr(px(16)), 0x8000)
	wc := wndClass{size: uint32(unsafe.Sizeof(wndClass{})), proc: syscall.NewCallback(windowProc), instance: instance, cursor: cursor, icon: large, smallIcon: small, background: 0, name: uintptr(unsafe.Pointer(name))}
	r, _, e := register.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(name)
	if r == 0 {
		alert(fmt.Sprint(e), 0x10)
		return
	}
	screenW, _, _ := u.NewProc("GetSystemMetrics").Call(0)
	screenH, _, _ := u.NewProc("GetSystemMetrics").Call(1)
	const style = 0x02CA0000
	bounds := rect{0, 0, int32(px(440)), int32(px(566))}
	u.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&bounds)), style, 0, 0)
	width, height := int(bounds.right-bounds.left), int(bounds.bottom-bounds.top)
	h, _, e := createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16("REPO Rewind"))), style, uintptr((int(screenW)-width)/2), uintptr((int(screenH)-height)/2), uintptr(width), uintptr(height), 0, 0, instance, 0)
	if h == 0 {
		alert(fmt.Sprint(e), 0x10)
		return
	}
	setDarkCaption(h)
	show.Call(h, 1)
	update.Call(h)
	var m msg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if handleDropMessage(&m) {
			continue
		}
		if m.message == 0x100 && m.wparam == 9 {
			moveFocus(h)
			continue
		}
		if m.message == 0x100 {
			focus, _, _ := u.NewProc("GetFocus").Call()
			if focus == selectBackup && (m.wparam == 38 || m.wparam == 40) {
				toggleDrop()
				continue
			}
			if m.wparam == 13 && (focus == backupBtn || focus == restoreBtn || focus == launchBtn || focus == renameBtn || focus == selectBackup || focus == deleteBtn || focus == folderBtn) {
				send.Call(focus, 0x00F5, 0, 0)
				continue
			}
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
