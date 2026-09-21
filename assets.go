package main

import _ "embed"

// injectedScript runs on every document, before the page scripts. It is host
// injected rather than added as a script element, so the Content Security
// Policy of WhatsApp Web does not apply to it.
//
//go:embed web/injected.js
var injectedScript string

// The document libraries are the two heavy assets, around 1.6 MB together, so
// they are evaluated only when a document is actually opened.
//
//go:embed web/vendor/xlsx.full.min.js
var sheetLibrary string

//go:embed web/vendor/mammoth.browser.min.js
var wordLibrary string

func documentLibrary(name string) string {
	switch name {
	case "xlsx":
		// Also a UMD bundle, and WhatsApp Web's module loader globals win over
		// its global branch, so it fills module.exports and leaves the XLSX
		// global an empty object. Hiding those names sends it down the global
		// branch; the wrapper makes XLSX a local, so it is published by hand.
		return "(function(){var module,exports,define;\n" + sheetLibrary + "\nwindow.XLSX=XLSX;\n})();"
	case "mammoth":
		// A UMD bundle. WhatsApp Web defines module loader globals, which the
		// bundle finds and registers itself with instead of assigning
		// window.mammoth. Hiding those names sends it down the global branch.
		return "(function(){var module,exports,define;\n" + wordLibrary + "\n})();"
	}
	return ""
}
