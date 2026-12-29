// Puts the libraries that read documents into vendor/, out of the packages that
// package-lock.json names:
//
//   npm ci --ignore-scripts
//   npm run build

import { copyFileSync } from 'node:fs';
import { build } from 'esbuild';

copyFileSync('node_modules/xlsx/dist/xlsx.full.min.js', 'vendor/xlsx.full.min.js');

// Mammoth and JSZip publish a file for the browser too, but what they build on is
// in it as it was at the time, with flaws that have been fixed since.
await build({
	stdin: { contents: "window.mammoth = require('mammoth');", resolveDir: '.' },
	alias: { jszip: 'jszip/lib/index.js' },
	bundle: true,
	minify: true,
	outfile: 'vendor/mammoth.js',
	// JSZip would put a `setImmediate` for old browsers into the window, and asks
	// for the streams of Node.
	define: { setImmediate: 'setTimeout' },
	plugins: [{
		name: 'leave out',
		setup: ({ onLoad }) => onLoad({ filter: /setimmediate|readable-stream/ }, () => ({ contents: '' })),
	}],
});
