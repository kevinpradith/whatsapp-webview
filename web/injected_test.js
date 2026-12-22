// Runs web/injected.js in a browser, on a page that stands in for WhatsApp Web,
// and reports to page_test.go. The stand-ins below only do what the script
// relies on. What WhatsApp Web itself does with it is not tested here.

const calls = { notify: [], unread: [], played: [], library: [] };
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
const dialog = () => document.querySelector('[role="dialog"]');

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
		const { utils, write } = window.XLSX;
		const book = utils.book_new();
		utils.book_append_sheet(book, utils.aoa_to_sheet([['<img src=x onerror=alert(1)>', 20]]), 'Absensi');
		utils.book_append_sheet(book, utils.aoa_to_sheet([['kedua']]), 'Kedua');
		const href = URL.createObjectURL(new Blob([write(book, { type: 'array' })]));
		element('a', { href, download: 'absensi.xlsx' }).click();
		const frame = await until('the frame', () => dialog()?.querySelector('iframe'));
		same(frame.getAttribute('sandbox'), '', 'sandbox');
		same(frame.srcdoc.includes('<img'), false, 'an element from a cell');
		same(frame.srcdoc.includes('>20<'), true, 'the number');
		button('Kedua').click();
		same(dialog().querySelector('iframe').srcdoc.includes('kedua'), true, 'the second sheet');
		press('Escape');
		same(dialog(), null, 'after Escape');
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
		press('Escape');
		same(dialog(), null, 'after Escape');
	},

	async 'unread messages can be read without opening the chat'() {
		const text = (body, more) => ({ type: 'chat', body, t: 1700000000, id: { fromMe: false }, ...more });
		const chat = {
			id: 'ibu', name: 'Ibu', unreadCount: 2,
			msgs: { getModelsArray: () => [text('lama', { id: { fromMe: true } }), text('satu'), text('rahasia', { isViewOnce: true })] },
		};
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
		const [peek, ...rest] = menu.getChatContextMenuItems({ chatId: 'ibu' });
		same(rest, ['Arsipkan'], 'the entries of WhatsApp');
		peek.onPress();
		await until('the message', () => dialog()?.textContent.includes('satu'));
		same(dialog().textContent.includes('lama'), false, 'a message that was read');
		same(dialog().textContent.includes('rahasia'), false, 'a view once message');
		press('Escape');
		same(dialog(), null, 'after Escape');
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
