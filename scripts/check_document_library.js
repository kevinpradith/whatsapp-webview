// Checks that the on demand document libraries still publish their entry point
// on window when the page already defines module loader globals, which is how
// WhatsApp Web loads. Reads the wrapper straight out of assets.go, so a change
// there is what this catches.
//
//   node scripts/check_document_library.js

'use strict';

const assert = require('assert');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const root = path.join(__dirname, '..');
const assets = fs.readFileSync(path.join(root, 'assets.go'), 'utf8');
const bundles = {
	sheetLibrary: 'web/vendor/xlsx.full.min.js',
	wordLibrary: 'web/vendor/mammoth.browser.min.js',
};

// Turns the Go expression of one `case` into the string it returns.
function librarySource(name) {
	const body = assets.split(`case "${name}":`)[1];
	assert.ok(body, `no case ${name} in assets.go`);
	const expression = body.split('return ')[1].split('\n')[0];
	return expression
		.split('+')
		.map((part) => part.trim())
		.map((part) => {
			if (bundles[part]) return fs.readFileSync(path.join(root, bundles[part]), 'utf8');
			assert.match(part, /^".*"$/, `unexpected term ${part}`);
			return JSON.parse(part);
		})
		.join('');
}

// A page that already has module, exports and define, like WhatsApp Web.
function evaluate(source) {
	const sandbox = { setTimeout, clearTimeout, console };
	sandbox.window = sandbox;
	sandbox.self = sandbox;
	sandbox.module = { exports: {} };
	sandbox.exports = sandbox.module.exports;
	sandbox.define = function () {};
	sandbox.define.amd = true;
	vm.createContext(sandbox);
	vm.runInContext(source, sandbox);
	return sandbox;
}

const sheets = evaluate(librarySource('xlsx'));
assert.strictEqual(typeof sheets.window.XLSX.read, 'function', 'window.XLSX.read missing');

const XLSX = sheets.window.XLSX;
const book = XLSX.utils.book_new();
XLSX.utils.book_append_sheet(book, XLSX.utils.aoa_to_sheet([['Nama', 'Hadir'], ['Kevin', 20]]), 'Absensi');
const file = XLSX.write(book, { type: 'array', bookType: 'xlsx' });

const reopened = XLSX.read(file, { type: 'array' });
// Joined, because the sandbox has its own Array realm.
assert.strictEqual(reopened.SheetNames.join(), 'Absensi');
const html = XLSX.utils.sheet_to_html(reopened.Sheets.Absensi);
assert.ok(html.includes('Kevin') && html.includes('20'), 'cells missing from the rendered sheet');

const words = evaluate(librarySource('mammoth'));
assert.strictEqual(typeof words.window.mammoth.convertToHtml, 'function', 'window.mammoth.convertToHtml missing');

console.log('document libraries publish their entry point on window');
