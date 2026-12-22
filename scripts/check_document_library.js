// Checks that the on demand document libraries still publish their entry point
// on window when the page already defines module loader globals, which is how
// WhatsApp Web loads. Reads the wrapper straight out of assets.go, so a change
// there is what this catches. Also opens two Word documents that were made to
// harm the page, since anybody can send one.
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
	const sandbox = { setTimeout, clearTimeout, console, TextDecoder };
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

// A .docx is a zip of XML files. SheetJS can write one.
function wordDocument(files) {
	const relation = (type, target) => '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">' +
		`<Relationship Id="a" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/${type}" Target="${target}"/></Relationships>`;
	const word = 'xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"';
	const zip = XLSX.CFB.utils.cfb_new();
	const add = (name, text) => XLSX.CFB.utils.cfb_add(zip, name, Buffer.from(text));
	add('/[Content_Types].xml', '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>');
	add('/_rels/.rels', relation('officeDocument', 'word/document.xml'));
	add('/word/_rels/document.xml.rels', relation('styles', 'styles.xml'));
	add('/word/document.xml', `<w:document ${word}><w:body><w:p><w:r><w:t>Halo</w:t></w:r></w:p></w:body></w:document>`);
	add('/word/styles.xml', `<w:styles ${word}>${files.styles || ''}</w:styles>`);
	if (files.styleMap) add('/mammoth/style-map', files.styleMap);
	return XLSX.CFB.write(zip, { fileType: 'zip', type: 'buffer' });
}

async function convert(files) {
	const bytes = wordDocument(files);
	const buffer = vm.runInContext(`new ArrayBuffer(${bytes.length})`, words);
	vm.runInContext('(buffer, bytes) => new Uint8Array(buffer).set(bytes)', words)(buffer, bytes);
	return (await words.window.mammoth.convertToHtml({ arrayBuffer: buffer })).value;
}

(async function () {
	assert.strictEqual(await convert({}), '<p>Halo</p>');

	// Up to 1.12.1 this gave every object on the page a property of the sender's.
	await convert({ styles: '<w:style w:type="__proto__" w:styleId="polluted"/>' });
	assert.strictEqual(vm.runInContext('({}).polluted', words), undefined, 'a document changed Object.prototype');

	// Up to 1.12.2 every one of these made the page hang for twice as long, so
	// a version that does not know them never gets past this line.
	await convert({ styleMap: "p[style-name='" + '\\a'.repeat(60) });

	console.log('document libraries publish their entry point on window and stand crafted documents');
})();
