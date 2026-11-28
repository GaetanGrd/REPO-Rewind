package main

import (
	"syscall"
	"unsafe"
)

// Native Win32 controls, custom drawn with GDI. No external UI dependency.
type rect struct{ left, top, right, bottom int32 }
type paintStruct struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}
type drawItem struct {
	ctlType, ctlID, itemID, action, state uint32
	window, dc                            uintptr
	area                                  rect
	data                                  uintptr
}

type measureItem struct {
	ctlType, ctlID, itemID, width, height uint32
	data                                  uintptr
}

var (
	dpi                                                     = 96
	fontTitle, fontBody, fontSmall, fontButton, fontSection uintptr
	statusText                                              = "Vérification du jeu…"
	backupText                                              = "—"
	noticeText                                              = "Prêt."
	statusKind                                              int
	beginPaint                                              = u.NewProc("BeginPaint")
	endPaint                                                = u.NewProc("EndPaint")
	invalidate                                              = u.NewProc("InvalidateRect")
	fillRect                                                = u.NewProc("FillRect")
	drawText                                                = u.NewProc("DrawTextW")
	selectObj                                               = g.NewProc("SelectObject")
	deleteObj                                               = g.NewProc("DeleteObject")
	brushProc                                               = g.NewProc("CreateSolidBrush")
	penProc                                                 = g.NewProc("CreatePen")
	roundRect                                               = g.NewProc("RoundRect")
	moveTo                                                  = g.NewProc("MoveToEx")
	lineTo                                                  = g.NewProc("LineTo")
	ellipse                                                 = g.NewProc("Ellipse")
	setColor                                                = g.NewProc("SetTextColor")
	setBk                                                   = g.NewProc("SetBkMode")
)

// COLORREF is 0x00BBGGRR (not the usual RGB ordering).
func rgb(c uint32) uintptr { return uintptr((c&0xff)<<16 | (c & 0xff00) | ((c >> 16) & 0xff)) }

const (
	background uint32 = 0x15191F
	panel      uint32 = 0x1D232B
	border     uint32 = 0x303943
	foreground uint32 = 0xF2F5F7
	muted      uint32 = 0xA8B3BF
	accent     uint32 = 0x91E1C5
)

