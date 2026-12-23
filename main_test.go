package main

import (
	"net/url"
	"regexp"
	"testing"

	"github.com/jchv/go-webview2/pkg/edge"
)

var links = map[string]string{
	"https://example.com/a%20b?c=d&e=f#g": "https://example.com/a%20b?c=d&e=f#g",
	"HTTPS://example.com":                 "https://example.com",
	"https://bücher.example/ü?ü":          "https://b%C3%BCcher.example/%C3%BC?%C3%BC",
	"mailto:someone@example.com":          "mailto:someone@example.com",
	"mailto:Some One <one@example.com>":   "mailto:Some%20One%20%3Cone@example.com%3E",

	// Left as they are, these would each put an argument on a command line.
	`mailto:one@example.com" /a "C:\file`: "mailto:one@example.com%22%20/a%20%22C:%5Cfile",
	`https://example.com/?" --flag "`:     "https://example.com/?%22%20--flag%20%22",
	`https://example.com/?a\`:             "https://example.com/?a%5C",

	// Neither web nor mail.
	"":                             "",
	"example.com":                  "",
	"https:":                       "",
	"https:///path":                "",
	"file:///C:/Windows/notepad":   "",
	`C:\Windows\notepad.exe`:       "",
	`\\server\share\program.exe`:   "",
	"ms-settings:":                 "",
	"javascript:alert(1)":          "",
	"https://example.com/\nsecond": "",
}

func TestExternalAddress(t *testing.T) {
	for raw, want := range links {
		if got := externalAddress(raw); got != want {
			t.Errorf("%q becomes %q, not %q", raw, got, want)
		}
	}
}

// Whatever a page sends, what comes out is a web or mail address that leads to
// the same place and holds nothing a command line could stumble over.
func FuzzExternalAddress(f *testing.F) {
	for raw := range links {
		f.Add(raw)
	}
	allowed := regexp.MustCompile(`^(https?://|mailto:)[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]*$`)

	f.Fuzz(func(t *testing.T, raw string) {
		address := externalAddress(raw)
		if address == "" {
			return
		}
		if !allowed.MatchString(address) {
			t.Fatalf("%q becomes %q", raw, address)
		}
		wanted, _ := url.Parse(raw)
		if opened, err := url.Parse(address); err == nil && opened.Host != wanted.Host {
			t.Errorf("%q leads to %q, not %q", raw, opened.Host, wanted.Host)
		}
	})
}

func TestPermission(t *testing.T) {
	const (
		allow = edge.CoreWebView2PermissionStateAllow
		ask   = edge.CoreWebView2PermissionStateDefault
	)
	for _, asked := range []struct {
		origin   string
		kind     edge.CoreWebView2PermissionKind
		expected edge.CoreWebView2PermissionState
	}{
		{"https://web.whatsapp.com/", edge.CoreWebView2PermissionKindCamera, allow},
		{"https://web.whatsapp.com/", edge.CoreWebView2PermissionKindMicrophone, allow},
		{"https://web.whatsapp.com/", edge.CoreWebView2PermissionKindNotifications, allow},
		{"https://web.whatsapp.com/", edge.CoreWebView2PermissionKindClipboardRead, allow},
		{"https://web.whatsapp.com", edge.CoreWebView2PermissionKindCamera, allow},

		// Not something WhatsApp Web uses.
		{"https://web.whatsapp.com/", edge.CoreWebView2PermissionKindGeolocation, ask},
		{"https://web.whatsapp.com/", edge.CoreWebView2PermissionKindUnknownPermission, ask},

		// Somebody else, however close the address comes.
		{"https://example.com/", edge.CoreWebView2PermissionKindCamera, ask},
		{"https://whatsapp.com/", edge.CoreWebView2PermissionKindCamera, ask},
		{"https://web.whatsapp.com.example/", edge.CoreWebView2PermissionKindCamera, ask},
		{"https://web.whatsapp.com@example.com/", edge.CoreWebView2PermissionKindCamera, ask},
		{"https://web.whatsapp.com:8443/", edge.CoreWebView2PermissionKindCamera, ask},
		{"http://web.whatsapp.com/", edge.CoreWebView2PermissionKindCamera, ask},
		{"", edge.CoreWebView2PermissionKindCamera, ask},
		{"https://%", edge.CoreWebView2PermissionKindCamera, ask},
	} {
		if state := permission(asked.origin, asked.kind); state != asked.expected {
			t.Errorf("%q asks for %d: %d, not %d", asked.origin, asked.kind, state, asked.expected)
		}
	}
}
