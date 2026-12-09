//go:build windows

package main

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/WillcolsonRx/microcompute/internal/installer"
	"golang.org/x/sys/windows"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procShowWindow            = user32.NewProc("ShowWindow")
	procUpdateWindow          = user32.NewProc("UpdateWindow")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procBeginPaint            = user32.NewProc("BeginPaint")
	procEndPaint              = user32.NewProc("EndPaint")
	procInvalidateRect        = user32.NewProc("InvalidateRect")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procGetClientRect         = user32.NewProc("GetClientRect")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procSetCursor             = user32.NewProc("SetCursor")
	procGetDC                 = user32.NewProc("GetDC")
	procReleaseDC             = user32.NewProc("ReleaseDC")
	procCreateIconFromResEx   = user32.NewProc("CreateIconFromResourceEx")
	procSendMessageW          = user32.NewProc("SendMessageW")
	procSetProcessDpiAwareCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
	procOpenClipboard         = user32.NewProc("OpenClipboard")
	procEmptyClipboard        = user32.NewProc("EmptyClipboard")
	procSetClipboardData      = user32.NewProc("SetClipboardData")
	procCloseClipboard        = user32.NewProc("CloseClipboard")
	procMessageBoxW           = user32.NewProc("MessageBoxW")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")

	procSHBrowseForFolderW    = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW  = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree         = ole32.NewProc("CoTaskMemFree")
	procCoInitializeEx        = ole32.NewProc("CoInitializeEx")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wmDestroy     = 0x0002
	wmPaint       = 0x000F
	wmSetIcon     = 0x0080
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmAppProgress = 0x8001
	wmAppDone     = 0x8002

	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsVisible     = 0x10000000

	idcArrow = 32512
	idcHand  = 32649

	baseW = 840
	baseH = 550
)

type pageID int

const (
	pageWelcome pageID = iota
	pageOptions
	pageInstalling
	pageFinish
	pageUninstallConfirm
	pageUninstalling
	pageUninstallDone
)

type hitRegion struct {
	id         string
	x, y, w, h float32
	hand       bool
	onClick    func()
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ X, Y int32 }

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type rect struct{ Left, Top, Right, Bottom int32 }

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type wizardApp struct {
	hwnd            uintptr
	scale           float32
	page            pageID
	opts            installer.Options
	licenseAccepted bool
	showLicense     bool

	progressPct int
	statusText  string
	mu          sync.Mutex
	logs        []string
	result      installer.InstallResult
	installErr  error
	copiedFlash bool

	hoverID string
	hits    []hitRegion
}

var activeApp *wizardApp