func px(n int) int { return (n*dpi + 48) / 96 }
func area(x, y, w, h int) rect {
	return rect{int32(px(x)), int32(px(y)), int32(px(x + w)), int32(px(y + h))}
}
func point(n int32) uintptr { return uintptr(n) }
func initDPI() {
	// System DPI awareness keeps the whole layout and fonts aligned at launch.
	if p := u.NewProc("SetProcessDPIAware"); p.Find() == nil {
		p.Call()
	}
	if p := u.NewProc("GetDpiForSystem"); p.Find() == nil {
		if d, _, _ := p.Call(); d > 0 {
			dpi = int(d)
		}
	}
}
func setDarkCaption(h uintptr) {
	p := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if p.Find() != nil {
		return
	}
	enabled := int32(1)
	if r, _, _ := p.Call(h, 20, uintptr(unsafe.Pointer(&enabled)), 4); r != 0 {
		p.Call(h, 19, uintptr(unsafe.Pointer(&enabled)), 4)
	}
}
func newFont(size, weight int) uintptr {
	f, _, _ := g.NewProc("CreateFontW").Call(uintptr(-px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16("Segoe UI"))))
	if f == 0 {
		f, _, _ = g.NewProc("GetStockObject").Call(17)
	}
	return f
}
func initUI(h uintptr) {
	fontTitle = newFont(27, 650)
	fontBody = newFont(14, 400)
	fontSmall = newFont(12, 400)
	fontButton = newFont(16, 600)
	fontSection = newFont(12, 600)
}
func freeUI() {
	for _, f := range []uintptr{fontTitle, fontBody, fontSmall, fontButton, fontSection} {
		if f != 0 {
			deleteObj.Call(f)
		}
	}
}
func redraw() {
	if hwnd != 0 {
		invalidate.Call(hwnd, 0, 0)
	}
}
func setStatus(s string) {
	if s != statusText {
		statusText = s
		redraw()
	}
}
func setBackupStatus(s string) {
	if s != backupText {
		backupText = s
		redraw()
	}
}
func setNotice(s string) {
	if s != noticeText {
		noticeText = s
		redraw()
	}
}
func makeButton(label string, id uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(utf16("BUTTON"))), uintptr(unsafe.Pointer(utf16(label))), 0x5401000B, uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)), hwnd, id, 0, 0)
	send.Call(r, 0x30, fontButton, 1)
	return r
}
func moveFocus(h uintptr) {
	f, _, _ := u.NewProc("GetFocus").Call()
	v, _, _ := u.NewProc("GetKeyState").Call(0x10)
	reverse := v&0x8000 != 0
	list := []uintptr{backupBtn, selectBackup, renameBtn, deleteBtn, folderBtn, restoreBtn, launchBtn}
	idx := -1
	for i, b := range list {
		if b == f {
			idx = i
			break
		}
	}
	if reverse && idx < 0 {
		idx = 0
	}
	step := 1
	if reverse {
		step = -1
	}
	for i := 1; i <= len(list); i++ {
		b := list[(idx+step*i+len(list)*2)%len(list)]
		if enabled, _, _ := u.NewProc("IsWindowEnabled").Call(b); enabled != 0 {
			u.NewProc("SetFocus").Call(b)
			return
		}
	}
}
func fill(dc uintptr, r rect, c uint32) {
	b, _, _ := brushProc.Call(rgb(c))
	if b == 0 {
		return
	}
	fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	deleteObj.Call(b)
}
func rounded(dc uintptr, r rect, radius int, body, outline uint32) {
	b, _, _ := brushProc.Call(rgb(body))
	p, _, _ := penProc.Call(0, uintptr(px(1)), rgb(outline))
	oldB, _, _ := selectObj.Call(dc, b)
	oldP, _, _ := selectObj.Call(dc, p)
	roundRect.Call(dc, point(r.left), point(r.top), point(r.right), point(r.bottom), uintptr(px(radius)), uintptr(px(radius)))
	selectObj.Call(dc, oldP)
	selectObj.Call(dc, oldB)
	deleteObj.Call(p)
	deleteObj.Call(b)
}
func label(dc uintptr, r rect, f uintptr, c uint32, s string, flags uintptr) {
	old, _, _ := selectObj.Call(dc, f)
	setBk.Call(dc, 1)
	setColor.Call(dc, rgb(c))
	drawText.Call(dc, uintptr(unsafe.Pointer(utf16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800) // DT_NOPREFIX
	selectObj.Call(dc, old)
}

const single = 0x20 | 0x04 | 0x8000 // single-line, vertically centered, end ellipsis
func dot(dc uintptr, x, y int, c uint32) {
	r := area(x, y, 9, 9)
	b, _, _ := brushProc.Call(rgb(c))
	p, _, _ := penProc.Call(0, 1, rgb(c))
	ob, _, _ := selectObj.Call(dc, b)
	op, _, _ := selectObj.Call(dc, p)
	ellipse.Call(dc, point(r.left), point(r.top), point(r.right), point(r.bottom))
	selectObj.Call(dc, op)
	selectObj.Call(dc, ob)
	deleteObj.Call(p)
	deleteObj.Call(b)
}
func paintWindow(h uintptr) {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer endPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	var client rect
	u.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&client)))
	fill(dc, client, background)
	label(dc, area(24, 16, 392, 37), fontTitle, foreground, "REPO Rewind", single)
	label(dc, area(25, 54, 390, 21), fontBody, muted, "Gestionnaire de sauvegardes", single)
	rounded(dc, area(24, 88, 392, 62), 12, panel, border)
	c := accent
	if statusKind == 1 {
		c = 0xEAC487
	}
	if statusKind == 2 {
		c = 0xF2A5A5
	}
	dot(dc, 39, 103, c)
	label(dc, area(56, 95, 348, 24), fontSection, c, statusText, single)
	label(dc, area(39, 122, 128, 19), fontSmall, muted, "Dernière backup", single)
	label(dc, area(167, 122, 233, 19), fontSmall, foreground, backupText, single)
	label(dc, area(24, 237, 272, 20), fontSection, muted, "Backup à restaurer", single)
	// The footer is a lightweight operation log, not another control.
	fill(dc, area(24, 524, 392, 1), border)
	label(dc, area(24, 532, 392, 26), fontSmall, muted, noticeText, single)
}
func iconLines(dc uintptr, x, y int, c uint32, kind uint32) {
	p, _, _ := penProc.Call(0, uintptr(px(2)), rgb(c))
	old, _, _ := selectObj.Call(dc, p)
	defer func() { selectObj.Call(dc, old); deleteObj.Call(p) }()
	path := func(points ...int) {
		if len(points) < 2 {
			return
		}
		moveTo.Call(dc, uintptr(px(x+points[0])), uintptr(px(y+points[1])), 0)
		for i := 2; i+1 < len(points); i += 2 {
			lineTo.Call(dc, uintptr(px(x+points[i])), uintptr(px(y+points[i+1])))
		}
	}
	switch kind {
	case 101: // downward arrow into tray
		path(10, 1, 10, 14)
		path(5, 9, 10, 14, 15, 9)
		path(2, 14, 2, 20, 18, 20, 18, 14)
	case 102: // upward arrow out of tray
		path(10, 14, 10, 1)
		path(5, 6, 10, 1, 15, 6)
		path(2, 14, 2, 20, 18, 20, 18, 14)
	case 104: // chevron
		if dropOpen {
			path(4, 13, 10, 7, 16, 13)
		} else {
			path(4, 7, 10, 13, 16, 7)
		}
	case 105: // pencil
		path(4, 16, 5, 12, 14, 3, 18, 7, 9, 16, 4, 16)
		path(12, 5, 16, 9)
	case 106: // trash
		path(3, 5, 17, 5)
		path(7, 3, 13, 3)
		path(5, 5, 6, 18, 14, 18, 15, 5)
		path(9, 8, 9, 15)
		path(11, 8, 11, 15)
	case 107: // folder
		path(2, 6, 8, 6, 10, 9, 18, 9, 18, 17, 2, 17, 2, 6)
	case 103: // play
		path(5, 1, 18, 11, 5, 21, 5, 1)
	}
}
func drawButton(d *drawItem) {
	dc, r := d.dc, d.area
	disabled := d.state&0x4 != 0
	pressed := d.state&0x1 != 0
	focused := d.state&0x10 != 0
	bg, edge, fg, sub, ico := panel, border, foreground, muted, accent
	box := uint32(0x29343D)
	title, description := "", ""
	switch d.ctlID {
	case 101:
		title, description = "Créer une backup", "Copier la sauvegarde actuelle"
	case 102:
		title, description = "Restaurer la backup sélectionnée", "La backup restera intacte"
	case 103:
		title, description = "Lancer R.E.P.O.", "Ouvrir le jeu dans Steam"
		bg, edge, fg, sub, ico, box = 0x235C4C, 0x397A64, 0xF3FFF9, 0xC2E8DA, 0xE2FFF2, 0x32755F
	}
	if pressed {
		bg, edge = 0x2F4143, accent
		if d.ctlID == 103 {
			bg = 0x194638
		}
	}
	if disabled {
		bg, edge, fg, sub, ico, box = 0x1A2026, 0x2A323B, 0x7C8792, 0x727D87, 0x7C8792, 0x252C33
	}
	if focused && !disabled {
		edge = accent
	}
	fill(dc, r, background)
	if d.ctlID == 104 {
		if dropOpen && !disabled {
			edge = accent
		}
		rounded(dc, r, 10, bg, edge)
		title, details := "Aucune backup disponible", "Crée une backup pour commencer"
		if len(choices) > 0 {
			title, details = "Sélectionner une backup", "Choisis une sauvegarde dans la liste"
		}
		if e, ok := selectedEntry(); ok {
			title, details = choiceParts(e)
		}
		label(dc, area(13, 5, 337, 24), fontButton, fg, title, single)
		label(dc, area(13, 29, 337, 22), fontSmall, sub, details, single)
		iconLines(dc, 359, 19, ico, 104)
		return
	}
	if d.ctlID >= 105 && d.ctlID <= 107 {
		names := map[uint32]string{105: "Renommer", 106: "Supprimer", 107: "Ouvrir dossier"}
		if d.ctlID == 106 && !disabled {
			ico = 0xF2A5A5
			fg = 0xF2A5A5
			edge = 0x694348
			if pressed {
				bg = 0x492E32
			}
		}
		rounded(dc, r, 8, bg, edge)
		iconLines(dc, 9, 7, ico, d.ctlID)
		a := rect{r.left + int32(px(33)), r.top, r.right - int32(px(5)), r.bottom}
		label(dc, a, fontSection, fg, names[d.ctlID], single)
		return
	}
	rounded(dc, r, 12, bg, edge)
	height := int(r.bottom - r.top)
	cy := height / 2
	tile := rect{r.left + int32(px(13)), r.top + int32(cy-px(19)), r.left + int32(px(51)), r.top + int32(cy+px(19))}
	rounded(dc, tile, 9, box, box)
	// Button DC coordinates are in physical pixels; convert offsets for icon paths.
	ix := int(tile.left)*96/dpi + 9
	iy := int(tile.top)*96/dpi + 8
	iconLines(dc, ix, iy, ico, d.ctlID)
	a := rect{r.left + int32(px(64)), r.top + int32(cy-px(21)), r.right - int32(px(13)), r.top + int32(cy+px(1))}
	b := rect{a.left, r.top + int32(cy+px(3)), a.right, r.top + int32(cy+px(21))}
	label(dc, a, fontButton, fg, title, single)
	label(dc, b, fontSmall, sub, description, single)
}

// Owner-drawn listbox rows use the same palette as the closed selector.
func drawChoice(d *drawItem) {
	dc, r := d.dc, d.area
	fill(dc, r, panel)
	if d.itemID >= uint32(len(choices)) {
		return
	}
	e := choices[d.itemID]
	title, details := choiceParts(e)
	fg, sub := foreground, muted
	if d.state&1 != 0 {
		item := rect{r.left + int32(px(3)), r.top + int32(px(2)), r.right - int32(px(3)), r.bottom - int32(px(2))}
		rounded(dc, item, 8, 0x293F40, 0x3D6561)
		fg, sub = 0xE2FFF2, accent
	}
	label(dc, rect{r.left + int32(px(13)), r.top + int32(px(2)), r.right - int32(px(12)), r.top + int32(px(25))}, fontBody, fg, title, single)
	label(dc, rect{r.left + int32(px(13)), r.top + int32(px(25)), r.right - int32(px(12)), r.bottom - int32(px(3))}, fontSmall, sub, details, single)
	if d.state&1 == 0 {
		fill(dc, rect{r.left + int32(px(13)), r.bottom - 1, r.right - int32(px(12)), r.bottom}, border)
	}
}
