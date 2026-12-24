// Runs web/injected.js in a browser, on a page that stands in for WhatsApp Web,
// and reports to page_test.go. The stand-ins below only do what the script
// relies on. What WhatsApp Web itself does with it is not tested here.

const calls = { notify: [], unread: [], played: [], library: [], saved: [] };
let allowed = true;

// The functions the host binds.
window.waNotify = (...args) => { calls.notify.push(args); };
window.waSetUnread = (count) => { calls.unread.push(count); };
window.waNotificationsAllowed = () => Promise.resolve(allowed);
window.waLoadLibrary = (name) => {
	calls.library.push(name);
	document.head.append(element('script', { src: '/library/' + name }));
};

// What the script wraps.
HTMLMediaElement.prototype.play = function () { calls.played.push(this.src); return Promise.resolve(); };
const put = Cache.prototype.put;
const click = HTMLAnchorElement.prototype.click;
// A link that is not on the page is there to save a file.
HTMLAnchorElement.prototype.click = function () { if (this.isConnected) click.call(this); else calls.saved.push(this); };

function element(tag, properties = {}, ...children) {
	const made = Object.assign(document.createElement(tag), properties);
	made.append(...children);
	return made;
}

const wait = (milliseconds) => new Promise((resolve) => { setTimeout(resolve, milliseconds); });

async function until(what, find) {
	for (let left = 200; left > 0; left--) {
		const found = find();
		if (found) return found;
		await wait(25);
	}
	throw new Error('never came: ' + what);
}

function same(actual, expected, what = 'value') {
	const [a, b] = [JSON.stringify(actual), JSON.stringify(expected)];
	if (a !== b) throw new Error(`${what}: ${a}, not ${b}`);
}

const press = (key, more) => document.body.dispatchEvent(
	new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }));
const button = (text) => [...document.querySelectorAll('button')].find((one) => one.textContent === text);
const dialog = () => [...document.querySelectorAll('dialog')].at(-1) ?? null;
const label = () => dialog()?.getAttribute('aria-label') ?? null;

// Opens a document the way WhatsApp Web downloads one, and returns the frame it
// is shown in and what is in there.
async function open(name, bytes) {
	const href = URL.createObjectURL(new Blob([bytes]));
	element('a', { href, download: name }).click();
	const frame = await until('the frame', () => dialog()?.querySelector('iframe'));
	// As WhatsApp Web does it, once the file should be on the disk.
	URL.revokeObjectURL(href);
	return { frame, inside: new DOMParser().parseFromString(frame.srcdoc, 'text/html') };
}

async function openWorkbook(sheets) {
	const { utils, write } = window.XLSX;
	const book = utils.book_new();
	for (const [name, rows] of Object.entries(sheets)) utils.book_append_sheet(book, utils.aoa_to_sheet(rows), name);
	return open('absensi.xlsx', write(book, { type: 'array' }));
}

// A Word document is a zip with this file in it, and SheetJS writes those too.
async function openLetter(...paragraphs) {
	const { utils, write } = window.XLSX.CFB;
	const zip = utils.cfb_new();
	utils.cfb_add(zip, '/word/document.xml', new TextEncoder().encode(
		'<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>' +
		paragraphs.map((paragraph) => `<w:p>${paragraph}</w:p>`).join('') + '</w:body></w:document>'));
	return open('undangan.docx', write(zip, { fileType: 'zip', type: 'array' }));
}

const field = (kind) => `<w:r><w:fldChar w:fldCharType="${kind}"/></w:r>`;
const written = (text) => `<w:r><w:t>${text}</w:t></w:r>`;
const linkTo = (address) => field('begin') + `<w:r><w:instrText>HYPERLINK "${address}"</w:instrText></w:r>` +
	field('separate') + written(address) + field('end');