func runGUI(opts installer.Options, uninstall bool) error {
	// Per-Monitor DPI v2 awareness
	_, _, _ = procSetProcessDpiAwareCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	_, _, _ = procCoInitializeEx.Call(0, 2)               // COINIT_APARTMENTTHREADED

	token := gpStartup()
	defer gpShutdown(token)

	if opts.InstallDir == "" {
		opts.InstallDir = installer.DefaultInstallDir(opts.Scope)
	}

	app := &wizardApp{
		scale:           1.0,
		page:            pageWelcome,
		opts:            opts,
		licenseAccepted: true,
		statusText:      "Preparing installation...",
	}
	if uninstall {
		app.page = pageUninstallConfirm
	}
	activeApp = app

	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName, _ := syscall.UTF16PtrFromString("MicroComputeSetupWnd")
	titleStr := "MicroCompute Setup"
	if uninstall {
		titleStr = "MicroCompute Uninstall"
	}
	wndTitle, _ := syscall.UTF16PtrFromString(titleStr)
	arrow, _, _ := procLoadCursorW.Call(0, idcArrow)

	icoBytes := installer.GenerateAppICO()
	var hIcon uintptr
	if len(icoBytes) > 22 {
		// Pass ICONDIRENTRY payload offset (6 + 16 = 22)
		hIcon, _, _ = procCreateIconFromResEx.Call(
			uintptr(unsafe.Pointer(&icoBytes[22])),
			uintptr(len(icoBytes)-22),
			1,
			0x00030000,
			32, 32, 0,
		)
	}

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		style:         0x0003, // CS_HREDRAW | CS_VREDRAW
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hIcon:         hIcon,
		hIconSm:       hIcon,
		hCursor:       arrow,
		lpszClassName: clsName,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uintptr(wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsVisible)
	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(wndTitle)),
		style,
		180, 120,
		baseW+16, baseH+39,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %v", err)
	}
	app.hwnd = hwnd

	if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi > 0 {
		app.scale = float32(dpi) / 96.0
		// Resize window cleanly to DPI-scaled size
		setWindowPos := user32.NewProc("SetWindowPos")
		_, _, _ = setWindowPos.Call(hwnd, 0, 140, 90,
			uintptr(int32(float32(baseW)*app.scale)+16),
			uintptr(int32(float32(baseH)*app.scale)+39),
			0x0004, // SWP_NOZORDER
		)
	}

	// Enable Windows 11/10 dark titlebar (DWMWA_USE_IMMERSIVE_DARK_MODE = 20)
	darkVal := int32(1)
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&darkVal)), unsafe.Sizeof(darkVal))
	if hIcon != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, 0, hIcon)
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, 1, hIcon)
	}

	_, _, _ = procShowWindow.Call(hwnd, 5) // SW_SHOW
	_, _, _ = procUpdateWindow.Call(hwnd)

	var m msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	app := activeApp
	switch msg {
	case wmPaint:
		if app != nil {
			var ps paintStruct
			hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			var cr rect
			_, _, _ = procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
			app.paintToHDC(hdc, cr.Right-cr.Left, cr.Bottom-cr.Top)
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case wmMouseMove:
		if app != nil {
			x := float32(int16(lParam&0xFFFF)) / app.scale
			y := float32(int16((lParam>>16)&0xFFFF)) / app.scale
			newHover := ""
			hand := false
			for _, h := range app.hits {
				if x >= h.x && x <= h.x+h.w && y >= h.y && y <= h.y+h.h {
					newHover = h.id
					hand = h.hand
					break
				}
			}
			curID := uintptr(idcArrow)
			if hand {
				curID = idcHand
			}
			c, _, _ := procLoadCursorW.Call(0, curID)
			_, _, _ = procSetCursor.Call(c)
			if newHover != app.hoverID {
				app.hoverID = newHover
				app.redraw()
			}
			return 0
		}
	case wmLButtonDown:
		if app != nil {
			x := float32(int16(lParam&0xFFFF)) / app.scale
			y := float32(int16((lParam>>16)&0xFFFF)) / app.scale
			for _, h := range app.hits {
				if x >= h.x && x <= h.x+h.w && y >= h.y && y <= h.y+h.h && h.onClick != nil {
					h.onClick()
					break
				}
			}
			return 0
		}
	case wmAppProgress:
		if app != nil {
			app.redraw()
			return 0
		}
	case wmAppDone:
		if app != nil {
			if app.page == pageInstalling {
				app.page = pageFinish
			} else if app.page == pageUninstalling {
				app.page = pageUninstallDone
			}
			app.redraw()
			return 0
		}
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (a *wizardApp) redraw() {
	if a.hwnd != 0 {
		_, _, _ = procInvalidateRect.Call(a.hwnd, 0, 0)
	}
}

func (a *wizardApp) addHit(id string, x, y, w, h float32, hand bool, fn func()) {
	a.hits = append(a.hits, hitRegion{id: id, x: x, y: y, w: w, h: h, hand: hand, onClick: fn})
}

func (a *wizardApp) paintToHDC(hdc uintptr, pixW, pixH int32) {
	if pixW <= 0 || pixH <= 0 {
		return
	}
	memDC, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(pixW), uintptr(pixH))
	old, _, _ := procSelectObject.Call(memDC, bmp)

	g := gpNewGraphics(memDC)
	a.renderScene(g, pixW, pixH)
	gpDeleteGraphics(g)

	_, _, _ = procBitBlt.Call(hdc, 0, 0, uintptr(pixW), uintptr(pixH), memDC, 0, 0, 0x00CC0020) // SRCCOPY
	_, _, _ = procSelectObject.Call(memDC, old)
	_, _, _ = procDeleteObject.Call(bmp)
	_, _, _ = procDeleteDC.Call(memDC)
}

// runPreviewCapture renders all 4 install pages cleanly into PNGs without requiring user clicks.
func runPreviewCapture(opts installer.Options, outDir string) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	token := gpStartup()
	defer gpShutdown(token)
	if opts.InstallDir == "" {
		opts.InstallDir = installer.DefaultInstallDir(opts.Scope)
	}

	app := &wizardApp{
		scale:           1.0,
		opts:            opts,
		licenseAccepted: true,
		progressPct:     72,
		statusText:      "Updating PATH environment variable...",
		logs: []string{
			"[10%] Creating installation directory...",
			"[28%] Installing microcompute.exe...",
			"[42%] Writing application icon & uninstaller...",
			"[58%] Updating PATH environment variable...",
		},
		result: installer.InstallResult{
			InstallDir:  opts.InstallDir,
			BinaryPath:  filepath.Join(opts.InstallDir, "microcompute.exe"),
			PathUpdated: true,
			DoctorChecks: []installer.DoctorItem{
				{Category: "CONFIG", Name: "global-config", Status: "pass", Message: "Loaded valid config"},
				{Category: "LOCAL", Name: "hardware-profiler", Status: "pass", Message: "windows/amd64: 8 cores"},
				{Category: "SECURITY", Name: "ssh-known-hosts", Status: "pass", Message: "Host-key verification active"},
			},
		},
	}

	pages := []struct {
		p    pageID
		name string
	}{
		{pageWelcome, "step1-welcome.png"},
		{pageOptions, "step2-options.png"},
		{pageInstalling, "step3-installing.png"},
		{pageFinish, "step4-finish.png"},
	}

	screenDC, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screenDC)

	for _, item := range pages {
		app.page = item.p
		if err := renderToPNG(screenDC, app, baseW, baseH, filepath.Join(outDir, item.name)); err != nil {
			return err
		}
	}
	return nil
}

