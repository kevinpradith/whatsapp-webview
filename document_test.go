package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// wordDocument returns a Word document. All that has to be in the zip is this file.
func wordDocument(t *testing.T, paragraphs string) []byte {
	t.Helper()
	var document bytes.Buffer
	files := zip.NewWriter(&document)
	body, err := files.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(body, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`+
		paragraphs+`</w:body></w:document>`)
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	return document.Bytes()
}

// press clicks in the middle of the window, so that it gets the keyboard back from
// whatever opened in front of it, and presses the keys one after the other.
func press(t *testing.T, keys ...uintptr) {
	t.Helper()
	within(t, time.Minute, "the window in front", func() bool {
		click(t, leftButton, 0)
		time.Sleep(time.Second)
		front, _, _ := procGetForegroundWindow.Call()
		return front == find("webview")
	})
	const up = 2
	for _, key := range keys {
		procKeybdEvent.Call(key, 0, 0, 0)
		procKeybdEvent.Call(key, 0, up, 0)
		time.Sleep(200 * time.Millisecond)
	}
}

// Somebody opens a Word document, clicks in it and follows its links with the
// keyboard. WhatsApp Web's policy refuses other sites in a frame, as it does here.
// Escape closes the document.
func TestDocument(t *testing.T) {
	happened := make(events, 16)
	outside := anotherSite(t, happened)
	link := func(address string) string {
		return `<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText>HYPERLINK "` + address + `"</w:instrText></w:r>` +
			`<w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>` + address + `</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`
	}
	document := wordDocument(t, strings.Repeat(`<w:p><w:r><w:t>Undangan</w:t></w:r></w:p>`, 60)+
		link(outside+"/link")+link("https://chat.whatsapp.com/invite"))

	runWith(t, []string{"web.whatsapp.com", "chat.whatsapp.com"}, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/undangan.docx":
			_, _ = w.Write(document)
			return
		case "/happened":
			what, _ := url.QueryUnescape(r.URL.RawQuery)
			happened <- what
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if r.Host != "web.whatsapp.com" {
			// The script only runs in a window without the sandbox of the document.
			_, _ = io.WriteString(w, page+`<script>fetch('/happened?a page of WhatsApp opens in the app')</script>`)
			return
		}
		w.Header().Set("Content-Security-Policy", "frame-src 'self' blob: data:")
		_, _ = io.WriteString(w, page+`<body><script>(async () => {
			const frame = () => document.querySelector('iframe');
			const pause = () => new Promise((done) => setTimeout(done, 500));
			Object.assign(document.createElement('a'), { href: '/undangan.docx', download: 'undangan.docx' }).click();
			while (!frame()) await pause();
			await pause();
			await fetch('/happened?the document is open');
			while (frame()) await pause();
			await fetch('/happened?the document is closed');
		})();</script>`)
	})
	happened.next(t, "the document is open")

	const (
		tab    = 0x09
		enter  = 0x0D
		escape = 0x1B
	)
	press(t, tab, enter)
	happened.next(t, "/link in the browser")
	press(t, tab, tab, enter)
	happened.next(t, "a page of WhatsApp opens in the app")
	press(t, escape)
	happened.next(t, "the document is closed")
}