// The modules of WhatsApp Web that show the menu of a chat, and what a person
// picks there to read `chat` without a receipt.
function peekAt(chat) {
	const modules = {
		react: { jsx: (type, properties) => properties },
		'WDSMenuItem.react': {}, 'WDSIconIcVisibility.react': {},
		WAWebChatCollection: { ChatCollection: { get: () => chat } },
		WAWebMsgGetters: { countsTowardChatUnread: () => true },
	};
	window.require = (name) => modules[name];
	// The way WhatsApp Web defines its menu.
	const menu = { getChatContextMenuItems: () => ['Arsipkan'] };
	window.__d = (name, deps, factory) => { factory(menu); };
	window.__d('WAWebChatContextMenu', [], () => {});
	const [peek, ...rest] = menu.getChatContextMenuItems({ chatId: chat.id });
	same(rest, ['Arsipkan'], 'the entries of WhatsApp');
	peek.onPress();
}

const message = (body, more) => ({ type: 'chat', body, t: 1700000000, id: { fromMe: false }, ...more });
const chatOf = (...messages) => ({ id: 'ibu', name: 'Ibu', unreadCount: messages.length, msgs: { getModelsArray: () => messages } });

// A chat with one message, whose menu has the entries WhatsApp Web shows.
function chatWithMessage() {
	const replied = [];
	const bubble = element('div', { textContent: 'Halo' });
	bubble.dataset.id = 'message';
	const menu = element('button', { ariaLabel: 'Context menu' });
	const row = element('div', { role: 'row' }, bubble, menu);
	const main = element('div', { id: 'main' }, row);
	menu.onclick = () => {
		main.append(element('div', { role: 'menuitem', textContent: 'Balas', onclick: () => replied.push('Balas') }));
	};
	document.body.append(main);
	return { main, bubble, replied };
}