func renderToPNG(screenDC uintptr, app *wizardApp, w, h int32, dest string) error {
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	defer procDeleteDC.Call(memDC)

	bmi := bitmapInfoHeader{
		biSize:        40,
		biWidth:       w,
		biHeight:      -h, // top-down DIB
		biPlanes:      1,
		biBitCount:    32,
		biCompression: 0,
	}
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return fmt.Errorf("CreateDIBSection failed")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(memDC, bmp)
	defer procSelectObject.Call(memDC, old)

	g := gpNewGraphics(memDC)
	app.renderScene(g, w, h)
	gpDeleteGraphics(g)

	raw := unsafe.Slice((*byte)(bits), int(w*h*4))
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < len(raw); i += 4 {
		// BGRA -> RGBA
		img.Pix[i+0] = raw[i+2]
		img.Pix[i+1] = raw[i+1]
		img.Pix[i+2] = raw[i+0]
		img.Pix[i+3] = 255
	}

	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func (a *wizardApp) renderScene(g uintptr, pixW, pixH int32) {
	a.hits = a.hits[:0]
	s := a.scale
	sc := func(v float32) float32 { return v * s }

	// Colors (ARGB)
	const (
		colSidebar   uint32 = 0xFF0B0F19
		colMainBG    uint32 = 0xFF0F172A
		colCard      uint32 = 0xFF162032
		colCardHover uint32 = 0xFF1D2A42
		colBorder    uint32 = 0xFF283548
		colBorderAct uint32 = 0xFF38BDF8
		colCyan      uint32 = 0xFF38BDF8
		colEmerald   uint32 = 0xFF34D399
		colBtnPri    uint32 = 0xFF0EA5E9
		colBtnPriHov uint32 = 0xFF38BDF8
		colBtnSec    uint32 = 0xFF1E293B
		colBtnSecHov uint32 = 0xFF2B3B55
		colBtnDis    uint32 = 0xFF1E293B
		colTextPri   uint32 = 0xFFF8FAFC
		colTextSec   uint32 = 0xFF94A3B8
		colTextMuted uint32 = 0xFF64748B
		colDanger    uint32 = 0xFFEF4444
	)

	// Backgrounds
	gpFillRoundRect(g, colMainBG, 0, 0, float32(pixW), float32(pixH), 0)
	gpFillRoundRect(g, colSidebar, 0, 0, sc(242), float32(pixH), 0)
	gpDrawLine(g, colBorder, sc(1), sc(242), 0, sc(242), float32(pixH))

	// Sidebar Brand
	gpFillRoundRect(g, 0xFF12233B, sc(24), sc(28), sc(40), sc(40), sc(10))
	gpDrawRoundRect(g, colCyan, sc(1.4), sc(24), sc(28), sc(40), sc(40), sc(10))
	gpFillCircle(g, colCyan, sc(36), sc(54), sc(3.5))
	gpFillCircle(g, colEmerald, sc(44), sc(41), sc(3.5))
	gpFillCircle(g, colCyan, sc(52), sc(54), sc(3.5))

	gpText(g, "Segoe UI", "MicroCompute", sc(16.5), 1, colTextPri, sc(72), sc(28), sc(160), sc(24), 0, false)
	gpText(g, "Segoe UI", "v"+a.opts.Version+" Setup", sc(12), 0, colCyan, sc(72), sc(51), sc(160), sc(18), 0, false)

	// Sidebar Stepper
	steps := []struct {
		id    pageID
		num   string
		title string
	}{
		{pageWelcome, "1", "Welcome"},
		{pageOptions, "2", "Install Options"},
		{pageInstalling, "3", "Installing"},
		{pageFinish, "4", "Ready"},
	}
	if a.page >= pageUninstallConfirm {
		steps = []struct {
			id    pageID
			num   string
			title string
		}{
			{pageUninstallConfirm, "1", "Confirm Removal"},
			{pageUninstalling, "2", "Removing Files"},
			{pageUninstallDone, "3", "Completed"},
		}
	}

	sy := float32(118)
	for _, st := range steps {
		active := a.page == st.id
		done := a.page > st.id
		dotCol := uint32(0xFF1E293B)
		txtCol := colTextMuted
		numCol := colTextSec
		if active {
			dotCol = colBtnPri
			txtCol = colTextPri
			numCol = 0xFFFFFFFF
			gpFillRoundRect(g, 0xFF142136, sc(16), sc(sy-8), sc(210), sc(40), sc(8))
		} else if done {
			dotCol = 0xFF065F46
			txtCol = colEmerald
			numCol = colEmerald
		}
		gpFillCircle(g, dotCol, sc(36), sc(sy+12), sc(12))
		lbl := st.num
		if done {
			lbl = "✓"
		}
		gpText(g, "Segoe UI", lbl, sc(12), 1, numCol, sc(24), sc(sy), sc(24), sc(24), 1, true)
		gpText(g, "Segoe UI", st.title, sc(13.5), boolStyle(active), txtCol, sc(58), sc(sy), sc(144), sc(24), 0, true)
		sy += 52
	}

	gpText(g, "Segoe UI", "Your devices.\nOne compute pool.", sc(11.5), 0, colTextMuted, sc(24), sc(baseH-62), sc(180), sc(40), 0, false)

	// Main content coordinates
	mx := float32(272)
	mw := float32(baseW - 272 - 34)

	switch a.page {
	case pageWelcome:
		gpText(g, "Segoe UI", "Welcome to MicroCompute", sc(26), 1, colTextPri, sc(mx), sc(34), sc(mw), sc(36), 0, false)
		gpText(g, "Segoe UI", "Install the single-binary CLI that shares CPU, RAM, and GPU capacity across your trusted computers over standard SSH and SFTP.", sc(13.5), 0, colTextSec, sc(mx), sc(76), sc(mw), sc(44), 0, false)

		cards := []struct{ title, desc string }{
			{"Cost-Aware Placement", "Compares SSH + SFTP transfer time against compute gains so slow-link tasks stay local."},
			{"Zero Remote Daemons", "Uses existing OpenSSH and SFTP on your desktop, workstation, or homelab nodes."},
			{"Strict Trust & Safety", "Enforces ~/.ssh/known_hosts, blocks sensitive key uploads, and isolates job sandboxes."},
		}
		cy := float32(130)
		for _, c := range cards {
			gpFillRoundRect(g, colCard, sc(mx), sc(cy), sc(mw), sc(78), sc(10))
			gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(cy), sc(mw), sc(78), sc(10))
			gpFillCircle(g, colEmerald, sc(mx+20), sc(cy+23), sc(4.5))
			gpText(g, "Segoe UI", c.title, sc(14), 1, colTextPri, sc(mx+34), sc(cy+12), sc(mw-50), sc(22), 0, false)
			gpText(g, "Segoe UI", c.desc, sc(12.5), 0, colTextSec, sc(mx+34), sc(cy+36), sc(mw-50), sc(36), 0, false)
			cy += 88
		}

		// License checkbox + View License toggle
		a.drawCheckbox(g, "lic_cb", mx, 398, "I accept the MIT License", a.licenseAccepted, func() {
			a.licenseAccepted = !a.licenseAccepted
			a.redraw()
		})
		licCol := colCyan
		if a.hoverID == "lic_view" {
			licCol = colEmerald
		}
		gpText(g, "Segoe UI", "View License", sc(12.5), 0, licCol, sc(mx+210), sc(399), sc(110), sc(22), 0, true)
		a.addHit("lic_view", mx+210, 396, 110, 26, true, func() {
			a.showLicense = !a.showLicense
			a.redraw()
		})

		if a.showLicense {
			gpFillRoundRect(g, 0xFF0B0F19, sc(mx), sc(428), sc(mw), sc(52), sc(8))
			gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(428), sc(mw), sc(52), sc(8))
			gpText(g, "Segoe UI", "MIT License — Copyright (c) 2026 DhruvRx1719 & MicroCompute Contributors; portions derived from Road Runner (rr), Copyright (c) 2025 Riley Hilliard.", sc(11), 0, colTextSec, sc(mx+12), sc(435), sc(mw-24), sc(38), 0, false)
		}

		a.drawPrimaryButton(g, "next_opt", float32(baseW-34-156), float32(baseH-60), 156, 40, "Get Started →", a.licenseAccepted, func() {
			a.page = pageOptions
			a.redraw()
		})

	case pageOptions:
		gpText(g, "Segoe UI", "Installation Options", sc(24), 1, colTextPri, sc(mx), sc(32), sc(mw), sc(34), 0, false)
		gpText(g, "Segoe UI", "Choose installation scope, destination folder, and post-install setup.", sc(13), 0, colTextSec, sc(mx), sc(68), sc(mw), sc(22), 0, false)

		// Scope cards
		gpText(g, "Segoe UI", "Install Scope", sc(12.5), 1, colTextSec, sc(mx), sc(102), sc(200), sc(20), 0, false)
		cardW := (mw - 14) / 2
		a.drawScopeCard(g, "scope_user", mx, 126, cardW, 66, "Current User (Recommended)", "No admin elevation needed", a.opts.Scope == installer.ScopeUser, func() {
			a.opts.Scope = installer.ScopeUser
			a.opts.InstallDir = installer.DefaultInstallDir(installer.ScopeUser)
			a.redraw()
		})
		a.drawScopeCard(g, "scope_mach", mx+cardW+14, 126, cardW, 66, "All Users", "Requires Administrator rights", a.opts.Scope == installer.ScopeMachine, func() {
			a.opts.Scope = installer.ScopeMachine
			a.opts.InstallDir = installer.DefaultInstallDir(installer.ScopeMachine)
			a.redraw()
		})

		// Destination directory + Browse
		gpText(g, "Segoe UI", "Destination Folder", sc(12.5), 1, colTextSec, sc(mx), sc(208), sc(200), sc(20), 0, false)
		gpFillRoundRect(g, 0xFF0B0F19, sc(mx), sc(232), sc(mw-106), sc(38), sc(8))
		gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(232), sc(mw-106), sc(38), sc(8))
		gpText(g, "Consolas", a.opts.InstallDir, sc(12), 0, colTextPri, sc(mx+12), sc(232), sc(mw-126), sc(38), 0, true)

		a.drawSecondaryButton(g, "browse_dir", mx+mw-96, 232, 96, 38, "Browse...", func() {
			if picked := browseFolderDialog(a.hwnd, "Select MicroCompute Installation Folder"); picked != "" {
				a.opts.InstallDir = filepath.Join(picked, "MicroCompute")
				a.redraw()
			}
		})

		// Checkboxes
		gpText(g, "Segoe UI", "Integration & Setup", sc(12.5), 1, colTextSec, sc(mx), sc(286), sc(220), sc(20), 0, false)
		a.drawCheckbox(g, "opt_path", mx, 314, "Add MicroCompute to PATH (available immediately in new terminals)", a.opts.AddToPath, func() {
			a.opts.AddToPath = !a.opts.AddToPath
			a.redraw()
		})
		a.drawCheckbox(g, "opt_init", mx, 346, "Auto-discover SSH config & Tailscale peers (microcompute init --auto-add)", a.opts.RunInitAutoAdd, func() {
			a.opts.RunInitAutoAdd = !a.opts.RunInitAutoAdd
			a.redraw()
		})
		a.drawCheckbox(g, "opt_sc", mx, 378, "Create Start Menu shortcut (MicroCompute Terminal)", a.opts.CreateShortcut, func() {
			a.opts.CreateShortcut = !a.opts.CreateShortcut
			a.redraw()
		})
		a.drawCheckbox(g, "opt_ps", mx, 410, "Install PowerShell tab autocompletion into profile", a.opts.InstallPSComp, func() {
			a.opts.InstallPSComp = !a.opts.InstallPSComp
			a.redraw()
		})

		a.drawSecondaryButton(g, "back_wel", mx, float32(baseH-60), 108, 40, "← Back", func() {
			a.page = pageWelcome
			a.redraw()
		})
		a.drawPrimaryButton(g, "do_install", float32(baseW-34-184), float32(baseH-60), 184, 40, "Install MicroCompute", true, func() {
			a.startInstall()
		})

	case pageInstalling:
		gpText(g, "Segoe UI", "Installing MicroCompute", sc(24), 1, colTextPri, sc(mx), sc(36), sc(mw), sc(34), 0, false)
		a.mu.Lock()
		pct := a.progressPct
		status := a.statusText
		logs := append([]string(nil), a.logs...)
		a.mu.Unlock()

		gpText(g, "Segoe UI", fmt.Sprintf("%s (%d%%)", status, pct), sc(13.5), 0, colCyan, sc(mx), sc(80), sc(mw), sc(24), 0, false)

		// Progress track & fill
		gpFillRoundRect(g, 0xFF1E293B, sc(mx), sc(118), sc(mw), sc(14), sc(7))
		fillW := (mw * float32(pct)) / 100.0
		if fillW < 14 && pct > 0 {
			fillW = 14
		}
		if fillW > 0 {
			gpFillRoundRect(g, colEmerald, sc(mx), sc(118), sc(fillW), sc(14), sc(7))
		}

		// Step log box
		gpFillRoundRect(g, 0xFF0B0F19, sc(mx), sc(154), sc(mw), sc(300), sc(10))
		gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(154), sc(mw), sc(300), sc(10))
		ly := float32(170)
		startIdx := 0
		if len(logs) > 10 {
			startIdx = len(logs) - 10
		}
		for _, line := range logs[startIdx:] {
			gpText(g, "Consolas", line, sc(12), 0, colTextSec, sc(mx+16), sc(ly), sc(mw-32), sc(22), 0, false)
			ly += 26
		}

	case pageFinish:
		if a.installErr != nil {
			gpText(g, "Segoe UI", "Installation Failed", sc(24), 1, colDanger, sc(mx), sc(36), sc(mw), sc(34), 0, false)
			gpFillRoundRect(g, 0xFF28151A, sc(mx), sc(88), sc(mw), sc(140), sc(10))
			gpDrawRoundRect(g, colDanger, sc(1.2), sc(mx), sc(88), sc(mw), sc(140), sc(10))
			gpText(g, "Segoe UI", a.installErr.Error(), sc(13), 0, colTextPri, sc(mx+16), sc(104), sc(mw-32), sc(108), 0, false)
			if a.opts.Scope == installer.ScopeMachine {
				gpText(g, "Segoe UI", "Tip: All-Users install requires running Setup as Administrator, or switch to Current User.", sc(12.5), 0, colTextSec, sc(mx), sc(248), sc(mw), sc(40), 0, false)
			}
			a.drawSecondaryButton(g, "retry_btn", mx, float32(baseH-60), 130, 40, "← Back", func() {
				a.installErr = nil
				a.page = pageOptions
				a.redraw()
			})
			a.drawPrimaryButton(g, "close_err", float32(baseW-34-130), float32(baseH-60), 130, 40, "Close", true, func() {
				_, _, _ = procPostQuitMessage.Call(0)
			})
			return
		}

		gpText(g, "Segoe UI", "MicroCompute is Ready", sc(25), 1, colEmerald, sc(mx), sc(34), sc(mw), sc(34), 0, false)
		gpText(g, "Segoe UI", "Installed: "+a.result.BinaryPath, sc(12), 0, colTextSec, sc(mx), sc(72), sc(mw), sc(36), 0, false)

		// Quick diagnostics card
		gpFillRoundRect(g, colCard, sc(mx), sc(112), sc(mw), sc(212), sc(10))
		gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(112), sc(mw), sc(212), sc(10))
		gpText(g, "Segoe UI", "Post-Install Environment Check (microcompute doctor)", sc(13), 1, colTextPri, sc(mx+16), sc(126), sc(mw-32), sc(22), 0, false)

		dy := float32(156)
		if len(a.result.DoctorChecks) == 0 {
			gpText(g, "Consolas", "[OK] Binary extracted and registered.", sc(12), 0, colTextSec, sc(mx+16), sc(dy), sc(mw-32), sc(22), 0, false)
		} else {
			for i, chk := range a.result.DoctorChecks {
				if i >= 5 {
					break
				}
				cCol := colEmerald
				tag := "[PASS]"
				if chk.Status == "warn" {
					cCol = 0xFFF59E0B
					tag = "[WARN]"
				} else if chk.Status == "fail" {
					cCol = colDanger
					tag = "[FAIL]"
				}
				gpText(g, "Consolas", fmt.Sprintf("%s %-8s %s", tag, chk.Category, chk.Message), sc(11.5), 0, cCol, sc(mx+16), sc(dy), sc(mw-32), sc(22), 0, false)
				dy += 28
			}
		}

		// Quick command snippet box
		gpFillRoundRect(g, 0xFF0B0F19, sc(mx), sc(344), sc(mw), sc(74), sc(10))
		gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(344), sc(mw), sc(74), sc(10))
		gpText(g, "Segoe UI", "Try in a new terminal:", sc(12), 1, colTextSec, sc(mx+16), sc(354), sc(200), sc(18), 0, false)
		gpText(g, "Consolas", "microcompute devices; microcompute benchmark", sc(12.5), 0, colCyan, sc(mx+16), sc(380), sc(mw-32), sc(22), 0, false)

		copyLabel := "Copy Command"
		if a.copiedFlash {
			copyLabel = "Copied!"
		}
		a.drawSecondaryButton(g, "open_term", mx, float32(baseH-60), 160, 40, "Open Terminal", func() {
			cmd := exec.Command("cmd.exe", "/C", "start", "MicroCompute", "cmd.exe", "/K", fmt.Sprintf("set PATH=%s;%%PATH%% && microcompute doctor", a.result.InstallDir))
			_ = cmd.Start()
		})
		a.drawSecondaryButton(g, "copy_cmd", mx+172, float32(baseH-60), 136, 40, copyLabel, func() {
			copyToClipboard("microcompute devices")
			a.copiedFlash = true
			a.redraw()
		})
		a.drawPrimaryButton(g, "finish_btn", float32(baseW-34-132), float32(baseH-60), 132, 40, "Finish", true, func() {
			_, _, _ = procPostQuitMessage.Call(0)
		})

	case pageUninstallConfirm:
		gpText(g, "Segoe UI", "Uninstall MicroCompute", sc(24), 1, colTextPri, sc(mx), sc(38), sc(mw), sc(34), 0, false)
		gpText(g, "Segoe UI", "This will remove MicroCompute binaries, Start Menu shortcuts, Windows Apps & Features registration, and its PATH entry. Your ~/.microcompute config & stats will remain intact.", sc(13.5), 0, colTextSec, sc(mx), sc(84), sc(mw), sc(68), 0, false)
		gpFillRoundRect(g, colCard, sc(mx), sc(172), sc(mw), sc(66), sc(10))
		gpDrawRoundRect(g, colBorder, sc(1), sc(mx), sc(172), sc(mw), sc(66), sc(10))
		gpText(g, "Segoe UI", "Install Location", sc(12), 1, colTextSec, sc(mx+16), sc(184), sc(mw-32), sc(18), 0, false)
		gpText(g, "Consolas", a.opts.InstallDir, sc(12.5), 0, colTextPri, sc(mx+16), sc(208), sc(mw-32), sc(20), 0, false)

		a.drawSecondaryButton(g, "cancel_uninst", mx, float32(baseH-60), 120, 40, "Cancel", func() {
			_, _, _ = procPostQuitMessage.Call(0)
		})
		a.drawPrimaryButton(g, "do_uninst", float32(baseW-34-160), float32(baseH-60), 160, 40, "Uninstall", true, func() {
			a.startUninstall()
		})

	case pageUninstalling:
		gpText(g, "Segoe UI", "Uninstalling MicroCompute...", sc(24), 1, colTextPri, sc(mx), sc(38), sc(mw), sc(34), 0, false)
		a.mu.Lock()
		pct := a.progressPct
		status := a.statusText
		a.mu.Unlock()
		gpText(g, "Segoe UI", fmt.Sprintf("%s (%d%%)", status, pct), sc(13.5), 0, colCyan, sc(mx), sc(82), sc(mw), sc(24), 0, false)
		gpFillRoundRect(g, 0xFF1E293B, sc(mx), sc(122), sc(mw), sc(14), sc(7))
		gpFillRoundRect(g, colCyan, sc(mx), sc(122), sc((mw*float32(pct))/100.0), sc(14), sc(7))

	case pageUninstallDone:
		gpText(g, "Segoe UI", "MicroCompute Uninstalled", sc(24), 1, colEmerald, sc(mx), sc(38), sc(mw), sc(34), 0, false)
		gpText(g, "Segoe UI", "MicroCompute was removed cleanly from your system.", sc(13.5), 0, colTextSec, sc(mx), sc(84), sc(mw), sc(32), 0, false)
		a.drawPrimaryButton(g, "close_uninst", float32(baseW-34-130), float32(baseH-60), 130, 40, "Close", true, func() {
			_, _, _ = procPostQuitMessage.Call(0)
		})
	}
}

