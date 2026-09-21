// Host-injected additions to WhatsApp Web:
//
//   1. dragging or two-finger swiping a message sideways starts a reply
//   2. spreadsheets and Word documents open in an overlay instead of
//      downloading, rendered locally by SheetJS and mammoth
//   3. right clicking an image offers to copy it to the clipboard
//   4. the page keeps quiet while Windows is in do not disturb
//
// Everything here talks to the page through its own DOM, so WhatsApp Web
// redesigns can break it. Every entry point fails silently and leaves the
// normal behaviour intact.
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

	var mediaPlay = HTMLMediaElement.prototype.play;
	HTMLMediaElement.prototype.play = function () {
		var activation = navigator.userActivation;
		if (quiet && (!activation || !activation.isActive)) return Promise.resolve();
		return mediaPlay.apply(this, arguments);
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
})();
