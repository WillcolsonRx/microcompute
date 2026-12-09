//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	gdiplusDLL             = syscall.NewLazyDLL("gdiplus.dll")
	procGdiplusStartup     = gdiplusDLL.NewProc("GdiplusStartup")
	procGdiplusShutdown    = gdiplusDLL.NewProc("GdiplusShutdown")
	procCreateFromHDC      = gdiplusDLL.NewProc("GdipCreateFromHDC")
	procDeleteGraphics     = gdiplusDLL.NewProc("GdipDeleteGraphics")
	procSetSmoothingMode   = gdiplusDLL.NewProc("GdipSetSmoothingMode")
	procSetTextHint        = gdiplusDLL.NewProc("GdipSetTextRenderingHint")
	procCreateSolidFill    = gdiplusDLL.NewProc("GdipCreateSolidFill")
	procDeleteBrush        = gdiplusDLL.NewProc("GdipDeleteBrush")
	procCreatePen1         = gdiplusDLL.NewProc("GdipCreatePen1")
	procDeletePen          = gdiplusDLL.NewProc("GdipDeletePen")
	procCreatePath         = gdiplusDLL.NewProc("GdipCreatePath")
	procDeletePath         = gdiplusDLL.NewProc("GdipDeletePath")
	procAddPathArc         = gdiplusDLL.NewProc("GdipAddPathArc")
	procClosePathFigure    = gdiplusDLL.NewProc("GdipClosePathFigure")
	procFillPath           = gdiplusDLL.NewProc("GdipFillPath")
	procDrawPath           = gdiplusDLL.NewProc("GdipDrawPath")
	procFillEllipse        = gdiplusDLL.NewProc("GdipFillEllipse")
	procDrawLine           = gdiplusDLL.NewProc("GdipDrawLine")
	procCreateFontFamily   = gdiplusDLL.NewProc("GdipCreateFontFamilyFromName")
	procDeleteFontFamily   = gdiplusDLL.NewProc("GdipDeleteFontFamily")
	procCreateFont         = gdiplusDLL.NewProc("GdipCreateFont")
	procDeleteFont         = gdiplusDLL.NewProc("GdipDeleteFont")
	procCreateStringFormat = gdiplusDLL.NewProc("GdipCreateStringFormat")
	procDeleteStringFormat = gdiplusDLL.NewProc("GdipDeleteStringFormat")
	procSetStringAlign     = gdiplusDLL.NewProc("GdipSetStringFormatAlign")
	procSetStringLineAlign = gdiplusDLL.NewProc("GdipSetStringFormatLineAlign")
	procDrawString         = gdiplusDLL.NewProc("GdipDrawString")
)

type gdiplusStartupInput struct {
	GdiplusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

type rectF struct {
	X, Y, Width, Height float32
}

func gpStartup() uintptr {
	var token uintptr
	in := gdiplusStartupInput{GdiplusVersion: 1}
	_, _, _ = procGdiplusStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&in)), 0)
	return token
}

func gpShutdown(token uintptr) {
	if token != 0 {
		_, _, _ = procGdiplusShutdown.Call(token)
	}
}

func gpNewGraphics(hdc uintptr) uintptr {
	var g uintptr
	_, _, _ = procCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&g)))
	if g != 0 {
		_, _, _ = procSetSmoothingMode.Call(g, 4) // SmoothingModeAntiAlias
		_, _, _ = procSetTextHint.Call(g, 5)      // TextRenderingHintClearTypeGridFit
	}
	return g
}

func gpDeleteGraphics(g uintptr) {
	if g != 0 {
		_, _, _ = procDeleteGraphics.Call(g)
	}
}

func gpSolidBrush(argb uint32) uintptr {
	var b uintptr
	_, _, _ = procCreateSolidFill.Call(uintptr(argb), uintptr(unsafe.Pointer(&b)))
	return b
}

func gpDeleteBrush(b uintptr) {
	if b != 0 {
		_, _, _ = procDeleteBrush.Call(b)
	}
}

func gpPen(argb uint32, width float32) uintptr {
	var p uintptr
	_, _, _ = procCreatePen1.Call(uintptr(argb), uintptr(mathFloat32Bits(width)), 2, uintptr(unsafe.Pointer(&p)))
	return p
}

func gpDeletePen(p uintptr) {
	if p != 0 {
		_, _, _ = procDeletePen.Call(p)
	}
}