const tests = {
	'the browser does not call itself Edge'() {
		same(/Edg/.test(navigator.userAgent), false);
		same(/Chrome\/\d/.test(navigator.userAgent), true);
	},

	'a notification goes to the host and its click comes back'() {
		same(Notification.permission, 'granted');
		const clicked = [];
		const first = new Notification('Ibu', { body: 'Halo' });
		const second = new Notification('Ayah');
		first.onclick = () => clicked.push('first');
		second.onclick = () => clicked.push('second');
		second.addEventListener('click', () => clicked.push('second again'));
		same(calls.notify, [['Ibu', 'Halo'], ['Ayah', '']]);
		window.__waNotificationClick();
		same(clicked, ['second', 'second again'], 'clicked');
		second.close();
		window.__waNotificationClick();
		same(clicked.length, 2, 'clicks after it was closed');
	},

	async 'the unread count follows the title'() {
		document.title = '(3) WhatsApp';
		await until('3 unread', () => calls.unread.at(-1) === 3);
		document.title = '(12) WhatsApp';
		await until('12 unread', () => calls.unread.at(-1) === 12);
		document.title = 'WhatsApp';
		await until('none unread', () => calls.unread.at(-1) === 0);
	},

	async 'do not disturb silences the page, not a voice note'() {
		const ding = new Audio('https://web.whatsapp.com/ding.mp3');
		await ding.play();
		same(calls.played.length, 1, 'played while notifications are allowed');
		allowed = false;
		// The script asks the host every ten seconds.
		await wait(10500);
		await ding.play();
		same(calls.played.length, 1, 'played during do not disturb');
		const note = new Audio('blob:https://web.whatsapp.com/1');
		await note.play();
		same(calls.played.at(-1), 'blob:https://web.whatsapp.com/1');
	},

	async 'an empty file is not kept in the media cache'() {
		const cache = await caches.open('test');
		const address = (name) => `${location.origin}/lru-media-array-buffer-cache_${name}`;
		await cache.put(address('empty'), new Response(''));
		same((await cache.keys()).length, 0, 'kept');
		await cache.put(address('sound'), new Response('sound'));
		same(await (await cache.match(address('sound'))).text(), 'sound');
		// One that an earlier version of WhatsApp Web left there.
		await put.call(cache, address('old'), new Response(''));
		same(await cache.match(address('old')) === undefined, true, 'an empty entry is a miss');
		await wait(100);
		same((await cache.keys()).length, 1, 'kept');
		await cache.put(location.origin + '/other', new Response(''));
		same((await cache.keys()).length, 2, 'other entries are left alone');
	},

	async 'dragging a message to the right replies to it'() {
		const { main, bubble, replied } = chatWithMessage();
		const clicks = [];
		bubble.addEventListener('click', () => clicks.push('click'));
		const drag = (dx) => {
			const { left, top } = bubble.getBoundingClientRect();
			const send = (type, x) => bubble.dispatchEvent(new PointerEvent(type, { bubbles: true, button: 0, clientX: left + x, clientY: top + 2 }));
			send('pointerdown', 5);
			send('pointermove', 5 + dx / 2);
			send('pointermove', 5 + dx);
			send('pointerup', 5 + dx);
			// The browser makes a click of every press and release.
			bubble.click();
		};
		drag(30);
		await wait(400);
		same(replied, [], 'after 30 pixels');
		same(clicks.length, 1, 'clicks after 30 pixels');
		drag(80);
		await until('the reply', () => replied.length);
		same(replied, ['Balas']);
		same(clicks.length, 1, 'clicks after the reply');
		main.remove();
	},

	async 'a spreadsheet opens in a frame that runs nothing'() {
		window.waLoadLibrary('xlsx');
		await until('SheetJS', () => window.XLSX);
		const { frame, inside } = await openWorkbook({
			Absensi: [['<img src=x onerror=alert(1)>', 20]], Kedua: [['kedua']],
		});
		same(frame.sandbox.value, 'allow-popups allow-popups-to-escape-sandbox', 'sandbox');
		same(inside.querySelector('img'), null, 'an element from a cell');
		same(inside.querySelector('table').textContent.includes('20'), true, 'the number');
		const second = button('Kedua');
		second.focus();
		second.click();
		const sheet = dialog().querySelector('iframe');
		same(sheet.srcdoc.includes('kedua'), true, 'the second sheet');
		await new Promise((loaded) => { sheet.addEventListener('load', loaded); });
		same(document.activeElement === second, true, 'the focus stays where a sheet was picked');
		button('Unduh').click();
		const [{ download, href }] = calls.saved;
		same(download, 'absensi.xlsx', 'the name of the saved file');
		const { SheetNames } = window.XLSX.read(await (await fetch(href)).arrayBuffer());
		same(SheetNames, ['Absensi', 'Kedua'], 'what is in it');
		press('Escape');
		same(dialog(), null, 'after Escape');
		same(await fetch(href).then(() => 'there', () => 'gone'), 'gone', 'the copy, after Escape');
	},

	async 'a link in a document opens a window, or nothing'() {
		const addresses = ['https://elsewhere.example/', 'HTTP://elsewhere.example/', 'mailto:ibu@example.com', 'lain.docx', 'file:///C:/x', 'javascript:alert(1)'];
		const { inside } = await openLetter(
			...addresses.map(linkTo),
			`<w:hyperlink w:anchor="bab-2" w:tgtFrame="_blank">${written('ke bab 2')}</w:hyperlink>`,
			`<w:bookmarkStart w:id="0" w:name="bab-2"/>${written('bab 2')}`);
		same([...inside.querySelectorAll('p')].map((p) => p.textContent), [...addresses, 'ke bab 2', 'bab 2'], 'the text');
		same([...inside.querySelectorAll('a[href]')].map((link) => [link.getAttribute('href'), link.target]), [
			['https://elsewhere.example/', '_blank'], ['HTTP://elsewhere.example/', '_blank'],
			['mailto:ibu@example.com', '_blank'], ['about:srcdoc#bab-2', '_self'],
		], 'the links');
		same(!!inside.getElementById('bab-2'), true, 'the place in the document');
		press('Escape');
	},

	async 'a document has the keyboard, and still closes with Escape'() {
		const { frame, inside } = await openWorkbook({ Absensi: [['satu']] });
		await until('the focus in the document', () => document.activeElement === frame);
		same(inside.body.tabIndex, 0, 'the way back into it with Tab');
		button('×').focus();
		window.__waEscape();
		same(label(), 'absensi.xlsx', 'while the page has the focus');
		frame.focus();
		window.__waEscape();
		same(dialog(), null, 'while the document has the focus');
	},

	'other files are downloaded as before'() {
		const clicked = [];
		const link = element('a', { href: 'blob:x', download: 'foto.pdf' });
		link.addEventListener('click', (event) => { event.preventDefault(); clicked.push(link.download); });
		document.body.append(link);
		link.click();
		link.remove();
		same(clicked, ['foto.pdf']);
		same(dialog(), null, 'the overlay');
	},

	'a right click on a picture offers to copy it'() {
		const picture = element('img', { src: 'data:image/gif;base64,R0lGODlhAQABAAAAACw=' });
		document.body.append(picture);
		picture.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 5, clientY: 5 }));
		same(!!button('Salin gambar'), true, 'the entry');
		press('Escape');
		same(!!button('Salin gambar'), false, 'after Escape');
		picture.remove();
	},

	async 'a number is asked for in the international form'() {
		const asked = [];
		const opened = [];
		const modules = {
			WAWebContactlessChatUtils: { queryExistsAndGetChat: async (number) => { asked.push(number); return { wid: 1, chat: 'the chat' }; } },
			WAWebCmd: { Cmd: { openChatBottom: ({ chat }) => { opened.push(chat); } } },
		};
		window.require = (name) => modules[name];
		press('O', { ctrlKey: true, shiftKey: true });
		const field = dialog().querySelector('input');
		same(document.activeElement === field, true, 'the field has the focus');
		const enter = (text) => { field.value = text; button('Buka chat').click(); };
		enter('0812');
		same(asked, [], 'a number that is too short');
		enter('0812-3456 7890');
		await until('the chat', () => opened.length);
		same(asked, ['+6281234567890']);
		same(opened, ['the chat']);
		await until('the end of the dialog', () => !dialog());
		window.__waChatToNumber();
		window.__waChatToNumber();
		press('Escape');
		same(dialog(), null, 'after Escape, asked for twice');
	},

	async 'unread messages can be read without opening the chat'() {
		const chat = chatOf(message('lama', { id: { fromMe: true } }), message('satu'), message('rahasia', { isViewOnce: true }));
		peekAt({ ...chat, unreadCount: 2 });
		await until('the message', () => dialog()?.textContent.includes('satu'));
		same(dialog().textContent.includes('lama'), false, 'a message that was read');
		same(dialog().textContent.includes('rahasia'), false, 'a view once message');
		press('Escape');
		same(dialog(), null, 'after Escape');
	},

	async 'a dialog keeps the keyboard and gives it back'() {
		const behind = element('button', { textContent: 'di belakang' });
		document.body.append(behind);
		behind.focus();
		peekAt(chatOf(message('satu')));
		same(document.activeElement.textContent, 'Memuat pesan...', 'the focus');
		behind.focus();
		same(document.activeElement.textContent, 'Memuat pesan...', 'the focus, when something behind asks for it');
		dialog().click();
		same(dialog(), null, 'after a click beside the panel');
		same(document.activeElement === behind, true, 'the focus is back');
		behind.remove();
	},

	async 'Escape closes what was opened last, and WhatsApp does not hear it'() {
		const heard = [];
		const listen = (event) => { heard.push(event.key); };
		document.addEventListener('keydown', listen, true);
		peekAt(chatOf(message('satu')));
		await until('the message', () => dialog().textContent.includes('satu'));
		const picture = element('img', { src: 'data:image/gif;base64,R0lGODlhAQABAAAAACw=' });
		dialog().firstChild.append(picture);
		window.__waChatToNumber();
		same(label(), 'Chat ke nomor');
		press('Escape');
		same(label(), 'Intip Ibu', 'after one Escape');
		picture.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 5, clientY: 5 }));
		same(document.elementFromPoint(20, 20).textContent, 'Salin gambar', 'what one sees of the menu of the picture');
		press('Escape');
		same([!!button('Salin gambar'), label()], [false, 'Intip Ibu'], 'after two');
		press('Escape');
		same(dialog(), null, 'after three');
		same(heard, [], 'heard');
		press('Escape');
		same(heard, ['Escape'], 'heard when nothing is open');
		document.removeEventListener('keydown', listen, true);
	},
};

const report = [];
try {
	await new Promise((resolve, reject) => {
		document.head.append(element('script', { src: '/injected.js', onload: resolve, onerror: reject }));
	});
	for (const [name, run] of Object.entries(tests)) {
		try {
			await run();
			report.push({ name });
		} catch (error) {
			report.push({ name, error: String(error) });
		}
	}
} catch (error) {
	report.push({ name: 'the script loads', error: String(error) });
}
await fetch('/report', { method: 'POST', body: JSON.stringify(report) });