func (a *wizardApp) startInstall() {
	a.page = pageInstalling
	a.progressPct = 4
	a.statusText = "Starting installation..."
	a.logs = nil
	a.installErr = nil
	a.redraw()

	go func() {
		res, err := installer.Install(context.Background(), a.opts, installer.WindowsEnvStore{}, func(ev installer.ProgressEvent) {
			a.mu.Lock()
			a.progressPct = ev.Percent
			a.statusText = ev.Message
			a.logs = append(a.logs, fmt.Sprintf("[%3d%%] %s", ev.Percent, ev.Message))
			a.mu.Unlock()
			_, _, _ = procPostMessageW.Call(a.hwnd, wmAppProgress, 0, 0)
		})
		a.mu.Lock()
		a.result = res
		a.installErr = err
		a.mu.Unlock()
		_, _, _ = procPostMessageW.Call(a.hwnd, wmAppDone, 0, 0)
	}()
}

func (a *wizardApp) startUninstall() {
	a.page = pageUninstalling
	a.progressPct = 10
	a.statusText = "Starting uninstall..."
	a.redraw()

	go func() {
		err := installer.Uninstall(context.Background(), a.opts, installer.WindowsEnvStore{}, func(ev installer.ProgressEvent) {
			a.mu.Lock()
			a.progressPct = ev.Percent
			a.statusText = ev.Message
			a.mu.Unlock()
			_, _, _ = procPostMessageW.Call(a.hwnd, wmAppProgress, 0, 0)
		})
		a.mu.Lock()
		a.installErr = err
		a.mu.Unlock()
		// Schedule self-cleanup if running from the installed microcompute-uninstall.exe
		if exe, e := os.Executable(); e == nil && strings.EqualFold(filepath.Base(exe), "microcompute-uninstall.exe") {
			c := exec.Command("cmd.exe", "/C", fmt.Sprintf(`ping 127.0.0.1 -n 3 > nul & del /Q "%s" & rmdir "%s"`, exe, filepath.Dir(exe)))
			c.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
			_ = c.Start()
		}
		_, _, _ = procPostMessageW.Call(a.hwnd, wmAppDone, 0, 0)
	}()
}