func gpRoundRectPath(x, y, w, h, r float32) uintptr {
	var path uintptr
	_, _, _ = procCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return 0
	}
	d := r * 2
	if d > w {
		d = w
	}
	if d > h {
		d = h
	}
	if d <= 0 {
		d = 1
	}
	_, _, _ = procAddPathArc.Call(path, f32(x), f32(y), f32(d), f32(d), f32(180), f32(90))
	_, _, _ = procAddPathArc.Call(path, f32(x+w-d), f32(y), f32(d), f32(d), f32(270), f32(90))
	_, _, _ = procAddPathArc.Call(path, f32(x+w-d), f32(y+h-d), f32(d), f32(d), f32(0), f32(90))
	_, _, _ = procAddPathArc.Call(path, f32(x), f32(y+h-d), f32(d), f32(d), f32(90), f32(90))
	_, _, _ = procClosePathFigure.Call(path)
	return path
}

func gpFillRoundRect(g uintptr, argb uint32, x, y, w, h, r float32) {
	b := gpSolidBrush(argb)
	defer gpDeleteBrush(b)
	path := gpRoundRectPath(x, y, w, h, r)
	if path == 0 {
		return
	}
	defer procDeletePath.Call(path)
	_, _, _ = procFillPath.Call(g, b, path)
}

func gpDrawRoundRect(g uintptr, argb uint32, width, x, y, w, h, r float32) {
	p := gpPen(argb, width)
	defer gpDeletePen(p)
	path := gpRoundRectPath(x, y, w, h, r)
	if path == 0 {
		return
	}
	defer procDeletePath.Call(path)
	_, _, _ = procDrawPath.Call(g, p, path)
}

func gpFillCircle(g uintptr, argb uint32, cx, cy, r float32) {
	b := gpSolidBrush(argb)
	defer gpDeleteBrush(b)
	_, _, _ = procFillEllipse.Call(g, b, f32(cx-r), f32(cy-r), f32(r*2), f32(r*2))
}

func gpDrawLine(g uintptr, argb uint32, width, x1, y1, x2, y2 float32) {
	p := gpPen(argb, width)
	defer gpDeletePen(p)
	_, _, _ = procDrawLine.Call(g, p, f32(x1), f32(y1), f32(x2), f32(y2))
}

// gpText draws anti-aliased Segoe UI / Consolas text. align: 0=left, 1=center, 2=right. style: 0=regular, 1=bold.
func gpText(g uintptr, familyName, text string, size float32, style int32, argb uint32, x, y, w, h float32, align int32, vCenter bool) {
	famPtr, _ := syscall.UTF16PtrFromString(familyName)
	var fam uintptr
	_, _, _ = procCreateFontFamily.Call(uintptr(unsafe.Pointer(famPtr)), 0, uintptr(unsafe.Pointer(&fam)))
	if fam == 0 {
		fallback, _ := syscall.UTF16PtrFromString("Arial")
		_, _, _ = procCreateFontFamily.Call(uintptr(unsafe.Pointer(fallback)), 0, uintptr(unsafe.Pointer(&fam)))
	}
	if fam == 0 {
		return
	}
	defer procDeleteFontFamily.Call(fam)

	var font uintptr
	_, _, _ = procCreateFont.Call(fam, f32(size), uintptr(style), 2, uintptr(unsafe.Pointer(&font))) // UnitPixel=2
	if font == 0 {
		return
	}
	defer procDeleteFont.Call(font)

	var sf uintptr
	_, _, _ = procCreateStringFormat.Call(0, 0, uintptr(unsafe.Pointer(&sf)))
	if sf != 0 {
		defer procDeleteStringFormat.Call(sf)
		_, _, _ = procSetStringAlign.Call(sf, uintptr(align))
		if vCenter {
			_, _, _ = procSetStringLineAlign.Call(sf, 1)
		}
	}

	b := gpSolidBrush(argb)
	defer gpDeleteBrush(b)

	u16, _ := syscall.UTF16FromString(text)
	rc := rectF{X: x, Y: y, Width: w, Height: h}
	_, _, _ = procDrawString.Call(g, uintptr(unsafe.Pointer(&u16[0])), uintptr(int32(len(u16)-1)), font, uintptr(unsafe.Pointer(&rc)), sf, b)
}

func f32(v float32) uintptr {
	return uintptr(mathFloat32Bits(v))
}

func mathFloat32Bits(f float32) uint32 {
	return *(*uint32)(unsafe.Pointer(&f))
}
