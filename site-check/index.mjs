// The checks every landing page site runs on its built pages, before they go live. They read the build
// folder as Cloudflare Pages serves it (/docs is docs.html) and never touch the network. What is
// particular to one site (its wording, pictures, languages) stays in that site's own tests.
import { createHash } from 'node:crypto';
import { existsSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join, relative, sep } from 'node:path';

const SETTINGS = ['origin', 'javascript', 'scripts', 'goatcounter', 'urls', 'llms', 'frame', 'chat'];
const FRAME = ['name', 'links', 'github', 'signIn', 'email', 'source', 'languages', 'sections'];
const TEXT = /(^|\/)(_redirects|[^/]+\.(html|css|js|mjs|json|webmanifest|svg|xml|txt|vtt|md))$/;
/** Names in SVG and sitemap files, not addresses anything loads. */
const NAMESPACES = [
	'http://www.w3.org/2000/svg',
	'http://www.w3.org/1999/xlink',
	'http://www.w3.org/1999/xhtml',
	'http://www.w3.org/1998/Math/MathML',
	'http://www.w3.org/XML/1998/namespace',
	'http://www.sitemaps.org/schemas/sitemap/0.9'
];
/** Text inside Svelte's and SvelteKit's bundle that names their sites. */
const BUNDLE_URLS = ['https://svelte.dev', 'https://kit.svelte.dev'];

/** Where GoatCounter serves its script. */
const COUNT_HOST = 'https://gc.zgo.at';

/** Attributes that hold an address. The `srcset` ones hold a list and are split first. */
const ADDRESS = new Set(['background', 'href', 'src', 'srcset', 'imagesrcset', 'poster', 'action', 'formaction', 'data', 'ping', 'xlink:href']);
/** Of `<link>`, the kinds that only name an address and load nothing. */
const LINK_NAMES = new Set(['canonical', 'alternate', 'author', 'license', 'me', 'next', 'prev', 'help', 'search']);

export function checkSite(dir, settings) {
	checkSettings(settings);
	const files = listFiles(dir);
	const site = readSite(dir, files, settings);
	const problems = [
		...site.html.flatMap((page) => page.unread.map((text) => `${page.file}: a tag this check cannot read: ${text}`)),
		...scriptProblems(site),
		...policyProblems(site),
		...addressProblems(site),
		...linkProblems(site),
		...previewProblems(site),
		...(settings.frame === undefined ? [] : frameProblems(site)),
		...site.html.flatMap((page) => chatProblems(page, site)),
		...crawlerProblems(site)
	];
	return { problems: [...new Set(problems)], pages: site.pages.map((page) => page.file) };
}

export function pruneSite(dir, settings) {
	checkSettings(settings);
	if (settings.javascript === 'sveltekit') throw new Error('prune would delete the JavaScript this site runs (javascript: "sveltekit")');
	// A project folder also has an index.html, and scripts nobody can build again.
	if (existsSync(join(dir, 'package.json'))) throw new Error(`${dir} holds a package.json, so it is not a build folder`);
	const keep = new Set(localScripts(settings));
	const deleted = listFiles(dir).filter((file) => isBundleFile(file) && !keep.has(file));
	for (const file of deleted) rmSync(join(dir, file));
	removeEmptyFolders(dir);
	return deleted;
}

export function countSite(dir, settings) {
	checkSettings(settings);
	if (settings.goatcounter === undefined) throw new Error('count needs "goatcounter", the site\'s GoatCounter code, in the settings');
	const tag = goatcounterTag(settings.goatcounter);
	const site = readSite(dir, listFiles(dir), settings);
	const pages = site.html.filter(carriesScripts);
	for (const { file, scripts } of pages) {
		if (scripts.some((script) => script.source === tag)) continue;
		const html = site.texts.get(file);
		const end = html.search(/<\/head>/i);
		if (end === -1) throw new Error(`${file} has no </head> to put the GoatCounter script before`);
		writeFileSync(join(dir, file), html.slice(0, end) + tag + html.slice(end));
	}
	return pages.map((page) => page.file);
}

/**
 * GoatCounter's page view script for one site. The version is pinned: the browser refuses a file that
 * does not match the hash. Both come from GoatCounter's own list (/help/countjs-versions, v5).
 */
function goatcounterTag(code) {
	return `<script data-goatcounter="https://${code}.goatcounter.com/count" async src="${COUNT_HOST}/count.v5.js" crossorigin="anonymous" integrity="sha384-atnOLvQb9t+jTSipvd75X2yginT4PjVbqDdlJAmxMm+wYElFmeR6EmLP5bYeoRVQ"></script>`;
}

// --- settings and files ---