func (a *wizardApp) drawScopeCard(g uintptr, id string, x, y, w, h float32, title, sub string, selected bool, fn func()) {
	s := a.scale
	bg := uint32(0xFF162032)
	border := uint32(0xFF283548)
	if a.hoverID == id {
		bg = 0xFF1D2A42
	}
	if selected {
		bg = 0xFF13263E
		border = 0xFF38BDF8
	}
	gpFillRoundRect(g, bg, x*s, y*s, w*s, h*s, 10*s)
	gpDrawRoundRect(g, border, 1.4*s, x*s, y*s, w*s, h*s, 10*s)

	dot := uint32(0xFF334155)
	if selected {
		dot = 0xFF38BDF8
	}
	gpFillCircle(g, dot, (x+18)*s, (y+24)*s, 6*s)
	gpText(g, "Segoe UI", title, 13*s, 1, 0xFFF8FAFC, (x+32)*s, (y+12)*s, (w-42)*s, 20*s, 0, false)
	gpText(g, "Segoe UI", sub, 11.5*s, 0, 0xFF94A3B8, (x+32)*s, (y+36)*s, (w-42)*s, 18*s, 0, false)
	a.addHit(id, x, y, w, h, true, fn)
}

func (a *wizardApp) drawCheckbox(g uintptr, id string, x, y float32, label string, checked bool, fn func()) {
	s := a.scale
	boxBG := uint32(0xFF0B0F19)
	border := uint32(0xFF475569)
	if checked {
		boxBG = 0xFF0EA5E9
		border = 0xFF38BDF8
	}
	gpFillRoundRect(g, boxBG, x*s, y*s, 18*s, 18*s, 4*s)
	gpDrawRoundRect(g, border, 1.2*s, x*s, y*s, 18*s, 18*s, 4*s)
	if checked {
		gpText(g, "Segoe UI", "✓", 12*s, 1, 0xFFFFFFFF, x*s, (y-1)*s, 18*s, 18*s, 1, true)
	}
	gpText(g, "Segoe UI", label, 12.5*s, 0, 0xFFE2E8F0, (x+26)*s, (y-2)*s, 520*s, 22*s, 0, true)
	a.addHit(id, x, y-2, 520, 24, true, fn)
}

