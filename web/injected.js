// Host-injected additions to WhatsApp Web:
//
//   1. dragging or two-finger swiping a message sideways starts a reply
//   2. spreadsheets and Word documents open in an overlay instead of
//      downloading, rendered locally by SheetJS and mammoth
//   3. right clicking an image offers to copy it to the clipboard
//   4. the page keeps quiet while Windows is in do not disturb
//   5. notifications go to the host, and a click on one opens its chat
//   6. the unread count reaches the taskbar button and the tray icon
//   7. links to other sites open in the default browser
//   8. media cache entries WhatsApp Web stored empty are thrown away, which
//      fixes "Couldn't play sticker sound"
//   9. the attach menu can put a sound on the next sticker sent, or turn a
//      video into an animated sticker with its sound
//
// Almost everything here talks to the page through its own DOM, so WhatsApp
// Web redesigns can break it; sound stickers also call its internal modules.
// Every entry point fails silently and leaves the normal behaviour intact.
(function () {
	'use strict';

	var SHEET_EXT = /\.(xlsx|xlsm|xltx|xls|csv)$/i;
	var WORD_EXT = /\.docx$/i;
	var REPLY_LABEL = /^(reply|balas)$/i;
	// The hover control only mounts while the pointer is really over the
	// bubble. WhatsApp Web labels it, and stopped shipping a stable data-icon.
	var MENU_TRIGGER = '[aria-label*="Context menu"], [aria-label*="menu konteks"], [data-icon*="context"]';
	var SWIPE_DISTANCE = 60;
	var SWIPE_SLACK = 40;

	// ---------------------------------------------------------- user agent

	// WhatsApp Web treats the Edge token in the WebView2 user agent as a
	// browser of its own. Dropping it leaves the Chrome version the runtime
	// really is, which, unlike a hard coded one, never goes stale.
	var agent = navigator.userAgent.replace(/ Edg\/[\d.]+/, '');
	Object.defineProperty(navigator, 'userAgent', { get: function () { return agent; } });
	Object.defineProperty(navigator, 'appVersion', {
		get: function () { return agent.replace(/^Mozilla\//, ''); },
	});

	// -------------------------------------------------------- notifications

	// The host shows the notification through the tray icon. Only the latest
	// one can still be clicked, since each new balloon replaces the previous.
	var lastNotification = null;

	function fire(target, type) {
		var event = new Event(type);
		var handler = target['on' + type];
		if (typeof handler === 'function') {
			try { handler.call(target, event); } catch (err) { setTimeout(function () { throw err; }); }
		}
		target.dispatchEvent(event);
	}

	class HostNotification extends EventTarget {
		constructor(title, options) {
			super();
			options = options || {};
			this.title = String(title);
			this.body = options.body ? String(options.body) : '';
			this.tag = options.tag || '';
			this.icon = options.icon || '';
			this.data = options.data === undefined ? null : options.data;
			this.silent = !!options.silent;
			this.onclick = this.onclose = this.onerror = this.onshow = null;
			lastNotification = this;
			if (window.waNotify) window.waNotify(this.title, this.body);
			var self = this;
			setTimeout(function () { fire(self, 'show'); }, 0);
		}

		close() {
			if (lastNotification !== this) return;
			lastNotification = null;
			fire(this, 'close');
		}

		static requestPermission(callback) {
			if (typeof callback === 'function') callback('granted');
			return Promise.resolve('granted');
		}

		static get permission() { return 'granted'; }
	}

	window.Notification = HostNotification;

	window.__waNotificationClick = function () {
		var notification = lastNotification;
		if (notification) fire(notification, 'click');
	};

	// ---------------------------------------------------------- unread badge

	// WhatsApp Web prefixes the title with "(n)" while chats are unread.
	var unread = -1;

	function reportUnread() {
		var match = /^\((\d+)\)/.exec(document.title);
		var count = match ? parseInt(match[1], 10) : 0;
		if (count === unread || !window.waSetUnread) return;
		unread = count;
		window.waSetUnread(count);
	}

	// The title element is replaced as often as its text changes, so the
	// head is what gets observed. Only the title is looked at, which keeps
	// the style churn in the head cheap.
	function watchTitle() {
		new MutationObserver(reportUnread).observe(document.head || document.documentElement, {
			childList: true, subtree: true, characterData: true,
		});
		reportUnread();
	}

	if (document.readyState === 'loading') {
		document.addEventListener('DOMContentLoaded', watchTitle, { once: true });
	} else {
		watchTitle();
	}

	// -------------------------------------------------------- external links

	// Left alone, a link to another site opens a bare WebView2 popup, or
	// navigates the app away from WhatsApp. The host validates the URL again.
	function externalUrl(href) {
		var link;
		try { link = new URL(href, location.href); } catch (err) { return null; }
		if (link.protocol === 'mailto:') return link.href;
		if (link.protocol !== 'http:' && link.protocol !== 'https:') return null;
		// Group invites, wa.me and other WhatsApp links open inside the app.
		if (/(^|\.)whatsapp\.(com|net)$|^wa\.me$/i.test(link.hostname)) return null;
		return link.href;
	}

	function openLinkOutside(e) {
		if (e.type === 'auxclick' && e.button !== 1) return;
		var anchor = e.target.closest && e.target.closest('a[href]');
		if (!anchor || anchor.hasAttribute('download') || !window.waOpenExternal) return;
		var url = externalUrl(anchor.href);
		if (!url) return;
		e.preventDefault();
		e.stopPropagation();
		window.waOpenExternal(url);
	}

	document.addEventListener('click', openLinkOutside, true);
	document.addEventListener('auxclick', openLinkOutside, true);

	var windowOpen = window.open;
	window.open = function (url) {
		var outside = url && window.waOpenExternal ? externalUrl(String(url)) : null;
		if (outside) {
			window.waOpenExternal(outside);
			return null;
		}
		return windowOpen.apply(window, arguments);
	};

	// --------------------------------------------------------- quiet hours

	// WhatsApp Web rings through its own audio element, which Windows never
	// sees, so do not disturb does not silence it. The host is asked for the
	// system state and sound the page starts by itself is dropped while the
	// machine wants quiet. Anything the user clicks still plays.
	var quiet = false;

	function refreshQuiet() {
		if (!window.waNotificationsAllowed) return;
		window.waNotificationsAllowed().then(function (allowed) {
			quiet = !allowed;
		}, function () {});
	}

	refreshQuiet();
	setInterval(refreshQuiet, 10000);

	// Only the page's own sounds are held back: the notification ding and the
	// ringtone are static assets served over https. Anything from a chat,
	// sticker sounds, voice notes, videos, is decrypted into a blob: URL first,
	// and its play() can land after the click's activation has expired, so
	// muting by activation alone would silently swallow it.
	function pageSound(media) {
		var source = media.querySelector && media.querySelector('source[src]');
		var src = media.currentSrc || media.src || (source && source.src) || '';
		return /^https?:/i.test(src);
	}

	var mediaPlay = HTMLMediaElement.prototype.play;
	HTMLMediaElement.prototype.play = function () {
		var activation = navigator.userActivation;
		if (quiet && pageSound(this) && (!activation || !activation.isActive)) return Promise.resolve();
		return mediaPlay.apply(this, arguments);
	};

	// ---------------------------------------------------------- media cache

	// WhatsApp Web keeps decrypted media in a Cache Storage entry per file. For
	// sticker sounds it hands the same ArrayBuffer to the cache write and to a
	// worker that checks the clip, and the worker transfer detaches the buffer
	// before the deferred write copies it. The entry is stored empty, every
	// later load of that sticker fails its type check and WhatsApp shows
	// "Couldn't play sticker sound". Empty writes are dropped, and an empty
	// entry already on disk is deleted and reported as a miss, so the clip is
	// downloaded again.
	var MEDIA_CACHE = '/lru-media-array-buffer-cache_';

	function mediaCacheEntry(request) {
		var url = typeof request === 'string' ? request : request && request.url;
		return typeof url === 'string' && url.indexOf(MEDIA_CACHE) !== -1;
	}

	// Reads only the first chunk, so a real clip or video is not loaded twice.
	function emptyBody(response) {
		var body = response.clone().body;
		if (!body) return Promise.resolve(true);
		var reader = body.getReader();
		return reader.read().then(function (chunk) {
			reader.cancel().catch(function () {});
			return chunk.done;
		});
	}

	var cachePut = Cache.prototype.put;
	Cache.prototype.put = function (request, response) {
		var cache = this;
		var args = arguments;
		if (!mediaCacheEntry(request) || !response) return cachePut.apply(cache, args);
		return emptyBody(response).then(function (empty) {
			if (!empty) return cachePut.apply(cache, args);
		});
	};

	var cacheMatch = Cache.prototype.match;
	Cache.prototype.match = function (request) {
		var cache = this;
		var found = cacheMatch.apply(cache, arguments);
		if (!mediaCacheEntry(request)) return found;
		return found.then(function (response) {
			if (!response) return response;
			return emptyBody(response).then(function (empty) {
				if (!empty) return response;
				cache.delete(request).catch(function () {});
				return undefined;
			});
		});
	};

	function messageRow(node) {
		if (!node || !node.closest) return null;
		var row = node.closest('[role="row"]');
		if (!row || !row.closest('#main')) return null;
		return row;
	}

	function swipeTarget(row) {
		// The row itself carries the virtual list position in its transform,
		// so the bubble inside it is what moves.
		return row.querySelector('[data-id]') || row.firstElementChild || row;
	}

	// ---------------------------------------------------------------- reply

	function visible(el) {
		if (!el) return false;
		var rect = el.getBoundingClientRect();
		return rect.width > 0 && rect.height > 0;
	}

	function clickLikeAUser(el) {
		var opts = { bubbles: true, cancelable: true, view: window };
		el.dispatchEvent(new PointerEvent('pointerdown', opts));
		el.dispatchEvent(new MouseEvent('mousedown', opts));
		el.dispatchEvent(new PointerEvent('pointerup', opts));
		el.dispatchEvent(new MouseEvent('mouseup', opts));
		el.click();
	}

	function findReplyItem(seen) {
		var candidates = document.querySelectorAll(
			'[role="button"], [role="menuitem"], li, [aria-label]'
		);
		for (var i = 0; i < candidates.length; i++) {
			var el = candidates[i];
			if (seen.has(el) || !visible(el)) continue;
			var label = (el.getAttribute('aria-label') || el.textContent || '').trim();
			if (REPLY_LABEL.test(label)) return el;
		}
		return null;
	}

	// React tracks hover through the pointer and mouse pair on the deepest
	// element under the cursor, so a single mouseover on the row mounts
	// nothing. The bubble centre is used rather than the pointer position,
	// which by then sits wherever the swipe ended.
	function hoverBubble(row) {
		var rect = swipeTarget(row).getBoundingClientRect();
		var x = Math.round(rect.left + rect.width / 2);
		var y = Math.round(rect.top + rect.height / 2);
		var el = document.elementFromPoint(x, y);
		if (!el || !row.contains(el)) return;
		['pointerover', 'pointerenter', 'mouseover', 'mouseenter', 'mousemove'].forEach(function (type) {
			var Ctor = type.indexOf('pointer') === 0 ? PointerEvent : MouseEvent;
			el.dispatchEvent(new Ctor(type, {
				bubbles: type !== 'pointerenter' && type !== 'mouseenter',
				cancelable: true,
				view: window,
				clientX: x,
				clientY: y,
				relatedTarget: document.body,
			}));
		});
	}

	// The hover control is mounted by a React render, so it is not there the
	// moment the hover is dispatched. An album row never mounts one at all.
	function openRowMenu(row, opened) {
		hoverBubble(row);
		setTimeout(function () {
			var trigger = row.querySelector(MENU_TRIGGER);
			if (!trigger) return;
			clickLikeAUser(trigger);
			if (opened) opened();
		}, 120);
	}

	function replyTo(row) {
		var seen = new Set();
		document.querySelectorAll('[role="button"], [role="menuitem"], li, [aria-label]')
			.forEach(function (el) { seen.add(el); });

		openRowMenu(row, function () {
			var deadline = Date.now() + 1500;
			(function poll() {
				var item = findReplyItem(seen);
				if (item) {
					clickLikeAUser(item);
					return;
				}
				if (Date.now() < deadline) {
					setTimeout(poll, 40);
					return;
				}
				document.dispatchEvent(
					new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })
				);
			})();
		});
	}

	// ----------------------------------------------------------- image copy

	// WhatsApp Web swallows the right click on a message, so the WebView2 menu
	// with its copy entry never appears on a photo. This puts a small menu
	// there instead, with the WhatsApp menu still one click away.
	var imageMenu = null;

	function closeImageMenu() {
		if (!imageMenu) return;
		imageMenu.remove();
		imageMenu = null;
	}

	// The clipboard takes PNG only, so anything else is decoded and re-encoded.
	// The bytes are fetched rather than read off the element, which keeps a
	// cross origin image from tainting the canvas.
	function copyImage(src) {
		return fetch(src)
			.then(function (response) { return response.blob(); })
			.then(function (blob) {
				if (blob.type === 'image/png') return blob;
				return createImageBitmap(blob).then(function (bitmap) {
					var canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
					canvas.getContext('2d').drawImage(bitmap, 0, 0);
					return canvas.convertToBlob({ type: 'image/png' });
				});
			})
			.then(function (png) {
				return navigator.clipboard.write([
					new ClipboardItem({ 'image/png': png }),
				]);
			});
	}

	function menuEntry(label, onPick) {
		var item = style(document.createElement('button'), {
			display: 'block', width: '100%', textAlign: 'left', background: 'transparent',
			border: '0', color: '#e9edef', font: '14px system-ui, Segoe UI, sans-serif',
			padding: '9px 18px', cursor: 'pointer', whiteSpace: 'nowrap',
		});
		item.textContent = label;
		item.onmouseenter = function () { item.style.background = '#2a3942'; };
		item.onmouseleave = function () { item.style.background = 'transparent'; };
		item.onclick = function () { onPick(item); };
		return item;
	}

	var bypassContextMenu = false;

	// Ask the page for its own menu by replaying the right click it never saw.
	function replayRightClick(target, x, y) {
		bypassContextMenu = true;
		var base = { bubbles: true, cancelable: true, view: window, clientX: x, clientY: y, button: 2, buttons: 2 };
		target.dispatchEvent(new PointerEvent('pointerdown', base));
		target.dispatchEvent(new MouseEvent('mousedown', base));
		target.dispatchEvent(new MouseEvent('contextmenu', base));
		target.dispatchEvent(new PointerEvent('pointerup', base));
		target.dispatchEvent(new MouseEvent('mouseup', base));
		bypassContextMenu = false;
	}

	function showImageMenu(x, y, img, target) {
		closeImageMenu();
		imageMenu = style(document.createElement('div'), {
			position: 'fixed', left: x + 'px', top: y + 'px', zIndex: '2147483646',
			background: '#233138', borderRadius: '8px', padding: '6px 0',
			boxShadow: '0 4px 16px rgba(0, 0, 0, 0.5)',
		});

		imageMenu.appendChild(menuEntry('Salin gambar', function (item) {
			item.textContent = 'Menyalin...';
			copyImage(img.currentSrc || img.src).then(closeImageMenu, function () {
				item.textContent = 'Gagal menyalin';
				setTimeout(closeImageMenu, 1200);
			});
		}));

		var row = messageRow(img);
		if (row) {
			imageMenu.appendChild(menuEntry('Menu WhatsApp', function () {
				closeImageMenu();
				replayRightClick(target, x, y);
				// An album row has no hover control, a single message does, so
				// the two paths cover each other.
				setTimeout(function () { openRowMenu(row); }, 900);
			}));
		}

		document.body.appendChild(imageMenu);

		// Keep the menu inside the window when the click lands near an edge.
		var rect = imageMenu.getBoundingClientRect();
		if (rect.right > window.innerWidth) {
			imageMenu.style.left = Math.max(0, x - rect.width) + 'px';
		}
		if (rect.bottom > window.innerHeight) {
			imageMenu.style.top = Math.max(0, y - rect.height) + 'px';
		}
	}

	document.addEventListener('contextmenu', function (e) {
		if (bypassContextMenu) return;
		var img = e.target.closest && e.target.closest('img');
		if (!img || !img.src) return;
		e.preventDefault();
		e.stopPropagation();
		showImageMenu(e.clientX, e.clientY, img, e.target);
	}, true);

	document.addEventListener('pointerdown', function (e) {
		if (imageMenu && !imageMenu.contains(e.target)) closeImageMenu();
	}, true);

	window.addEventListener('blur', closeImageMenu);

	// ------------------------------------------------------------ gestures

	var drag = null;
	var suppressNextClick = false;

	function slide(target, dx) {
		target.style.transition = 'none';
		target.style.transform = 'translateX(' + Math.min(dx, 90) + 'px)';
	}

	function release(target) {
		target.style.transition = 'transform 140ms ease-out';
		target.style.transform = drag && drag.previousTransform ? drag.previousTransform : '';
	}

	document.addEventListener('pointerdown', function (e) {
		if (e.button !== 0 || e.pointerType === 'touch') {
			drag = null;
			return;
		}
		var row = messageRow(e.target);
		if (!row) return;
		var target = swipeTarget(row);
		drag = {
			x: e.clientX,
			y: e.clientY,
			row: row,
			target: target,
			previousTransform: target.style.transform,
			active: false,
		};
	}, true);

	document.addEventListener('pointermove', function (e) {
		if (!drag) return;
		var dx = e.clientX - drag.x;
		var dy = e.clientY - drag.y;
		if (Math.abs(dy) > SWIPE_SLACK || dx < -10) {
			release(drag.target);
			drag = null;
			return;
		}
		if (dx > 10) {
			drag.active = true;
			slide(drag.target, dx);
		}
	}, true);

	document.addEventListener('pointerup', function (e) {
		if (!drag) return;
		var dx = e.clientX - drag.x;
		var target = drag.target;
		var row = drag.row;
		var reached = drag.active && dx >= SWIPE_DISTANCE;
		release(target);
		drag = null;
		if (reached) {
			suppressNextClick = true;
			setTimeout(function () { suppressNextClick = false; }, 300);
			replyTo(row);
		}
	}, true);

	document.addEventListener('click', function (e) {
		if (!suppressNextClick) return;
		suppressNextClick = false;
		e.preventDefault();
		e.stopPropagation();
	}, true);

	// Precision touchpads report a horizontal two-finger swipe as wheel
	// events. The message list never scrolls sideways, so any horizontal
	// travel over a message is meant as a swipe, in either direction.
	var wheel = null;
	document.addEventListener('wheel', function (e) {
		var row = messageRow(e.target);
		if (!row || Math.abs(e.deltaX) <= Math.abs(e.deltaY)) return;
		if (!wheel || wheel.row !== row || Date.now() - wheel.at > 400) {
			wheel = { row: row, travel: 0, at: Date.now() };
		}
		wheel.travel += Math.abs(e.deltaX);
		wheel.at = Date.now();
		if (wheel.travel >= 120) {
			wheel = null;
			replyTo(row);
		}
	}, true);

	// ------------------------------------------------------- document view

	// A truthy global is not enough. A bundle that registered itself with the
	// page module loader instead of the window still leaves an empty object
	// behind, so the entry point itself is what gets polled.
	var LIB_READY = {
		xlsx: function () { return !!(window.XLSX && window.XLSX.read); },
		mammoth: function () { return !!(window.mammoth && window.mammoth.convertToHtml); },
	};
	var loading = {};

	function loadLibrary(name) {
		var ready = LIB_READY[name];
		if (ready()) return Promise.resolve();
		if (loading[name]) return loading[name];
		if (!window.waLoadLibrary) return Promise.reject(new Error('host bridge missing'));
		window.waLoadLibrary(name);
		loading[name] = new Promise(function (resolve, reject) {
			var deadline = Date.now() + 20000;
			(function poll() {
				if (ready()) return resolve();
				if (Date.now() > deadline) return reject(new Error(name + ' did not load'));
				setTimeout(poll, 50);
			})();
		});
		// A failed load must not poison the next attempt.
		loading[name]['catch'](function () { loading[name] = null; });
		return loading[name];
	}

	var overlay = null;

	function style(el, props) {
		Object.keys(props).forEach(function (key) { el.style[key] = props[key]; });
		return el;
	}

	// The document being shown, and the copy of it this script owns.
	var pending = null;

	function closeOverlay() {
		if (!overlay) return;
		overlay.remove();
		overlay = null;
		if (pending && pending.url) URL.revokeObjectURL(pending.url);
		pending = null;
	}

	// The click interception below swallows the normal download, so the
	// overlay carries its own. It calls the original click, otherwise the
	// anchor comes straight back through the override.
	function saveDocument() {
		if (!pending) return;
		var anchor = document.createElement('a');
		anchor.href = pending.url || pending.href;
		anchor.download = pending.name;
		anchorClick.call(anchor);
	}

	// A received document is untrusted input. It is rendered inside an empty
	// sandbox, so nothing it carries can run as script in the WhatsApp Web
	// origin, and no sanitiser has to be kept correct.
	function documentFrame(css, html) {
		var frame = style(document.createElement('iframe'), {
			width: '100%', flex: '1 1 auto', minHeight: '0', border: '0',
			borderRadius: '6px', background: '#ffffff',
		});
		frame.setAttribute('sandbox', '');
		frame.srcdoc = '<!doctype html><meta charset="utf-8"><style>' + css + '</style>' + html;
		return frame;
	}

	function showOverlay(name) {
		closeOverlay();
		overlay = style(document.createElement('div'), {
			position: 'fixed', inset: '0', zIndex: '2147483647',
			background: 'rgba(11, 20, 26, 0.96)', display: 'flex',
			flexDirection: 'column', font: '14px system-ui, Segoe UI, sans-serif',
			color: '#e9edef',
		});
		overlay.setAttribute('role', 'dialog');
		overlay.setAttribute('aria-modal', 'true');
		overlay.setAttribute('aria-label', name);

		var bar = style(document.createElement('div'), {
			display: 'flex', alignItems: 'center', gap: '12px',
			padding: '10px 16px', background: '#202c33', flex: '0 0 auto',
		});
		var title = style(document.createElement('div'), {
			flex: '1 1 auto', overflow: 'hidden', textOverflow: 'ellipsis',
			whiteSpace: 'nowrap', fontWeight: '500',
		});
		title.textContent = name;
		var close = style(document.createElement('button'), {
			background: 'transparent', border: '0', color: '#e9edef',
			fontSize: '22px', lineHeight: '1', cursor: 'pointer', padding: '2px 8px',
		});
		close.textContent = '×';
		close.setAttribute('aria-label', 'Tutup');
		close.onclick = closeOverlay;
		var save = style(document.createElement('button'), {
			background: '#00a884', border: '0', color: '#111b21', fontWeight: '500',
			borderRadius: '14px', padding: '6px 14px', cursor: 'pointer',
		});
		save.textContent = 'Unduh';
		save.setAttribute('aria-label', 'Unduh ' + name);
		save.onclick = saveDocument;
		bar.append(title, save, close);

		var body = style(document.createElement('div'), {
			flex: '1 1 auto', minHeight: '0', overflow: 'auto', padding: '24px',
			background: '#111b21', display: 'flex', flexDirection: 'column',
		});
		body.textContent = 'Membuka ' + name + '...';

		overlay.append(bar, body);
		overlay.onclick = function (e) { if (e.target === overlay) closeOverlay(); };
		document.body.appendChild(overlay);
		return body;
	}

	document.addEventListener('keydown', function (e) {
		if (e.key === 'Escape') closeImageMenu();
		if (e.key === 'Escape' && overlay) {
			e.stopPropagation();
			closeOverlay();
		}
	}, true);

	var FRAME_FONT = 'system-ui, "Segoe UI", sans-serif';
	var SHEET_CSS = 'body{margin:0;padding:12px;color:#111b21;background:#fff;font:13px ' + FRAME_FONT + '}' +
		'table{border-collapse:collapse}td,th{border:1px solid #d9dbdc;padding:3px 8px}';
	var WORD_CSS = 'body{margin:0 auto;max-width:820px;padding:48px 56px;color:#111b21;background:#fff;' +
		'font:16px/1.6 ' + FRAME_FONT + '}img{max-width:100%}table{border-collapse:collapse}' +
		'td,th{border:1px solid #d9dbdc;padding:4px 8px}';

	function renderSheets(body, buffer) {
		var book = window.XLSX.read(buffer, { type: 'array' });
		body.textContent = '';

		var tabs = style(document.createElement('div'), {
			display: 'flex', gap: '8px', flexWrap: 'wrap', marginBottom: '16px',
		});
		var sheet = null;

		function show(name) {
			var next = documentFrame(SHEET_CSS, window.XLSX.utils.sheet_to_html(book.Sheets[name]));
			if (sheet) sheet.replaceWith(next); else body.appendChild(next);
			sheet = next;
		}

		book.SheetNames.forEach(function (name, index) {
			var tab = style(document.createElement('button'), {
				background: index === 0 ? '#00a884' : '#202c33', color: '#e9edef',
				border: '0', borderRadius: '14px', padding: '6px 14px', cursor: 'pointer',
			});
			tab.textContent = name;
			tab.onclick = function () {
				tabs.querySelectorAll('button').forEach(function (b) {
					b.style.background = '#202c33';
				});
				tab.style.background = '#00a884';
				show(name);
			};
			tabs.appendChild(tab);
		});

		body.appendChild(tabs);
		if (book.SheetNames.length) show(book.SheetNames[0]);
	}

	function renderWord(body, buffer) {
		return window.mammoth.convertToHtml({ arrayBuffer: buffer }).then(function (result) {
			body.textContent = '';
			body.appendChild(documentFrame(WORD_CSS, result.value));
		});
	}

	function openDocument(href, name) {
		var body = showOverlay(name);
		var mine = { name: name, href: href, url: null };
		pending = mine;
		fetch(href)
			.then(function (response) { return response.blob(); })
			.then(function (blob) {
				// WhatsApp Web revokes its own object URL once it believes the
				// download is done, so the overlay saves a copy of its own.
				if (mine === pending) mine.url = URL.createObjectURL(blob);
				return blob.arrayBuffer();
			})
			.then(function (buffer) {
				if (WORD_EXT.test(name)) {
					return loadLibrary('mammoth').then(function () {
						return renderWord(body, buffer);
					});
				}
				return loadLibrary('xlsx').then(function () {
					renderSheets(body, buffer);
				});
			})
			.catch(function (err) {
				body.textContent = 'Tidak bisa menampilkan ' + name + ': ' + err.message;
			});
	}

	function handledName(name) {
		return SHEET_EXT.test(name) || WORD_EXT.test(name);
	}

	// WhatsApp Web downloads a document by building an anchor and clicking it
	// from script, so the prototype is the reliable interception point. A real
	// click on an anchor is caught by the listener below it.
	var anchorClick = HTMLAnchorElement.prototype.click;
	HTMLAnchorElement.prototype.click = function () {
		var name = this.getAttribute('download') || '';
		if (handledName(name) && this.href) {
			openDocument(this.href, name);
			return;
		}
		return anchorClick.apply(this, arguments);
	};

	document.addEventListener('click', function (e) {
		var anchor = e.target.closest && e.target.closest('a[download]');
		if (!anchor) return;
		var name = anchor.getAttribute('download') || '';
		if (!handledName(name) || !anchor.href) return;
		e.preventDefault();
		e.stopPropagation();
		openDocument(anchor.href, name);
	}, true);

	// -------------------------------------------------------- sound stickers

	// WhatsApp Web plays stickers that carry a sound but keeps making them
	// behind a server flag, and has no screen for it. The attach menu gets a
	// "Sticker bersuara" entry: the picked audio is encoded to Ogg Opus,
	// uploaded the way WhatsApp uploads any media, and held for the open chat.
	// The next sticker sent there, from the sticker maker or the sticker
	// panel, goes out with it. A video instead becomes the sticker itself in
	// one go: its frames an animated WebP, its audio track the sound. This
	// leans on WhatsApp Web internals reached through its module loader, so an
	// update can break it; it then reports the failure and sends nothing.
	var SOUND_RATE = 48000;
	var OPUS_PRE_SKIP = 312;
	var OPUS_FRAME = 960;
	// WhatsApp's own cap, sound_sticker_max_sound_duration_ms.
	var SOUND_MAX_SECONDS = 30;
	var SOUND_MIME = 'audio/ogg; codecs=opus';
	// Animated sticker limits from WhatsApp's sticker guidelines: 512 x 512,
	// at most 10 seconds and 500 KB.
	var STICKER_SIZE = 512;
	var VIDEO_MAX_SECONDS = 10;
	var VIDEO_FPS = 12;
	var STICKER_BUDGET = 490000;
	var NEW_STICKER = /^(new sticker|stiker baru)$/i;
	var ATTACH = /^(attach|lampirkan)$/i;

	var heldSound = null;
	var soundChip = null;

	function waModule(name) {
		var load = window.require;
		if (typeof load !== 'function') throw new Error('WhatsApp Web belum siap');
		var mod = load(name);
		if (!mod) throw new Error(name + ' tidak ditemukan');
		return mod;
	}

	var OGG_CRC = (function () {
		var table = new Uint32Array(256);
		for (var i = 0; i < 256; i++) {
			var r = i << 24;
			for (var j = 0; j < 8; j++) r = r & 0x80000000 ? (r << 1) ^ 0x04c11db7 : r << 1;
			table[i] = r >>> 0;
		}
		return table;
	})();

	function oggPage(packets, granule, serial, sequence, flags) {
		var lacing = [];
		var length = 0;
		packets.forEach(function (packet) {
			var n = packet.length;
			while (n >= 255) { lacing.push(255); n -= 255; }
			lacing.push(n);
			length += packet.length;
		});
		var page = new Uint8Array(27 + lacing.length + length);
		var view = new DataView(page.buffer);
		page.set([0x4f, 0x67, 0x67, 0x53], 0);
		page[5] = flags;
		view.setUint32(6, granule % 0x100000000, true);
		view.setUint32(10, Math.floor(granule / 0x100000000), true);
		view.setUint32(14, serial, true);
		view.setUint32(18, sequence, true);
		page[26] = lacing.length;
		page.set(lacing, 27);
		var at = 27 + lacing.length;
		packets.forEach(function (packet) { page.set(packet, at); at += packet.length; });
		var crc = 0;
		for (var i = 0; i < page.length; i++) crc = ((crc << 8) ^ OGG_CRC[((crc >>> 24) ^ page[i]) & 0xff]) >>> 0;
		view.setUint32(22, crc, true);
		return page;
	}

	function opusHeaders() {
		var text = new TextEncoder();
		var head = new Uint8Array(19);
		head.set(text.encode('OpusHead'), 0);
		head[8] = 1;
		head[9] = 1;
		new DataView(head.buffer).setUint16(10, OPUS_PRE_SKIP, true);
		new DataView(head.buffer).setUint32(12, SOUND_RATE, true);
		var vendor = text.encode('WhatsApp Desktop');
		var tags = new Uint8Array(16 + vendor.length);
		tags.set(text.encode('OpusTags'), 0);
		new DataView(tags.buffer).setUint32(8, vendor.length, true);
		tags.set(vendor, 12);
		return [head, tags];
	}

	// Whatever the runtime can decode comes back as mono 48 kHz Ogg Opus, cut
	// to the length WhatsApp accepts.
	function encodeSound(file, maxSeconds) {
		var limit = maxSeconds || SOUND_MAX_SECONDS;
		return file.arrayBuffer().then(function (data) {
			var context = new AudioContext();
			return context.decodeAudioData(data).finally(function () { context.close(); });
		}).then(function (decoded) {
			var seconds = Math.min(decoded.duration, limit);
			var offline = new OfflineAudioContext(1, Math.ceil(seconds * SOUND_RATE), SOUND_RATE);
			var source = offline.createBufferSource();
			source.buffer = decoded;
			source.connect(offline.destination);
			source.start();
			return offline.startRendering().then(function (rendered) {
				return { pcm: rendered.getChannelData(0), trimmed: decoded.duration > limit };
			});
		}).then(function (sound) {
			var packets = [];
			return new Promise(function (resolve, reject) {
				var encoder = new AudioEncoder({
					output: function (chunk) {
						var bytes = new Uint8Array(chunk.byteLength);
						chunk.copyTo(bytes);
						packets.push(bytes);
					},
					error: reject,
				});
				encoder.configure({ codec: 'opus', sampleRate: SOUND_RATE, numberOfChannels: 1, bitrate: 48000 });
				for (var at = 0; at < sound.pcm.length; at += SOUND_RATE) {
					var part = sound.pcm.subarray(at, Math.min(at + SOUND_RATE, sound.pcm.length));
					var frame = new AudioData({
						format: 'f32-planar', sampleRate: SOUND_RATE, numberOfFrames: part.length,
						numberOfChannels: 1, timestamp: Math.round(at / SOUND_RATE * 1e6), data: part,
					});
					encoder.encode(frame);
					frame.close();
				}
				encoder.flush().then(function () {
					encoder.close();
					resolve({ packets: packets, samples: sound.pcm.length, trimmed: sound.trimmed });
				}, reject);
			});
		}).then(function (encoded) {
			if (!encoded.packets.length) throw new Error('audionya kosong');
			var serial = (Math.random() * 0x100000000) >>> 0;
			var headers = opusHeaders();
			var pages = [oggPage([headers[0]], 0, serial, 0, 2), oggPage([headers[1]], 0, serial, 1, 0)];
			for (var i = 0, sequence = 2; i < encoded.packets.length; i += 50, sequence++) {
				var group = encoded.packets.slice(i, i + 50);
				var last = i + 50 >= encoded.packets.length;
				var granule = OPUS_PRE_SKIP + (last ? encoded.samples : (i + group.length) * OPUS_FRAME);
				pages.push(oggPage(group, granule, serial, sequence, last ? 4 : 0));
			}
			return {
				blob: new Blob(pages, { type: SOUND_MIME }),
				seconds: Math.max(1, Math.round(encoded.samples / SOUND_RATE)),
				trimmed: encoded.trimmed,
			};
		});
	}


	function mediaEvent(target, type) {
		return new Promise(function (resolve, reject) {
			target.addEventListener(type, resolve, { once: true });
			target.addEventListener('error', function () { reject(new Error('video tidak bisa dibaca')); }, { once: true });
		});
	}

	// Frames at a fixed rate, fitted inside the square with transparent bars
	// so nothing is cropped.
	function videoFrames(file) {
		var url = URL.createObjectURL(file);
		var video = document.createElement('video');
		video.muted = true;
		video.preload = 'auto';
		video.src = url;
		var frames = [];
		return mediaEvent(video, 'loadeddata').then(function () {
			var seconds = Math.min(video.duration || 0, VIDEO_MAX_SECONDS);
			if (!(seconds > 0) || !video.videoWidth) throw new Error('video tidak bisa dibaca');
			var count = Math.max(1, Math.floor(seconds * VIDEO_FPS));
			var scale = Math.min(STICKER_SIZE / video.videoWidth, STICKER_SIZE / video.videoHeight);
			var w = Math.round(video.videoWidth * scale);
			var h = Math.round(video.videoHeight * scale);
			function next() {
				if (frames.length >= count) {
					return { frames: frames, seconds: count / VIDEO_FPS, trimmed: video.duration > VIDEO_MAX_SECONDS };
				}
				video.currentTime = Math.min(frames.length / VIDEO_FPS, video.duration - 0.001);
				return mediaEvent(video, 'seeked').then(function () {
					var canvas = new OffscreenCanvas(STICKER_SIZE, STICKER_SIZE);
					canvas.getContext('2d').drawImage(video, (STICKER_SIZE - w) / 2, (STICKER_SIZE - h) / 2, w, h);
					frames.push(canvas);
					return next();
				});
			}
			return next();
		}).finally(function () {
			video.removeAttribute('src');
			video.load();
			URL.revokeObjectURL(url);
		});
	}

	function riffChunk(id, payload) {
		var out = new Uint8Array(8 + payload.length + (payload.length & 1));
		for (var i = 0; i < 4; i++) out[i] = id.charCodeAt(i);
		new DataView(out.buffer).setUint32(4, payload.length, true);
		out.set(payload, 8);
		return out;
	}

	function joinBytes(parts) {
		var out = new Uint8Array(parts.reduce(function (n, p) { return n + p.length; }, 0));
		var at = 0;
		parts.forEach(function (p) { out.set(p, at); at += p.length; });
		return out;
	}

	function uint24(target, at, value) {
		target[at] = value & 0xff;
		target[at + 1] = (value >> 8) & 0xff;
		target[at + 2] = (value >> 16) & 0xff;
	}

	// The image chunks of a still WebP from the canvas encoder: ALPH plus
	// VP8, or VP8L. They become one frame of the animation.
	function webpImageChunks(blob) {
		return blob.arrayBuffer().then(function (buffer) {
			var bytes = new Uint8Array(buffer);
			var view = new DataView(buffer);
			var parts = [];
			for (var at = 12; at + 8 <= bytes.length;) {
				var id = String.fromCharCode(bytes[at], bytes[at + 1], bytes[at + 2], bytes[at + 3]);
				var size = view.getUint32(at + 4, true);
				var end = at + 8 + size + (size & 1);
				if (id === 'ALPH' || id === 'VP8 ' || id === 'VP8L') parts.push(bytes.subarray(at, end));
				at = end;
			}
			if (!parts.length) throw new Error('encoder WebP tidak menghasilkan gambar');
			return parts;
		});
	}

	// Canvas can only write still WebP, so the animated container (VP8X, ANIM,
	// one ANMF per frame, each a full frame drawn without blending) is built
	// here. WhatsApp reads the frame count and first frame from it.
	function animatedWebp(frames) {
		var vp8x = new Uint8Array(10);
		vp8x[0] = 0x10 | 0x02;
		uint24(vp8x, 4, STICKER_SIZE - 1);
		uint24(vp8x, 7, STICKER_SIZE - 1);
		var body = [riffChunk('VP8X', vp8x), riffChunk('ANIM', new Uint8Array(6))];
		frames.forEach(function (frame) {
			var header = new Uint8Array(16);
			uint24(header, 6, STICKER_SIZE - 1);
			uint24(header, 9, STICKER_SIZE - 1);
			uint24(header, 12, frame.duration);
			header[15] = 0x02;
			body.push(riffChunk('ANMF', joinBytes([header].concat(frame.parts))));
		});
		var webp = joinBytes(body);
		var riff = new Uint8Array(12);
		riff.set([0x52, 0x49, 0x46, 0x46], 0);
		new DataView(riff.buffer).setUint32(4, webp.length + 4, true);
		riff.set([0x57, 0x45, 0x42, 0x50], 8);
		return new Blob([riff, webp], { type: 'image/webp' });
	}

	// Quality drops first, then every second, third... frame is kept, until
	// the file fits WhatsApp's 500 KB.
	function videoSticker(file) {
		var tries = [[1, 0.6], [1, 0.4], [2, 0.5], [2, 0.3], [3, 0.3], [4, 0.2], [6, 0.15]];
		return videoFrames(file).then(function (shot) {
			function attempt(n) {
				var step = tries[n][0];
				var picked = shot.frames.filter(function (_, i) { return i % step === 0; });
				return Promise.all(picked.map(function (canvas) {
					return canvas.convertToBlob({ type: 'image/webp', quality: tries[n][1] }).then(webpImageChunks);
				})).then(function (all) {
					var duration = Math.round(1000 / VIDEO_FPS * step);
					var blob = animatedWebp(all.map(function (parts) { return { parts: parts, duration: duration }; }));
					if (blob.size <= STICKER_BUDGET) return { blob: blob, seconds: shot.seconds, trimmed: shot.trimmed };
					if (n + 1 >= tries.length) throw new Error('video terlalu ramai untuk batas 500 KB, potong dulu');
					return attempt(n + 1);
				});
			}
			return attempt(0);
		});
	}

	function uploadMedia(blob, mimetype, mediaType, chat) {
		return blob.arrayBuffer().then(function (data) {
			return waModule('WAMediaCalculateFilehash').calculateFilehash(data);
		}).then(function (filehash) {
			var media = waModule('WAWebMediaStorage').getOrCreateMediaObject(filehash);
			return Promise.resolve(waModule('WAWebMediaOpaqueData').createFromData(blob, mimetype))
				.then(function (opaque) {
					media.consolidate({ mediaBlob: opaque });
					return waModule('WAWebMediaMmsV4Upload').uploadMedia({
						mimetype: mimetype, mediaObject: media, mediaType: mediaType,
						forwardedFromWeb: false, fileOrigin: null, isViewOnce: false,
						uploadOrigin: waModule('WAWebMediaGetUploadOriginForChat')(chat),
					});
				})
				.then(function (result) {
					var entry = result && result.mediaEntry;
					if (!entry) throw new Error('upload gagal');
					return { filehash: filehash, entry: entry };
				});
		});
	}

	// The result has the shape WhatsApp gives a received sticker's sound.
	function uploadSound(sound, chat) {
		return uploadMedia(sound.blob, SOUND_MIME, 'audio', chat).then(function (up) {
			var entry = up.entry;
			return {
				directPath: entry.directPath, deprecatedMms3Url: entry.deprecatedMms3Url,
				mediaKey: entry.mediaKey, mediaKeyTimestamp: entry.mediaKeyTimestamp,
				filehash: up.filehash, encFilehash: entry.encFilehash, size: sound.blob.size,
				mimetype: SOUND_MIME, duration: sound.seconds,
			};
		});
	}

	// Every sticker send, from the maker or the panel, ends in this method,
	// and the media type is only known once the preparation has finished.
	function hookStickerSend() {
		var Prep = waModule('WAWebMediaPrep');
		if (Prep.prototype.__waSoundHook) return;
		var sendToChat = Prep.prototype.sendToChat;
		Prep.prototype.sendToChat = function (args) {
			var held = heldSound;
			if (!held || !args || !args.chat || String(args.chat.id) !== held.chat) {
				return sendToChat.apply(this, arguments);
			}
			var prep = this;
			return prep.waitForPrep().then(function (media) {
				if (!media || media.type !== 'sticker' || heldSound !== held) return sendToChat.call(prep, args);
				releaseSound('Sticker bersuara terkirim.');
				return sendToChat.call(prep, Object.assign({}, args, {
					options: Object.assign({}, args.options, { stickerAudio: held.audio }),
				}));
			});
		};
		Prep.prototype.__waSoundHook = true;
	}

	function showSoundChip(text, withCancel) {
		if (!soundChip) {
			soundChip = style(document.createElement('div'), {
				position: 'fixed', left: '50%', bottom: '84px', transform: 'translateX(-50%)',
				zIndex: '2147483646', background: '#233138', color: '#e9edef',
				font: '14px system-ui, Segoe UI, sans-serif', borderRadius: '8px',
				padding: '10px 14px', boxShadow: '0 4px 16px rgba(0, 0, 0, 0.5)',
				display: 'flex', alignItems: 'center', gap: '12px', maxWidth: '80vw',
			});
			soundChip.setAttribute('role', 'status');
			document.body.appendChild(soundChip);
		}
		soundChip.textContent = '';
		var label = document.createElement('span');
		label.textContent = text;
		soundChip.appendChild(label);
		if (withCancel) {
			var cancel = style(document.createElement('button'), {
				background: 'transparent', border: '0', color: '#00a884',
				font: 'inherit', fontWeight: '500', cursor: 'pointer', padding: '0',
			});
			cancel.textContent = 'Batal';
			cancel.onclick = function () { releaseSound(null); };
			soundChip.appendChild(cancel);
		}
	}

	function hideSoundChip(after) {
		var chip = soundChip;
		setTimeout(function () {
			if (chip !== soundChip || !chip) return;
			chip.remove();
			soundChip = null;
		}, after || 0);
	}

	function releaseSound(message) {
		heldSound = null;
		if (message) {
			showSoundChip(message, false);
			hideSoundChip(2500);
		} else {
			hideSoundChip(0);
		}
	}

	function prepareSound(file, chat) {
		try {
			hookStickerSend();
		} catch (err) {
			releaseSound('Sticker bersuara gagal: ' + err.message);
			return;
		}
		heldSound = null;
		var chatId = String(chat.id);
		var name = chat.formattedTitle || chat.name || 'chat ini';
		showSoundChip('Menyiapkan suara...', false);
		encodeSound(file).then(function (sound) {
			return uploadSound(sound, chat).then(function (audio) {
				var check = waModule('WAWebSoundStickerUtils');
				if (!check.getSendableStickerAudio(audio, chat.id)) throw new Error('chat ini tidak mendukung sticker bersuara');
				heldSound = { chat: chatId, audio: audio };
				showSoundChip('Suara ' + sound.seconds + ' dtk' + (sound.trimmed ? ' (dipotong)' : '') +
					' siap. Sticker berikutnya ke ' + name + ' akan bersuara: buat lewat New sticker atau pilih dari panel sticker.', true);
			});
		}).catch(function (err) {
			releaseSound('Sticker bersuara gagal: ' + (err && err.message ? err.message : err));
		});
	}

	// A video is sent straight away: no sticker maker step to wait for. A video
	// without an audio track still goes out, as a silent animated sticker.
	function sendVideoSticker(file, chat) {
		releaseSound(null);
		var name = chat.formattedTitle || chat.name || 'chat ini';
		showSoundChip('Membuat sticker dari video...', false);
		var made = videoSticker(file);
		var sound = made.then(function (sticker) {
			return encodeSound(file, sticker.seconds).then(function (encoded) {
				return uploadSound(encoded, chat);
			}, function () { return null; });
		});
		Promise.all([made, sound]).then(function (done) {
			var sticker = done[0];
			var audio = done[1];
			if (audio && !waModule('WAWebSoundStickerUtils').getSendableStickerAudio(audio, chat.id)) audio = null;
			showSoundChip('Mengirim sticker ke ' + name + '...', false);
			return uploadMedia(sticker.blob, 'image/webp', 'sticker', chat).then(function (up) {
				return sticker.blob.arrayBuffer().then(function (data) {
					var meta = waModule('WAWebWebpParseWebp').parseWebp(data);
					var entry = up.entry;
					var model = new (waModule('WAWebStickerModel').StickerModel)({
						id: up.filehash, filehash: up.filehash, encFilehash: entry.encFilehash,
						directPath: entry.directPath, mediaKey: entry.mediaKey,
						mediaKeyTimestamp: entry.mediaKeyTimestamp, mimetype: 'image/webp',
						width: STICKER_SIZE, height: STICKER_SIZE, size: sticker.blob.size,
						stickerAudio: audio || undefined,
					});
					model.mediaData.set({
						isAnimated: true, firstFrameLength: meta.firstFrameLength,
						animationDuration: meta.animationDuration,
					});
					return waModule('WAWebSendStickerAction').sendStickerToChat(chat, model, {});
				});
			}).then(function () {
				releaseSound((audio ? 'Sticker video bersuara terkirim' : 'Sticker video terkirim tanpa suara (video tidak punya audio)') +
					(sticker.trimmed ? ', dipotong 10 dtk.' : '.'));
			});
		}).catch(function (err) {
			releaseSound('Sticker dari video gagal: ' + (err && err.message ? err.message : err));
		});
	}

	// The input stays in the document until a file is picked. A detached one
	// can be collected while the dialog is open, and its change never fires.
	var soundInput = null;

	function pickSound(chat) {
		if (soundInput) soundInput.remove();
		var input = soundInput = style(document.createElement('input'), { display: 'none' });
		input.type = 'file';
		input.accept = 'audio/*,video/*,.mp3,.m4a,.ogg,.opus,.wav,.aac,.flac,.mp4,.webm,.mov,.mkv';
		input.onchange = function () {
			var file = input.files && input.files[0];
			input.remove();
			if (soundInput === input) soundInput = null;
			if (!file) return;
			if (/^video\//.test(file.type) || /\.(mp4|webm|mov|mkv|m4v)$/i.test(file.name)) sendVideoSticker(file, chat);
			else prepareSound(file, chat);
		};
		document.body.appendChild(input);
		input.click();
	}

	// The attach menu is rendered on demand, so the entry is added each time
	// it opens, as a copy of WhatsApp's own "New sticker" item.
	function addSoundEntry(deadline) {
		var items = document.querySelectorAll('button[role="menuitem"]');
		var original = null;
		for (var i = 0; i < items.length; i++) {
			if (NEW_STICKER.test(items[i].getAttribute('aria-label') || '')) original = items[i];
		}
		if (!original) {
			if (Date.now() < deadline) setTimeout(function () { addSoundEntry(deadline); }, 50);
			return;
		}
		if (original.nextElementSibling && original.nextElementSibling.hasAttribute('data-wa-sound')) return;
		var entry = original.cloneNode(true);
		entry.setAttribute('data-wa-sound', '');
		entry.setAttribute('aria-label', 'Sticker bersuara');
		var walker = document.createTreeWalker(entry, NodeFilter.SHOW_TEXT);
		while (walker.nextNode()) {
			if (NEW_STICKER.test(walker.currentNode.nodeValue.trim())) walker.currentNode.nodeValue = 'Sticker bersuara';
		}
		entry.addEventListener('click', function (e) {
			e.preventDefault();
			e.stopPropagation();
			// The chat is taken now, while it is surely the open one. Escape is
			// not used to close the menu: WhatsApp Web closes the chat on it.
			var chat = null;
			try { chat = waModule('WAWebChatCollection').ChatCollection.getActive(); } catch (err) {}
			if (attachButton && attachButton.isConnected) attachButton.click();
			if (!chat) {
				releaseSound('Sticker bersuara gagal: buka chat dulu');
				return;
			}
			pickSound(chat);
		}, true);
		original.after(entry);
	}

	var attachButton = null;

	document.addEventListener('click', function (e) {
		var button = e.target.closest && e.target.closest('button[aria-label], div[role="button"][aria-label]');
		if (!button || !ATTACH.test(button.getAttribute('aria-label'))) return;
		attachButton = button;
		setTimeout(function () { addSoundEntry(Date.now() + 1500); }, 0);
	}, true);
})();
