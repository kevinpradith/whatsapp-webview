//go:build windows
// +build windows

package edge

import (
	"unsafe"

	"github.com/jchv/go-webview2/internal/w32"
	"golang.org/x/sys/windows"
)

// This file is not part of upstream, which does not tell the program where a page
// wants to go.

// linkHandler is what WebView2 calls for both events.
type linkHandler struct {
	vtbl   *linkHandlerVtbl
	handle func(args unsafe.Pointer)
}

type linkHandlerVtbl struct {
	_IUnknownVtbl
	Invoke ComProc
}

var linkHandlerFn = linkHandlerVtbl{
	_IUnknownVtbl{
		NewComProc(func(_ *linkHandler, _, _ uintptr) uintptr { return 0 }),
		NewComProc(func(_ *linkHandler) uintptr { return 1 }),
		NewComProc(func(_ *linkHandler) uintptr { return 1 }),
	},
	NewComProc(func(this *linkHandler, _ *ICoreWebView2, args unsafe.Pointer) uintptr {
		this.handle(args)
		return 0
	}),
}

// linkHandlers keeps them from being collected: only WebView2 holds on to them.
var linkHandlers []*linkHandler

// What the events hand over. The order of the methods is that of WebView2.h in the
// Microsoft.Web.WebView2 package, up to the last one used here.

type navigationStartingEventArgs struct {
	vtbl *struct {
		_IUnknownVtbl
		GetURI             ComProc
		GetIsUserInitiated ComProc
		GetIsRedirected    ComProc
		GetRequestHeaders  ComProc
		GetCancel          ComProc
		PutCancel          ComProc
	}
}

type newWindowRequestedEventArgs struct {
	vtbl *struct {
		_IUnknownVtbl
		GetURI             ComProc
		PutNewWindow       ComProc
		GetNewWindow       ComProc
		PutHandled         ComProc
		GetHandled         ComProc
		GetIsUserInitiated ComProc
	}
}

// text returns the string that a getter of an interface hands over.
func text(get ComProc, of unsafe.Pointer) string {
	var s *uint16
	_, _, _ = get.Call(uintptr(of), uintptr(unsafe.Pointer(&s)))
	defer windows.CoTaskMemFree(unsafe.Pointer(s))
	return w32.Utf16PtrToString(s)
}

// Link is an address that a page, or a frame in it, wants to go to.
type Link struct {
	Page    string // what the window shows
	Address string
	Popup   bool // for a window nobody clicked for, which a browser keeps closed
}

// HandleLinks asks take about every address that is to replace the page in the
// window, and about every one that is to open in a window of its own. What take
// answers with true does not open in here.
func (e *Chromium) HandleLinks(take func(Link) bool) {
	listen := func(add ComProc, handle func(args unsafe.Pointer)) {
		handler := &linkHandler{&linkHandlerFn, handle}
		linkHandlers = append(linkHandlers, handler)
		var token _EventRegistrationToken
		_, _, _ = add.Call(uintptr(unsafe.Pointer(e.webview)), uintptr(unsafe.Pointer(handler)), uintptr(unsafe.Pointer(&token)))
	}
	page := func() string { return text(e.webview.vtbl.GetSource, unsafe.Pointer(e.webview)) }

	listen(e.webview.vtbl.AddNavigationStarting, func(args unsafe.Pointer) {
		event := (*navigationStartingEventArgs)(args).vtbl
		if take(Link{Page: page(), Address: text(event.GetURI, args)}) {
			_, _, _ = event.PutCancel.Call(uintptr(args), 1)
		}
	})
	listen(e.webview.vtbl.AddNewWindowRequested, func(args unsafe.Pointer) {
		event := (*newWindowRequestedEventArgs)(args).vtbl
		var clicked int32
		_, _, _ = event.GetIsUserInitiated.Call(uintptr(args), uintptr(unsafe.Pointer(&clicked)))
		if take(Link{Page: page(), Address: text(event.GetURI, args), Popup: clicked == 0}) {
			_, _, _ = event.PutHandled.Call(uintptr(args), 1)
		}
	})
}
