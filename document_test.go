package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/url"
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

// Somebody opens a Word document, clicks in it and closes it with Escape.
func TestDocument(t *testing.T) {
	happened := make(events, 16)
	document := wordDocument(t, `<w:p><w:r><w:t>Undangan</w:t></w:r></w:p>`)

	runWith(t, []string{"web.whatsapp.com"}, func(w http.ResponseWriter, r *http.Request) {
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

	const escape = 0x1B
	press(t, escape)
	happened.next(t, "the document is closed")
}
