package edge

import (
	"unsafe"
)

// COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL selects how aggressively the WebView2
// runtime trims its own memory. LOW drops caches and pages memory out without
// pausing script execution, so the WhatsApp Web websocket stays connected.
type COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL uint32

const (
	COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL_NORMAL COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL = 0
	COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL_LOW    COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL = 1
)

// iCoreWebView2_19Vtbl names only the slots this application calls. The 46
// methods the runtime added across ICoreWebView2_4 through ICoreWebView2_18 are
// reserved as unnamed padding so that the two MemoryUsageTargetLevel entries
// land at their real offsets. Slot order verified against WebView2.h from the
// Microsoft.Web.WebView2 package.
type iCoreWebView2_19Vtbl struct {
	iCoreWebView2_3Vtbl
	_                         [46]ComProc // ICoreWebView2_4 through ICoreWebView2_18
	GetMemoryUsageTargetLevel ComProc
	PutMemoryUsageTargetLevel ComProc
}

// The vtable must contain exactly 121 entries: 3 from IUnknown plus the 118
// methods of ICoreWebView2 through ICoreWebView2_19. This index expression
// fails to compile if the padding above ever stops matching.
var _ = [1]struct{}{}[unsafe.Sizeof(iCoreWebView2_19Vtbl{})/unsafe.Sizeof(ComProc(0))-121]

type ICoreWebView2_19 struct {
	vtbl *iCoreWebView2_19Vtbl
}

func (i *ICoreWebView2_19) PutMemoryUsageTargetLevel(level COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL) uintptr {
	hr, _, _ := i.vtbl.PutMemoryUsageTargetLevel.Call(
		uintptr(unsafe.Pointer(i)),
		uintptr(level),
	)
	return hr
}

// GetICoreWebView2_19 returns nil on runtimes older than 1.0.1722.45, which do
// not implement the interface.
func (i *ICoreWebView2) GetICoreWebView2_19() *ICoreWebView2_19 {
	var result *ICoreWebView2_19

	iid := NewGUID("{6921F954-79B0-437F-A997-C85811897C68}")
	hr, _, _ := i.vtbl.QueryInterface.Call(
		uintptr(unsafe.Pointer(i)),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&result)))
	if hr != 0 {
		return nil
	}

	return result
}

func (e *Chromium) GetICoreWebView2_19() *ICoreWebView2_19 {
	if e.webview == nil {
		return nil
	}
	return e.webview.GetICoreWebView2_19()
}