func (a *wizardApp) drawPrimaryButton(g uintptr, id string, x, y, w, h float32, label string, enabled bool, fn func()) {
	s := a.scale
	bg := uint32(0xFF0EA5E9)
	txt := uint32(0xFFFFFFFF)
	if !enabled {
		bg = 0xFF1E293B
		txt = 0xFF64748B
	} else if a.hoverID == id {
		bg = 0xFF38BDF8
	}
	gpFillRoundRect(g, bg, x*s, y*s, w*s, h*s, 8*s)
	gpText(g, "Segoe UI", label, 13.5*s, 1, txt, x*s, y*s, w*s, h*s, 1, true)
	if enabled {
		a.addHit(id, x, y, w, h, true, fn)
	}
}

func (a *wizardApp) drawSecondaryButton(g uintptr, id string, x, y, w, h float32, label string, fn func()) {
	s := a.scale
	bg := uint32(0xFF1E293B)
	if a.hoverID == id {
		bg = 0xFF2B3B55
	}
	gpFillRoundRect(g, bg, x*s, y*s, w*s, h*s, 8*s)
	gpDrawRoundRect(g, 0xFF334155, 1*s, x*s, y*s, w*s, h*s, 8*s)
	gpText(g, "Segoe UI", label, 13*s, 0, 0xFFE2E8F0, x*s, y*s, w*s, h*s, 1, true)
	a.addHit(id, x, y, w, h, true, fn)
}

func boolStyle(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func browseFolderDialog(hwnd uintptr, title string) string {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	buf := make([]uint16, 260)
	bi := browseInfoW{
		hwndOwner:      hwnd,
		pszDisplayName: &buf[0],
		lpszTitle:      tPtr,
		ulFlags:        0x00000041, // BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer procCoTaskMemFree.Call(pidl)
	out := make([]uint16, 260)
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&out[0])))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(out)
}

func copyToClipboard(text string) {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return
	}
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return
	}
	defer procCloseClipboard.Call()
	_, _, _ = procEmptyClipboard.Call()

	byteLen := len(u16) * 2
	hMem, _, _ := procGlobalAlloc.Call(0x0002, uintptr(byteLen)) // GMEM_MOVEABLE
	if hMem == 0 {
		return
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return
	}
	_, _, _ = procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), uintptr(byteLen))
	_, _, _ = procGlobalUnlock.Call(hMem)
	_, _, _ = procSetClipboardData.Call(13, hMem) // CF_UNICODETEXT=13
}

var _ = procMessageBoxW