function checkSettings(settings) {
	if (settings === null || typeof settings !== 'object') throw new Error('the settings file has no default export');
	const fail = (message) => {
		throw new Error(`settings: ${message}`);
	};
	for (const key of Object.keys(settings)) if (!SETTINGS.includes(key)) fail(`unknown "${key}" (known: ${SETTINGS.join(', ')})`);
	const { origin, javascript = 'none', scripts = [], goatcounter, urls = [], llms = true, frame, chat } = settings;
	if (typeof origin !== 'string' || !origin.startsWith('https://') || !URL.canParse(origin) || new URL(origin).origin !== origin) {
		fail('"origin" must be https with no path, such as https://example.com');
	}
	if (javascript !== 'none' && javascript !== 'sveltekit') fail('"javascript" must be "none" or "sveltekit"');
	if (goatcounter !== undefined && !(typeof goatcounter === 'string' && /^[a-z0-9][a-z0-9-]{1,49}$/.test(goatcounter))) {
		fail('"goatcounter" is the site\'s code alone, such as "example" for example.goatcounter.com');
	}
	if (typeof llms !== 'boolean') fail('"llms" must be true or false');
	if (!Array.isArray(scripts) || !Array.isArray(urls)) fail('"scripts" and "urls" must be lists');
	if (frame !== undefined) checkFrameSettings(frame, fail);
	if (chat !== undefined) checkChatSetting(chat, origin, fail);
	for (const script of scripts) {
		for (const key of Object.keys(script)) if (!['tag', 'inline', 'pages'].includes(key)) fail(`unknown "${key}" in a script`);
		if ((script.tag === undefined) === (script.inline === undefined)) fail('a script has either "tag" or "inline"');
		if (script.tag !== undefined && !(/<\/script>$/i.test(script.tag) && parse(script.tag).scripts[0]?.source === script.tag)) {
			fail(`not one whole <script> tag: ${script.tag}`);
		}
		if (script.inline !== undefined && !/^sha256-[A-Za-z0-9+/]{43}=$/.test(script.inline)) fail(`"inline" must be sha256-…, got ${script.inline}`);
		if (script.pages !== undefined && !(Array.isArray(script.pages) && script.pages.length > 0)) fail('a script\'s "pages" must name files');
	}
	for (const url of urls) {
		if (url instanceof RegExp) continue;
		if (typeof url !== 'string' || !/^https?:\/\//.test(url) || !URL.canParse(url)) fail(`"urls" takes whole addresses, got ${url}`);
	}
}

function checkFrameSettings(frame, fail) {
	if (frame === null || typeof frame !== 'object') fail('"frame" must be an object');
	for (const key of Object.keys(frame)) if (!FRAME.includes(key)) fail(`unknown "${key}" in "frame" (known: ${FRAME.join(', ')})`);
	const isText = (value) => typeof value === 'string' && value.trim() !== '';
	const isLinks = (links) => Array.isArray(links) && links.length > 0 && links.every((link) => isText(link?.href) && isText(link?.label));
	const { name, links, email, languages = {}, sections } = frame;
	if (!isText(name)) fail('"frame" needs "name", the product\'s name');
	if (!isLinks(links)) fail('"frame" needs "links", the header\'s page links in order, each with "href" and "label"');
	if (!isText(email) || !/^[^@\s:]+@[^@\s]+$/.test(email)) fail('"frame" needs "email", the contact address in the footer');
	for (const key of ['github', 'signIn', 'source']) {
		if (frame[key] !== undefined && !(isText(frame[key]) && URL.canParse(frame[key]))) fail(`"${key}" in "frame" must be a whole address`);
	}
	for (const [lang, own] of Object.entries(languages)) {
		if (!isText(own?.home) || !isLinks(own?.links)) fail(`"languages" in "frame" needs "home" and "links" for ${lang}`);
	}
	if (sections !== undefined && !(Array.isArray(sections) && sections.length > 0 && sections.every(isText))) fail('"sections" in "frame" must list ids');
}

function checkChatSetting(chat, origin, fail) {
	const url = typeof chat === 'string' && URL.canParse(chat) ? new URL(chat) : undefined;
	// The address as a browser writes it, so that no part of it is read another way later.
	if (url?.protocol !== 'https:' || url.username || url.password || url.search || url.hash || (url.href !== chat && url.href !== `${chat}/`)) {
		fail('"chat" must be the chat page\'s whole address with no query, such as https://ask.example.com/ask');
	}
	// On the site's own origin the chat's page could take off its frame's limits.
	if (url.origin === origin) fail('"chat" must be on another origin than the site');
}

function listFiles(dir) {
	if (!existsSync(join(dir, 'index.html'))) throw new Error(`no built site in ${dir} (index.html is missing): build it first`);
	return readdirSync(dir, { recursive: true, withFileTypes: true })
		.filter((entry) => !entry.isDirectory())
		.map((entry) => relative(dir, join(entry.parentPath, entry.name)).split(sep).join('/'))
		.sort();
}

function removeEmptyFolders(dir) {
	for (const entry of readdirSync(dir, { withFileTypes: true })) {
		if (!entry.isDirectory()) continue;
		const folder = join(dir, entry.name);
		removeEmptyFolders(folder);
		if (readdirSync(folder).length === 0) rmSync(folder, { recursive: true });
	}
}

function isBundleFile(file) {
	return /\.m?js$/.test(file) || /(^|\/)(__data|version)\.json$/.test(file);
}

/** The files `scripts` loads from the site itself, such as `search.js` for `<script src="/search.js">`. */
function localScripts({ origin, scripts = [] }) {
	return scripts
		.filter((script) => script.tag !== undefined)
		.map((script) => parse(script.tag).scripts[0].attrs.src)
		.filter((src) => src !== undefined && new URL(src, origin).origin === origin)
		.map((src) => new URL(src, origin).pathname.slice(1));
}

function readSite(dir, files, settings) {
	const texts = new Map(files.filter((file) => TEXT.test(file)).map((file) => [file, readFileSync(join(dir, file), 'utf8')]));
	const html = files
		.filter((file) => file.endsWith('.html'))
		.map((file) => {
			const doc = parse(texts.get(file));
			const noindex = doc.tags.some((tag) => tag.name === 'meta' && /^robots$/i.test(tag.attrs.name ?? '') && /noindex|none/i.test(tag.attrs.content ?? ''));
			return { file, url: settings.origin + pathOf(file), noindex, ...doc };
		});
	return {
		dir,
		files: new Set(files),
		texts,
		html,
		pages: html.filter((page) => page.file !== '404.html' && !page.noindex),
		redirects: readRedirects(texts.get('_redirects') ?? ''),
		...settings,
		scripts: [...(settings.scripts ?? []), ...(settings.goatcounter === undefined ? [] : [{ tag: goatcounterTag(settings.goatcounter) }])]
	};
}

/** Whether a page carries the scripts that are not for named pages only. */
function carriesScripts(page) {
	return !page.noindex || page.file === '404.html';
}

/** The path a built page is served at: index.html is /, docs.html is /docs, a/index.html is /a/. */
function pathOf(file) {
	return `/${file.replace(/(^|\/)index\.html$/, '$1').replace(/\.html$/, '')}`;
}

function readRedirects(text) {
	return text
		.split('\n')
		.map((line) => line.trim())
		.filter((line) => line && !line.startsWith('#'))
		.map((line) => {
			const [from, to] = line.split(/\s+/);
			return { from, to: to ?? '', matches: pathPattern(from) };
		});
}

/** A path in `_redirects` or `_headers`, with its `*` and `:name` parts. */
function pathPattern(path) {
	const parts = path.split(/(\*|:[A-Za-z]\w*)/).map((part) => (part === '*' ? '.*' : /^:[A-Za-z]/.test(part) ? '[^/]+' : escapeRegExp(part)));
	return new RegExp(`^${parts.join('')}$`);
}

// --- reading HTML ---

// What HTML and CSS call whitespace; JavaScript's \s holds more, such as the no-break space.
const WS = '\\t\\n\\f\\r ';
const START = new RegExp(`(<!--(?:-?>|[^]*?--!?>)|<!doctype[^>]*>|</>)|<(/?)([a-z][^${WS}/>]*)|<[!?/]`, 'gi');
const ATTRIBUTE = new RegExp(`[${WS}/]*(?:(>)|([^${WS}"'<>/=]+)(?:[${WS}]*=[${WS}]*(?:"([^"]*)"|'([^']*)'|([^${WS}"'<>]+)))?)`, 'y');
/** Elements that hold text, not tags, up to their own end tag. */
const TEXT_ELEMENTS = ['script', 'style', 'title', 'textarea', 'iframe', 'noscript'];
/** Old elements whose content a browser reads in ways this check does not. */
const UNREAD_ELEMENTS = ['xmp', 'noembed', 'noframes', 'plaintext'];

/**
 * The tags of a built page with their attributes decoded, and its scripts. Comments, quotes and text
 * elements end where the HTML standard ends them. Markup it cannot read for certain, or that a browser
 * reads differently inside an <svg>, goes in `unread`, so nothing is skipped in silence.
 */
function parse(html) {
	const tags = [];
	const scripts = [];
	const unread = [];
	const giveUp = (index) => unread.push(html.slice(index, index + 80));
	const start = new RegExp(START);
	for (let match; (match = start.exec(html)); ) {
		const [, noTag, slash, word] = match;
		if (noTag) continue; // a whole comment, the doctype or a stray </>
		if (!word) {
			giveUp(match.index); // any other <!…>, <?…> or </…>, or a comment with no end
			continue;
		}
		const name = word.toLowerCase();
		const read = readAttributes(html, start.lastIndex);
		if (!read) {
			giveUp(match.index);
			continue;
		}
		start.lastIndex = read.end;
		if (slash) continue;
		const tag = { name, attrs: read.attrs, source: html.slice(match.index, read.end), body: '' };
		tags.push(tag);
		if (UNREAD_ELEMENTS.includes(name)) giveUp(match.index);
		if (!TEXT_ELEMENTS.includes(name)) continue;

		const close = new RegExp(`</${name}(?=[${WS}/>])[${WS}]*(>?)`, 'gi');
		close.lastIndex = read.end;
		const end = close.exec(html);
		if (!end?.[1]) {
			giveUp(match.index);
			continue;
		}
		tag.body = html.slice(read.end, end.index);
		tag.source = html.slice(match.index, close.lastIndex);
		start.lastIndex = close.lastIndex;
		if (name === 'script') {
			scripts.push(tag);
			// After "<!--" and "<script" a browser no longer ends a script at the next end tag.
			if (/<!--/.test(tag.body) && /<script/i.test(tag.body)) giveUp(match.index);
		} else if (name === 'noscript') {
			// Text with JavaScript on, tags with it off.
			const inner = parse(tag.body);
			tags.push(...inner.tags);
			scripts.push(...inner.scripts);
			unread.push(...inner.unread);
		} else if (name === 'iframe' ? tag.body.trim() : MARKUP.test(tag.body)) {
			giveUp(match.index);
		}
	}
	return { tags, scripts, unread };
}

const MARKUP = /<[a-z!?/]/i;

/** The attributes from `at` to the end of the tag, or null when a browser may read them another way. */
function readAttributes(html, at) {
	const attrs = Object.create(null);
	ATTRIBUTE.lastIndex = at;
	for (let match; (match = ATTRIBUTE.exec(html)); ) {
		const [, end, name, double, single, bare] = match;
		if (end) return { attrs, end: ATTRIBUTE.lastIndex };
		// A browser keeps the first of two attributes with one name.
		attrs[name.toLowerCase()] ??= decode(double ?? single ?? bare ?? '');
	}
	return null;
}

const ENTITIES = new Map(Object.entries({ amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", colon: ':', sol: '/', bsol: '\\', period: '.', Tab: '\t', NewLine: '\n' }));

function decode(text) {
	return text.replace(/&(?:#x([0-9a-f]+)|#(\d+)|(\w+));?/gi, (whole, hex, decimal, name) => {
		const code = hex ? parseInt(hex, 16) : decimal ? Number(decimal) : undefined;
		if (code !== undefined) return code <= 0x10ffff ? String.fromCodePoint(code) : '\ufffd';
		return ENTITIES.get(name) ?? whole;
	});
}

/** Every address in a page's attributes, with whether the browser loads it or only links to it. */
function addressesOf(page) {
	return page.tags.flatMap((tag) =>
		Object.entries(tag.attrs)
			.filter(([name]) => ADDRESS.has(name))
			.flatMap(([name, value]) => {
				const values = name.endsWith('srcset') ? value.split(/,\s+|\s+[\d.]+[wx]\s*,?\s*/).filter(Boolean) : [value];
				return values.map((address) => ({ tag, name, value: address, loads: loads(tag, name) }));
			})
	);
}

function loads(tag, attribute) {
	if (tag.name === 'link') return !(tag.attrs.rel ?? '').toLowerCase().split(/\s+/).every((rel) => LINK_NAMES.has(rel));
	if (tag.name === 'a' || tag.name === 'area' || tag.name === 'base') return false;
	return attribute !== 'action' && attribute !== 'formaction';
}

// --- 1. scripts ---

function scriptProblems(site) {
	const { html, texts, javascript = 'none', scripts, goatcounter } = site;
	const problems = [];
	const everyPage = html.filter(carriesScripts).map((page) => page.file);
	for (const page of html) {
		const expected = scripts.filter((script) => (script.pages ?? everyPage).includes(page.file));
		const found = page.scripts.map((script) => expected.find((want) => isScript(script, want)));
		page.scripts.forEach((script, i) => {
			if (found[i] || (javascript === 'sveltekit' && isSvelteKitStart(script))) return;
			problems.push(`${page.file}: a script that is not in "scripts": ${describe(script)}`);
		});
		for (const want of expected) {
			const count = found.filter((script) => script === want).length;
			const hint = count === 0 && goatcounter !== undefined && want.tag === goatcounterTag(goatcounter) ? ' (run "site-check count" after the build)' : '';
			if (count !== 1) problems.push(`${page.file}: has ${want.tag ?? want.inline} ${count} times, not once${hint}`);
		}
		// GoatCounter counts a page when it loads, and SvelteKit's own links change the page without loading one.
		if (goatcounter !== undefined && page.scripts.some(isSvelteKitStart)) {
			const reload = page.tags.find((tag) => tag.name === 'body')?.attrs['data-sveltekit-reload'];
			if (reload === undefined || reload === 'off' || reload === 'false') problems.push(`${page.file}: <body> needs data-sveltekit-reload, or GoatCounter misses the pages opened from this one`);
		}
		for (const tag of page.tags) {
			for (const name of Object.keys(tag.attrs)) {
				// Svelte writes onload and onerror="this.__e=event" on images and videos it will start in the browser.
				const svelte = javascript === 'sveltekit' && tag.attrs[name] === 'this.__e=event';
				if (/^on[a-z]+$/.test(name) && !svelte) problems.push(`${page.file}: a script in <${tag.name} ${name}>`);
			}
			if (setsAddress(tag)) problems.push(`${page.file}: <${tag.name}> changes an address or a script while the page is open`);
			if (tag.attrs.srcdoc !== undefined) problems.push(`${page.file}: <${tag.name} srcdoc>, a page this check cannot read`);
		}
		if (javascript === 'none' && page.tags.some((tag) => tag.name === 'link' && /modulepreload/i.test(tag.attrs.rel ?? ''))) {
			problems.push(`${page.file}: preloads JavaScript (<link rel="modulepreload">)`);
		}
	}
	for (const { tag, inline, pages = [] } of scripts) {
		for (const file of pages) if (!html.some((page) => page.file === file)) problems.push(`"scripts" names ${file} for ${tag ?? inline}, which is not built`);
	}
	const own = localScripts(site);
	for (const file of [...site.files].filter(isBundleFile)) {
		if (own.includes(file) || (javascript === 'sveltekit' && file.startsWith('_app/'))) continue;
		problems.push(`${file}: JavaScript or build data that no page should load${javascript === 'none' ? ' (run "site-check prune" after the build)' : ''}`);
	}
	for (const [file, text] of texts) {
		if (file.endsWith('.svg')) problems.push(...svgProblems(file, text, site));
		else if (/\.(xml|txt|css|webmanifest)$/.test(file) && /<script/i.test(text)) problems.push(`${file}: holds a <script>`);
	}
	return problems;
}

/** A content security policy that stops GoatCounter's script or its count: the browser does so without a word on the page. */
function policyProblems({ html, files, dir, goatcounter }) {
	if (goatcounter === undefined) return [];
	const policies = html.filter(carriesScripts).flatMap((page) =>
		metaPolicies(page).map((policy) => ({ file: page.file, policy }))
	);
	let path;
	const headers = files.has('_headers') ? readFileSync(join(dir, '_headers'), 'utf8') : '';
	for (const line of headers.split('\n')) {
		if (/^\S/.test(line)) path = line.trim();
		const [, policy] = line.match(/^\s+content-security-policy:(.*)/i) ?? [];
		if (policy && path === '/*') policies.push({ file: '_headers', policy });
	}
	const needs = [
		[['script-src-elem', 'script-src', 'default-src'], COUNT_HOST, '/count.v5.js'],
		[['connect-src', 'default-src'], `https://${goatcounter}.goatcounter.com`, '/count']
	];
	return policies.flatMap(({ file, policy }) => {
		const directives = policy.split(';').map((directive) => directive.trim().split(/\s+/));
		return needs.flatMap(([names, host, path]) => {
			const [name, ...sources] = names.map((want) => directives.find(([name]) => name.toLowerCase() === want)).find(Boolean) ?? [];
			if (!name || sources.some((source) => source === '*' || source === 'https:' || isUnder(host + path, source))) return [];
			return [`${file}: the content security policy stops GoatCounter: ${names.at(-2)} must allow ${host}`];
		});
	});
}

/** The content security policies a page carries itself, as SvelteKit's `kit.csp` writes them. */
function metaPolicies({ tags }) {
	return tags.filter((tag) => tag.name === 'meta' && /^content-security-policy$/i.test(tag.attrs['http-equiv'] ?? '')).map((tag) => tag.attrs.content ?? '');
}

/** An SVG animation that writes a link, which could be a script. */
function setsAddress({ name, attrs }) {
	return /^(.*:)?(set|animate\w*)$/.test(name) && /(^|:)href$|^on/i.test((attrs.attributename ?? '').trim());
}

/** A picture file runs scripts too when it is opened on its own. */
function svgProblems(file, text, { origin }) {
	// XML's CDATA is text: keep it, without what would look like tags. The <?xml …?> line is no tag.
	const plain = text.replace(/<!--[^]*?-->|<!\[CDATA\[([^]*?)\]\]>/g, (whole, data) => data?.replaceAll('<', ' ') ?? whole);
	const { tags, unread } = parse(plain.replace(/^\s*<\?xml\s[^>]*>/, ''));
	const problems = unread.map((part) => `${file}: a tag this check cannot read: ${part}`);
	for (const tag of tags) {
		if (/^(.*:)?script$/.test(tag.name)) problems.push(`${file}: holds a <script>`);
		if (setsAddress(tag)) problems.push(`${file}: <${tag.name}> changes an address or a script while the picture is open`);
		for (const name of Object.keys(tag.attrs)) if (/^on[a-z]+$/.test(name)) problems.push(`${file}: a script in <${tag.name} ${name}>`);
	}
	for (const { tag, name, value } of addressesOf({ tags })) {
		if (resolveUrl(value, `${origin}/${file}`)?.protocol === 'javascript:') problems.push(`${file}: a script in <${tag.name} ${name}>`);
	}
	return problems;
}

function isScript(script, want) {
	if (want.tag !== undefined) return script.source === want.tag;
	return Object.keys(script.attrs).length === 0 && hashOf(script.body) === want.inline;
}

/** SvelteKit's inline start script: its global, then imports of its own two entry files. */
function isSvelteKitStart({ attrs, body }) {
	const imports = [...body.matchAll(/\bimport\s*\(\s*([^)]*)\)/g)].map((match) => match[1].trim());
	return (
		Object.keys(attrs).every((name) => name === 'nonce') &&
		/^\s*\{\s*__sveltekit_\w+ = \{/.test(body) &&
		!MARKUP.test(body) &&
		imports.length > 0 &&
		imports.every((path) => /^"[./]*\/_app\/immutable\/entry\/[\w.-]+\.js"$/.test(path))
	);
}

function hashOf(text) {
	return `sha256-${createHash('sha256').update(text).digest('base64')}`;
}

function describe(script) {
	return script.attrs.src === undefined ? `inline ${hashOf(script.body)}` : script.source;
}

// --- 2. addresses ---

function addressProblems(site) {
	const { html, texts, origin, urls = [], scripts, goatcounter, chat } = site;
	const problems = [];
	const allowed = (url, extra = []) => {
		// Read as a browser does, so https://a.com/x/../../y and https://a.com\@evil.com count as where they go.
		const href = URL.canParse(url) ? new URL(url).href : url;
		return [origin, ...urls, ...(chat === undefined ? [] : [chat]), ...extra].some((entry) => isUnder(href, entry));
	};
	const listed = scripts.filter((script) => script.tag !== undefined).map((script) => script.tag);
	const checked = new Map(html.map((page) => [page.file, new Set(addressesOf(page).map((address) => address.value))]));

	for (const page of html) {
		const chatFrame = chat === undefined ? undefined : readChat(page)?.frame;
		for (const { tag, name, value, loads } of addressesOf(page)) {
			if (tag.name === 'script') continue; // scriptProblems allows only the listed ones
			const url = resolveUrl(value, page.url);
			const where = `${page.file}: <${tag.name} ${name}="${value}">`;
			if (!url) problems.push(`${where} is not an address`);
			else if (url.protocol === 'data:' && loads && tag.name !== 'iframe' && tag.name !== 'object' && tag.name !== 'embed') continue;
			else if (url.protocol === 'mailto:' || url.protocol === 'tel:') continue;
			else if (tag === chatFrame && name === 'src' && isUnder(url.href, chat)) continue; // chatProblems checks its limits
			else if (loads && url.origin !== origin) problems.push(`${where} loads from another site`);
			else if (!allowed(url.href)) problems.push(`${where} is not in "urls"`);
		}
		for (const tag of page.tags) {
			if (tag.name === 'meta' && /^refresh$/i.test(tag.attrs['http-equiv'] ?? '')) problems.push(`${page.file}: <meta http-equiv="refresh"> sends the visitor on; use _redirects`);
			const styles = Object.entries(tag.attrs).filter(([name]) => STYLE_ATTRIBUTE.test(name)).map(([, value]) => value);
			if (tag.name === 'style') styles.push(tag.body);
			for (const css of styles) problems.push(...cssProblems(page.file, readCss(css), page.url, site));
		}
	}

	for (const [file, text] of texts) {
		const css = file.endsWith('.css') ? readCss(text) : undefined;
		if (css) problems.push(...cssProblems(file, css, `${origin}/${file}`, site));
		// Anywhere else an address is only text, but text a visitor or an agent may follow.
		const counter = goatcounter === undefined ? [] : [COUNT_HOST, `https://${goatcounter}.goatcounter.com`]; // named in a page's policy
		const extra = [...NAMESPACES, ...counter, ...(/^_app\/.*\.js$/.test(file) ? BUNDLE_URLS : [])];
		const plain = css ? css.text : listed.reduce((rest, tag) => rest.replaceAll(tag, ''), text);
		for (const url of urlsIn(file.endsWith('.html') ? decode(plain) : plain)) {
			if (!checked.get(file)?.has(url) && !css?.addresses.includes(url) && !allowed(url, extra)) problems.push(`${file}: ${url} is not in "urls"`);
		}
	}
	return problems;
}

function cssProblems(file, { addresses, unread }, base, site) {
	const problems = unread.map((part) => `${file}: a style this check cannot read: ${part}`);
	for (const value of addresses) {
		if (value === '' || value.startsWith('#')) continue;
		const url = resolveUrl(value, base);
		if (url?.protocol === 'data:') continue;
		if (url?.origin !== site.origin) problems.push(`${file}: the style loads ${value} from another site`);
		else problems.push(...deadLink(url, site, `${file}: the style's ${value}`));
	}
	return problems;
}

/** `style`, and the SVG attributes that take a url(). */
const STYLE_ATTRIBUTE = /^(style|fill|stroke|filter|mask|clip-path|cursor|marker(-\w+)?)$/;
const CSS_ESCAPE = `\\\\(?:[0-9a-f]{1,6}[${WS}]?|[^0-9a-f\\n])`;
const CSS_TOKEN = new RegExp(
	[
		'/\\*[^]*?(?:\\*/|$)',
		`"((?:[^"\\\\\\n]|\\\\\\n|${CSS_ESCAPE})*)"`,
		`'((?:[^'\\\\\\n]|\\\\\\n|${CSS_ESCAPE})*)'`,
		`(@?(?:[-\\w\\u0080-\\uffff]|${CSS_ESCAPE})+)(\\(?)`,
		'[^]'
	].join('|'),
	'gi'
);
const CSS_URL = new RegExp(`[${WS}]*(?:(?=["'])|((?:[^"'()\\\\${WS}]|${CSS_ESCAPE})*)[${WS}]*\\))`, 'iy');
/** Functions whose strings are addresses. */
const CSS_LOADS = ['url', 'src', 'image', 'image-set', '-webkit-image-set'];

/** The addresses a style loads, what could not be read, and its text without comments. */
function readCss(css) {
	const addresses = [];
	const unread = [];
	let text = '';
	let importing = false;
	const open = []; // the functions and brackets around the token
	const token = new RegExp(CSS_TOKEN);
	for (let match; (match = token.exec(css)); ) {
		const [whole, double, single, word, paren] = match;
		if (whole.startsWith('/*')) {
			text += ' ';
			continue;
		}
		text += whole;
		const string = double ?? single;
		const giveUp = () => unread.push(css.slice(match.index, match.index + 80));
		if (string !== undefined) {
			if (importing || CSS_LOADS.includes(open.at(-1))) addresses.push(cssText(string));
		} else if (word) {
			const name = cssText(word).toLowerCase();
			if (name === '@import') importing = true;
			if (!paren) continue;
			// A value from elsewhere, such as image-set(var(--picture)).
			if (['var', 'env', 'attr', 'if'].includes(name) && open.some((outer) => CSS_LOADS.includes(outer))) giveUp();
			if (name === 'url') {
				CSS_URL.lastIndex = token.lastIndex;
				const url = CSS_URL.exec(css);
				if (!url) giveUp();
				else if (url[1] !== undefined) {
					addresses.push(cssText(url[1]));
					text += url[0];
					token.lastIndex = CSS_URL.lastIndex;
					continue;
				}
			}
			open.push(name);
		} else if (whole === '"' || whole === "'") giveUp();
		else if (whole === '(') open.push('');
		else if (whole === ')') open.pop();
		else if (whole === ';' || whole === '{' || whole === '}') importing = false;
	}
	return { addresses, unread, text };
}

/** A CSS string or name with its escapes read. */
function cssText(text) {
	return text.replace(new RegExp(`\\\\(?:([0-9a-f]{1,6})[${WS}]?|(\\n)|([^]))`, 'gi'), (whole, hex, newline, char) => {
		if (hex) return parseInt(hex, 16) <= 0x10ffff ? String.fromCodePoint(parseInt(hex, 16)) : '\ufffd';
		return newline ? '' : char;
	});
}

/** The addresses written in a text, without the punctuation of the sentence around them. */
function urlsIn(text) {
	return (text.match(/https?:\/\/[^\s"'<>)`\\\u0080-\uffff]+/gi) ?? []).map((url) => url.replace(/[.,;:!?*\]}]+$/, ''));
}

/** Whether `href` is the entry itself or below it: https://a.com covers https://a.com/x, not https://a.com.evil.com. */
function isUnder(href, entry) {
	if (entry instanceof RegExp) return new RegExp(`^(?:${entry.source})$`, entry.flags.replace(/[gy]/g, '')).test(href);
	return href === entry || href === `${entry}/` || (href.startsWith(entry) && (entry.endsWith('/') || '/?#'.includes(href[entry.length])));
}

function resolveUrl(value, base) {
	return URL.canParse(value, base) ? new URL(value, base) : null;
}

// --- 3. links ---

function linkProblems(site) {
	const { html, texts, origin, redirects, chat } = site;
	const problems = [];
	for (const page of html) {
		for (const { tag, name, value } of addressesOf(page)) {
			const url = resolveUrl(value, page.url);
			// The setting lets a page link to the chat, not send its other addresses there.
			if (tag.name === 'base' && (url?.origin === origin || (chat !== undefined && url?.origin === new URL(chat).origin))) {
				problems.push(`${page.file}: <base> moves every link on the page`);
			}
			if (url?.origin !== origin) continue;
			const where = `${page.file}: ${name}="${value}"`;
			// Pages answers any missing path with 404.html, where a relative address points somewhere else.
			if (page.file === '404.html' && !/^(\/|#|https:)/.test(value)) problems.push(`${where} must start with / on the 404 page`);
			else problems.push(...deadLink(url, site, where));
		}
	}
	for (const { from, to } of redirects) {
		const url = resolveUrl(to, `${origin}/`);
		if (url?.origin === origin && !/[:*]/.test(url.pathname)) problems.push(...deadLink(url, site, `_redirects: ${from} to ${to}`));
	}
	// The site's own addresses in files that machines read.
	for (const [file, text] of texts) {
		if (!/\.txt$/.test(file)) continue;
		// An address with a blank to fill in, such as /skills/<name>, is no page.
		for (const address of urlsIn(text.replace(/https?:\/\/[^\s"'<{]*[<{]\S*/g, ''))) {
			const url = resolveUrl(address);
			if (url?.origin === origin) problems.push(...deadLink(url, site, `${file}: ${address}`));
		}
	}
	return problems;
}

function deadLink(url, site, where) {
	const file = fileAt(url.pathname, site.files);
	if (!file) return site.redirects.some((redirect) => redirect.matches.test(url.pathname)) ? [] : [`${where}: nothing is built at ${url.pathname}`];
	const id = decodeURIComponentSafe(url.hash.slice(1));
	const target = site.html.find((page) => page.file === file);
	if (!id || id === 'top' || !target) return [];
	return target.tags.some((tag) => tag.attrs.id === id || (tag.name === 'a' && tag.attrs.name === id)) ? [] : [`${where}: ${file} has no id="${id}"`];
}

/** The built file Pages answers a path with, or undefined. */
function fileAt(pathname, files) {
	const path = decodeURIComponentSafe(pathname).slice(1);
	const candidates = path === '' || path.endsWith('/') ? [`${path}index.html`, `${path.slice(0, -1)}.html`] : [path, `${path}.html`, `${path}/index.html`];
	return candidates.find((file) => files.has(file));
}

function decodeURIComponentSafe(text) {
	try {
		return decodeURIComponent(text);
	} catch {
		return text;
	}
}

// --- 4. link previews ---

function previewProblems(site) {
	const { pages, origin, dir, files } = site;
	const problems = [];
	for (const { file, url, tags } of pages) {
		const fail = (message) => problems.push(`${file}: ${message}`);
		const metas = (key) => tags.filter((tag) => tag.name === 'meta' && (tag.attrs.property ?? tag.attrs.name) === key).map((tag) => tag.attrs.content ?? '');
		const one = (key) => {
			const found = metas(key);
			if (found.length !== 1 || !found[0].trim()) fail(`needs one ${key}, has ${found.length === 1 ? 'an empty one' : found.length}`);
			return found[0] ?? '';
		};
		// SVG pictures have titles of their own.
		const svg = new Set(svgTitles(tags));
		const titles = tags.filter((tag) => tag.name === 'title' && !svg.has(tag));
		if (titles.length !== 1 || !titles[0].body.trim()) fail(`needs one <title>, has ${titles.length}`);
		const canonicals = tags.filter((tag) => tag.name === 'link' && tag.attrs.rel === 'canonical').map((tag) => tag.attrs.href ?? '');
		if (canonicals.length !== 1 || !sameUrl(canonicals[0], url)) fail(`needs one canonical link, to ${url}, has ${canonicals.join(', ') || 'none'}`);

		for (const key of ['description', 'og:title', 'og:description', 'og:image:alt', 'twitter:title', 'twitter:description']) one(key);
		const ogUrl = one('og:url');
		if (ogUrl && !sameUrl(ogUrl, url)) fail(`og:url is ${ogUrl}, not ${url}`);
		if (one('twitter:card') !== 'summary_large_image') fail('twitter:card is not summary_large_image');
		const image = one('og:image');
		if (one('twitter:image') !== image) fail('twitter:image is not the og:image');
		const built = image.startsWith(`${origin}/`) && fileAt(new URL(image).pathname, files);
		if (!built) fail(`og:image must be a whole address of a picture on this site, got "${image}"`);
		else if (!isPreviewSize(join(dir, built))) fail(`og:image ${built} is not a 1200x630 PNG`);
	}
	return problems;
}

/** The titles after an <svg> opens. The page's own title is in the head, before any picture. */
function svgTitles(tags) {
	const first = tags.findIndex((tag) => tag.name === 'svg');
	return first === -1 ? [] : tags.slice(first).filter((tag) => tag.name === 'title');
}

function sameUrl(a, b) {
	return URL.canParse(a) && new URL(a).href === new URL(b).href;
}

function isPreviewSize(path) {
	const png = readFileSync(path);
	return png.length > 24 && png.readUInt32BE(0) === 0x89504e47 && png.readUInt32BE(16) === 1200 && png.readUInt32BE(20) === 630;
}

// --- 5. the shared frame (the kit's site package, read by its data-site-* marks) ---

function frameProblems(site) {
	const { html, pages, frame } = site;
	const problems = [];
	for (const page of html.filter(carriesScripts)) {
		const fail = (message) => problems.push(`${page.file}: ${message}`);
		// The 404 page may go without either: some sites build it empty, or never show it.
		const needs = (mark) => page.file !== '404.html' || page.tags.some((tag) => tag.attrs[mark] !== undefined);
		if (needs('data-site-header')) headerProblems(page, frame, fail);
		if (needs('data-site-footer')) footerProblems(page, site, fail);
	}
	for (const page of pages) {
		const fail = (message) => problems.push(`${page.file}: ${message}`);
		const { tags } = page;
		for (const [key, want] of [['og:type', 'website'], ['og:site_name', frame.name], ['og:image:type', 'image/png'], ['og:image:width', '1200'], ['og:image:height', '630']]) {
			const found = tags.filter((tag) => tag.name === 'meta' && tag.attrs.property === key).map((tag) => tag.attrs.content);
			if (found.length !== 1 || found[0] !== want) fail(`needs one ${key}, "${want}", has ${list(found)}`);
		}
		const alt = (key) => tags.find((tag) => tag.name === 'meta' && (tag.attrs.property ?? tag.attrs.name) === key)?.attrs.content;
		if (alt('twitter:image:alt') !== alt('og:image:alt')) fail('twitter:image:alt is not the og:image:alt');
		wayBackProblems(page, site, fail);
		videoProblems(page, site, fail);
	}
	if (frame.sections) {
		const found = html
			.find((page) => page.file === 'index.html')
			.tags.filter((tag) => tag.name === 'section')
			.map((tag) => tag.attrs.id ?? tag.attrs['aria-labelledby'])
			.filter(Boolean);
		if (found.join() !== frame.sections.join()) problems.push(`index.html: the sections are ${found.join(', ') || 'none'}, not ${frame.sections.join(', ')} ("sections")`);
	}
	return problems;
}

function headerProblems({ tags }, frame, fail) {
	const marked = (mark, value) => tags.filter((tag) => tag.attrs[mark] !== undefined && (value === undefined || tag.attrs[mark] === value));
	const headers = marked('data-site-header').length;
	if (headers !== 1) return fail(`needs the shared header once, has it ${headers} times`);
	const lang = tags.find((tag) => tag.name === 'html')?.attrs.lang;
	const { home, links } = frame.languages?.[lang] ?? { home: '/', links: frame.links };

	const [brand] = marked('data-site-brand');
	if (brand?.attrs.href !== home || brand.attrs['aria-label'] !== frame.name) fail(`the header's brand must be "${frame.name}" and lead to ${home}, is "${brand?.attrs['aria-label']}" to ${brand?.attrs.href}`);
	const want = links.map(({ label, href }) => `${label} ${href}`);
	for (const [mark, place] of [['data-site-link', 'header'], ['data-site-menu-link', 'header\'s Menu']]) {
		const found = marked(mark).map(({ attrs }) => `${attrs[mark]} ${attrs.href}`);
		if (found.join('\n') !== want.join('\n')) fail(`the ${place} links ${list(found)}, not ${list(want)}`);
	}
	const one = (what, found, address) => {
		const hrefs = found.map((tag) => tag.attrs.href);
		if (hrefs.length !== (address === undefined ? 0 : 1) || hrefs.some((href) => href !== address)) fail(`${what} must ${address === undefined ? 'not be there' : `lead to ${address}`}, has ${list(hrefs)}`);
	};
	one('GitHub in the header', marked('data-site-github', 'row'), frame.github);
	one("GitHub in the header's Menu", marked('data-site-github', 'menu'), frame.github);
	one('Sign in in the header', marked('data-site-sign-in'), frame.signIn);
}

function footerProblems({ tags }, { frame, files, llms = true }, fail) {
	const footers = tags.filter((tag) => tag.attrs['data-site-footer'] !== undefined).length;
	if (footers !== 1) return fail(`needs the shared footer once, has it ${footers} times`);
	const wanted = {
		docs: fileAt('/docs', files) && '/docs',
		llms: llms ? '/llms.txt' : undefined,
		privacy: fileAt('/privacy', files) && '/privacy',
		terms: fileAt('/terms', files) && '/terms',
		source: frame.source,
		email: `mailto:${frame.email}`
	};
	for (const [kind, address] of Object.entries(wanted)) {
		const found = tags.filter((tag) => tag.attrs['data-site-footer-link'] === kind).map((tag) => tag.attrs.href);
		if (found.join() !== (address ?? '')) fail(`the footer's ${kind} link must ${address ? `lead to ${address}` : 'not be there'}, has ${list(found)}`);
	}
	const days = tags.filter((tag) => tag.attrs['data-site-updated'] !== undefined).map((tag) => tag.attrs.datetime ?? '');
	if (days.length !== 1 || !/^\d{4}-\d{2}-\d{2}$/.test(days[0]) || Number.isNaN(Date.parse(days[0]))) fail(`the footer needs one Updated date, has ${list(days)}`);
}

/**
 * A page whose address has a parent leads back to it above its title. The parent is the nearest address
 * above it that is built: /docs for /docs/security. When none is (/guides/x with no /guides), any page will do.
 * A page beside the docs navigation needs none: the bar already leads around, and lists the pages on one level.
 */
function wayBackProblems(page, { files, origin }, fail) {
	const path = new URL(page.url).pathname.replace(/\/$/, '');
	const above = path.split('/').slice(1, -1);
	if (above.length === 0) return;
	const parents = above.map((_, i) => `/${above.slice(0, i + 1).join('/')}`).reverse();
	const parent = parents.map((address) => fileAt(address, files)).find(Boolean);

	const ways = page.tags.filter((tag) => tag.attrs['data-site-way-back'] !== undefined);
	if (ways.length === 0 && page.tags.some((tag) => tag.attrs['data-site-docs-nav'] !== undefined)) return;
	const target = ways.length === 1 ? resolveUrl(ways[0].attrs.href ?? '', page.url) : null;
	const file = target?.origin === origin ? fileAt(target.pathname, files) : undefined;
	if (!file || file === page.file || (parent && file !== parent)) {
		return fail(`needs one way back, to ${parent ? pathOf(parent) : 'the page it belongs to'}, has ${list(ways.map((way) => way.attrs.href))}`);
	}
	const title = page.tags.findIndex((tag) => tag.name === 'h1');
	if (title !== -1 && page.tags.indexOf(ways[0]) > title) fail('the way back must be above the title');
}

/** The video's own page plays in a frame, and a browser refuses a frame without a word on the page. */
function videoProblems(page, site, fail) {
	const start = page.tags.findIndex((tag) => tag.attrs['data-site-video'] !== undefined);
	if (start === -1) return;
	const frame = page.tags.slice(start).find((tag) => tag.name === 'iframe');
	const url = resolveUrl(frame?.attrs.src ?? '', page.url);
	const player = url?.origin === site.origin ? site.html.find(({ file }) => file === fileAt(url.pathname, site.files)) : undefined;
	if (!player?.tags.some((tag) => tag.name === 'video')) return fail(`the video's frame must hold a page of this site with a <video>, has ${frame?.attrs.src}`);

	const outer = headersOf(new URL(page.url).pathname, site);
	const inner = headersOf(url.pathname, site);
	const self = (source) => source === '*' || source === "'self'" || source === 'https:' || isUnder(url.href, source);
	const where = `_headers: the video on ${page.file} can't play:`;
	if ((inner.get('x-frame-options') ?? []).some((value) => !/^sameorigin$/i.test(value))) fail(`${where} ${url.pathname} needs X-Frame-Options: SAMEORIGIN`);
	const innerPolicies = inner.get('content-security-policy') ?? [];
	// A browser reads frame-ancestors and X-Frame-Options in headers only.
	if (refuses(innerPolicies, ['frame-ancestors'], self)) fail(`${where} ${url.pathname} needs frame-ancestors 'self'`);
	const hashes = player.tags.filter((tag) => tag.name === 'style').map((style) => `'${hashOf(style.body)}'`);
	// 'unsafe-inline' counts for nothing beside a hash or a nonce.
	const inline = (source, sources) => source === "'unsafe-inline'" && !sources.some((other) => /^'(sha\d+|nonce)-/i.test(other));
	for (const [policies, start] of [
		[{ page: outer.get('content-security-policy') ?? [], player: innerPolicies }, where],
		[{ page: metaPolicies(page), player: metaPolicies(player) }, "the video can't play:"]
	]) {
		if (refuses(policies.page, ['frame-src', 'child-src', 'default-src'], self)) fail(`${start} the page's content security policy needs frame-src 'self'`);
		if (refuses(policies.player, ['media-src', 'default-src'], self)) fail(`${start} ${url.pathname} needs media-src 'self'`);
		for (const hash of hashes) {
			if (refuses(policies.player, ['style-src-elem', 'style-src', 'default-src'], (source, sources) => source === hash || inline(source, sources))) fail(`${start} ${url.pathname} needs style-src ${hash}`);
		}
		// Without its script the film plays, and nobody sees that it is not counted.
		for (const { attrs } of player.scripts) {
			const script = attrs.src === undefined ? undefined : resolveUrl(attrs.src, player.url);
			if (script?.origin !== site.origin) continue;
			const loads = (source) => source === '*' || source === "'self'" || source === 'https:' || isUnder(script.href, source);
			if (refuses(policies.player, ['script-src-elem', 'script-src', 'default-src'], loads)) fail(`${start.replace("can't play", "can't be counted")} ${url.pathname} needs script-src 'self'`);
		}
	}
}

/** Whether one of the policies has none of the sources that `allows` takes in the first of `names` it sets. */
function refuses(policies, names, allows) {
	return policies.some((policy) => {
		const directives = policy.split(';').map((directive) => directive.trim().split(/\s+/));
		const [name, ...sources] = names.map((want) => directives.find(([name]) => name.toLowerCase() === want)).find(Boolean) ?? [];
		return name !== undefined && !sources.some((source) => allows(source, sources));
	});
}

/** The headers Cloudflare Pages sends for a path of the live site, from `_headers`: later rules add to earlier ones, `! Name` takes one off. */
function headersOf(pathname, { files, dir, origin }) {
	const sent = new Map();
	if (!files.has('_headers')) return sent;
	let applies = false;
	for (const line of readFileSync(join(dir, '_headers'), 'utf8').split('\n')) {
		const text = line.trim();
		if (text === '' || text.startsWith('#')) continue;
		if (/^\S/.test(line)) {
			applies = pathPattern(text).test(text.startsWith('/') ? pathname : origin + pathname);
			continue;
		}
		if (!applies) continue;
		if (text.startsWith('!')) sent.delete(text.slice(1).trim().toLowerCase());
		else {
			const name = text.slice(0, text.indexOf(':')).trim().toLowerCase();
			sent.set(name, [...(sent.get(name) ?? []), text.slice(text.indexOf(':') + 1).trim()]);
		}
	}
	return sent;
}

function list(values) {
	return values.length === 0 ? 'none' : values.join(', ');
}

// --- 6. the visitors' chat (the site package's SiteChat) ---

/** What `SiteChat` lets the page in its frame do. Not here: to move the visitor's tab. */
const CHAT_SANDBOX = ['allow-scripts', 'allow-same-origin', 'allow-forms', 'allow-popups', 'allow-popups-to-escape-sandbox'];

/** The parts of a page's `SiteChat`, by its mark, or undefined where there is none. */
function readChat({ tags }) {
	const start = tags.findIndex((tag) => tag.attrs['data-site-chat'] !== undefined);
	if (start === -1) return undefined;
	const after = tags.slice(start);
	const panel = after.find((tag) => tag.attrs.popover !== undefined);
	const inside = panel ? after.slice(after.indexOf(panel)) : [];
	return { panel, before: after.slice(0, after.length - inside.length), inside, frame: inside.find((tag) => tag.name === 'iframe') };
}

function chatProblems(page, site) {
	const found = readChat(page);
	if (!found) return [];
	const problems = [];
	const fail = (message) => problems.push(`${page.file}: ${message}`);
	if (site.chat === undefined) {
		fail('has the chat button: put the address of the page it opens in "chat"');
		return problems;
	}
	const count = page.tags.filter((tag) => tag.attrs['data-site-chat'] !== undefined).length;
	if (count !== 1) fail(`needs the chat button once, has it ${count} times`);

	const { panel, before, inside, frame } = found;
	const src = frame?.attrs.src;
	const url = resolveUrl(src ?? '', page.url);
	if (!url || !isUnder(url.href, site.chat)) {
		fail(`the chat's frame must hold ${site.chat}, has ${src ?? 'none'}`);
		return problems;
	}
	const targets = (tag) => tag.name === 'button' && Boolean(panel.attrs.id) && tag.attrs.popovertarget === panel.attrs.id;
	if (!before.some((tag) => targets(tag) && tag.attrs.popovertargetaction === undefined)) fail("no button opens the chat's panel");
	if (!inside.some((tag) => targets(tag) && tag.attrs.popovertargetaction === 'hide')) fail("the chat's panel has no Close button");
	if (!before.some((tag) => tag.name === 'a' && tag.attrs.href === src)) fail(`the chat needs a plain link to ${src}, for a browser with no popovers`);
	const { loading, title, sandbox, allow, allowfullscreen, referrerpolicy } = frame.attrs;
	if (loading !== 'lazy') fail('the chat\'s frame needs loading="lazy", or the chat loads with the page');
	if (!title?.trim()) fail("the chat's frame needs a title");
	const extra = (sandbox ?? '').toLowerCase().split(/\s+/).filter((token) => token && !CHAT_SANDBOX.includes(token));
	if (sandbox === undefined || extra.length > 0) fail(`the chat's frame needs the sandbox that SiteChat writes, has ${extra.join(' ') || 'none'}`);
	if (allow !== '' && allow !== 'microphone') fail(`the chat's frame needs an empty allow, or "microphone" alone, has ${allow ?? 'none'}`);
	if (allowfullscreen !== undefined) fail("the chat's frame may not fill the screen: take off allowfullscreen");
	if (referrerpolicy !== 'strict-origin') fail('the chat\'s frame needs referrerpolicy="strict-origin", or the chat may learn which page the visitor reads');

	const names = ['frame-src', 'child-src', 'default-src'];
	const policies = { [`_headers: the chat on ${page.file} can't open`]: headersOf(new URL(page.url).pathname, site).get('content-security-policy') ?? [], "the chat can't open": metaPolicies(page) };
	for (const [start, list] of Object.entries(policies)) {
		if (refuses(list, names, (source) => allowsFrame(source, url))) fail(`${start}: the content security policy needs frame-src ${url.origin}${url.pathname}`);
	}
	return problems;
}

/** Whether a policy's source lets a page hold `url`: a path in it counts whole, unless it ends with a slash. */
function allowsFrame(source, url) {
	if (source === '*' || source.toLowerCase() === 'https:') return true;
	const allowed = resolveUrl(source);
	if (allowed?.origin !== url.origin) return false;
	return allowed.pathname.endsWith('/') ? url.pathname.startsWith(allowed.pathname) : url.pathname === allowed.pathname;
}

// --- 7. crawler files ---

function crawlerProblems(site) {
	const { files, texts, pages, origin, llms = true } = site;
	const problems = [];
	const wanted = ['404.html', 'robots.txt', 'sitemap.xml', ...(llms ? ['llms.txt'] : [])];
	for (const file of wanted) if (!files.has(file)) problems.push(`${file} is missing`);

	const robots = (texts.get('robots.txt') ?? '').split('\n').map((line) => line.replace(/#.*/, '').trim());
	if (files.has('robots.txt')) {
		if (!robots.some((line) => /^sitemap:/i.test(line) && line.slice(8).trim() === `${origin}/sitemap.xml`)) problems.push(`robots.txt does not name ${origin}/sitemap.xml`);
		if (closesSite(robots)) problems.push('robots.txt closes the whole site to every crawler (Disallow: /)');
	}
	if (files.has('sitemap.xml')) {
		const listed = [...texts.get('sitemap.xml').replace(/<!--[\s\S]*?-->/g, '').matchAll(/<loc>([^<]*)<\/loc>/g)].map((match) => decode(match[1].trim()));
		const urls = listed.map((loc) => (URL.canParse(loc) ? new URL(loc).href : loc));
		const known = new Set(pages.map((page) => new URL(page.url).href));
		listed.forEach((loc, i) => {
			if (!known.has(urls[i])) problems.push(`sitemap.xml: ${loc} is not a page of this site that search may show`);
		});
		for (const url of known) {
			const count = urls.filter((other) => other === url).length;
			if (count !== 1) problems.push(`sitemap.xml lists ${url} ${count} times, not once`);
		}
	}
	if (files.has('llms.txt') && !/^# \S/.test(texts.get('llms.txt'))) problems.push('llms.txt must start with "# " and the product\'s name');
	return problems;
}

/** Whether the rules for every crawler (`User-agent: *`) hold `Disallow: /`. One crawler may be kept out. */
function closesSite(lines) {
	let agents = [];
	let inRules = false;
	for (const line of lines) {
		const [, key, value] = line.match(/^([\w-]+)\s*:\s*(.*)$/) ?? [];
		if (/^user-agent$/i.test(key ?? '')) {
			agents = inRules ? [value] : [...agents, value];
			inRules = false;
		} else if (/^(dis)?allow$/i.test(key ?? '')) {
			inRules = true;
			if (/^disallow$/i.test(key) && value === '/' && agents.includes('*')) return true;
		}
	}
	return false;
}

function escapeRegExp(text) {
	return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}
