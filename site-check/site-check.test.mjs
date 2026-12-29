// The site check against small built sites written to a temporary folder: a good one passes, and each
// single fault in it is named.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { after, describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { checkSite, countSite, pruneSite } from './index.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const tmp = mkdtempSync(join(tmpdir(), 'site-check-'));
after(() => rmSync(tmp, { recursive: true }));

const ORIGIN = 'https://example.com';
const COUNT = '<script async src="https://count.example.net/count.js" integrity="sha384-abc"></script>';
const SETTINGS = { origin: ORIGIN, scripts: [{ tag: COUNT }], urls: ['https://app.example.com', 'https://github.com/acme'] };

function png(width, height) {
	const bytes = Buffer.alloc(32);
	bytes.writeUInt32BE(0x89504e47, 0);
	bytes.writeUInt32BE(width, 16);
	bytes.writeUInt32BE(height, 20);
	return bytes;
}

function head(path, extra = '') {
	return `<title>A page</title><meta name="description" content="About it"/><link rel="canonical" href="${ORIGIN}${path}"/>
<meta property="og:title" content="A page"/><meta property="og:description" content="About it"/><meta property="og:url" content="${ORIGIN}${path}"/>
<meta property="og:image" content="${ORIGIN}/og.png"/><meta property="og:image:alt" content="The logo"/>
<meta name="twitter:card" content="summary_large_image"/><meta name="twitter:title" content="A page"/>
<meta name="twitter:description" content="About it"/><meta name="twitter:image" content="${ORIGIN}/og.png"/>
<link rel="stylesheet" href="/_app/a.css"/>${COUNT}${extra}`;
}

const page = (path, body, extra) => `<!doctype html><html lang="en"><head>${head(path, extra)}</head><body>${body}</body></html>`;

const GOOD = {
	'index.html': page('/', '<h1 id="top-title">Hi</h1><a href="/docs#start">Docs</a> <a href="https://app.example.com/signin?a=1&amp;b=2">Sign in</a> <a href="/old">Old</a> <a href="mailto:hi@example.com">Mail</a><svg><title>Mark</title></svg>'),
	'docs.html': page('/docs', '<h2 id="start">Start</h2><a href="./">Home</a><a href="#start">Up</a><img src="/pic.webp" srcset="/pic.webp 1x, /pic2.webp 2x" alt="">'),
	'404.html': `<!doctype html><html lang="en"><head><title>Not found</title>${COUNT}</head><body><a href="/">Home</a></body></html>`,
	'player/index.html': '<!doctype html><title>Player</title><meta name="robots" content="noindex"><video src="/film.mp4"></video>',
	'_app/a.css': '/* https://css.example.org licence */ body { background: url("/pic.webp") }',
	'_redirects': '# moved\n/old /docs#start 301\n/signin/* https://app.example.com/signin/:splat 301\n',
	'robots.txt': `User-agent: *\nAllow: /\n\nSitemap: ${ORIGIN}/sitemap.xml\n`,
	'sitemap.xml': `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>${ORIGIN}/</loc></url><url><loc>${ORIGIN}/docs</loc></url></urlset>`,
	'llms.txt': `# Example\n\nRead ${ORIGIN}/docs#start. A guide: ${ORIGIN}/guides/<name>/llms.txt\n`,
	'pic.webp': 'x',
	'pic2.webp': 'x',
	'film.mp4': 'x',
	'og.png': png(1200, 630)
};

let count = 0;
/** Writes GOOD with some files replaced; null leaves a file out. */
function build(changes = {}) {
	const dir = join(tmp, `site-${count++}`);
	for (const [file, content] of Object.entries({ ...GOOD, ...changes })) {
		if (content === null) continue;
		mkdirSync(dirname(join(dir, file)), { recursive: true });
		writeFileSync(join(dir, file), content);
	}
	return dir;
}

const problems = (changes, settings = {}) => checkSite(build(changes), { ...SETTINGS, ...settings }).problems;
/** The home page with `body` added. */
const home = (body) => ({ 'index.html': GOOD['index.html'].replace('</body>', `${body}</body>`) });
const replaced = (file, from, to) => {
	assert.ok(GOOD[file].includes(from), `${file} has ${from}`);
	return { [file]: GOOD[file].replace(from, to) };
};

function assertOnly(list, ...patterns) {
	assert.equal(list.length, patterns.length, list.join('\n'));
	patterns.forEach((pattern, i) => assert.match(list[i], pattern));
}

test('a good site passes, and its noindex and 404 files are not pages', () => {
	assert.deepEqual(checkSite(build(), SETTINGS), { problems: [], pages: ['docs.html', 'index.html'] });
});

describe('scripts', () => {
	test('a script the settings do not list fails, in whatever form', () => {
		assertOnly(problems(home('<script>alert(1)</script>')), /index\.html: a script that is not in "scripts": inline sha256-/);
		assertOnly(problems(home('<SCRIPT src="/x.js"></SCRIPT>')), /not in "scripts"/, /nothing is built at \/x\.js/);
		assertOnly(problems(home('<img src="/pic.webp" alt="" onerror="alert(1)">')), /a script in <img onerror>/);
		assertOnly(problems(home('<a href="javascript:alert(1)">x</a>')), /javascript:alert.*not in "urls"/);
		assertOnly(problems(home('<a href="java&#115;cript:alert(1)">x</a>')), /not in "urls"/);
		assertOnly(problems(home('<iframe srcdoc="&lt;script>"></iframe>')), /srcdoc/);
		assertOnly(problems({ 'mark.svg': '<svg><script>1</script></svg>' }), /mark\.svg: holds a <script>/);
		assertOnly(problems({ 'player/index.html': `${GOOD['player/index.html']}<script>1</script>` }), /player\/index\.html: a script/);
	});

	test('a listed script must be whole and on each of its pages once', () => {
		assertOnly(problems(replaced('docs.html', COUNT, '')), /docs\.html: has <script async.* 0 times/);
		assertOnly(problems(home(COUNT)), /index\.html: has .* 2 times/);
		const changed = problems(replaced('docs.html', ' integrity="sha384-abc"', ''));
		assert.match(changed[0], /docs\.html: a script that is not in "scripts"/);
		assert.match(changed[1], /0 times/);
	});

	test('a script for one page is refused on the others, and its own file may ship', () => {
		const tag = '<script src="/search.js" defer=""></script>';
		const settings = { scripts: [...SETTINGS.scripts, { tag, pages: ['docs.html'] }] };
		const docs = { 'docs.html': GOOD['docs.html'].replace('</body>', `${tag}</body>`), 'search.js': '1' };
		assert.deepEqual(problems(docs, settings), []);
		assertOnly(problems({ ...docs, ...home(tag) }, settings), /index\.html: a script/);
		assertOnly(problems({}, { scripts: [...SETTINGS.scripts, { tag, pages: ['gone.html'] }] }), /names gone\.html/);
	});

	test('an inline script is known by its hash', () => {
		const inline = `sha256-${createHash('sha256').update('theme()').digest('base64')}`;
		const settings = { scripts: [...SETTINGS.scripts, { inline, pages: ['index.html'] }] };
		assert.deepEqual(problems(home('<script>theme()</script>'), settings), []);
		assertOnly(problems(home('<script>theme() </script>'), settings), /not in "scripts"/, /0 times/);
	});

	test('JavaScript files, build data and preloads fail unless the site runs SvelteKit', () => {
		const start = '<link rel="modulepreload" href="/_app/immutable/entry/start.a1.js"><script>\n{\n__sveltekit_1a = {\nbase: "" };\nPromise.all([import("./_app/immutable/entry/start.a1.js"), import("./_app/immutable/entry/app.b2.js")])}</script>';
		const files = { ...home(start), '_app/immutable/entry/start.a1.js': 'see("https://svelte.dev/e/x")', '_app/immutable/entry/app.b2.js': '1' };
		assert.deepEqual(problems(files, { javascript: 'sveltekit' }), []);
		const none = problems(files);
		assert.ok(none.some((line) => /preloads JavaScript/.test(line)) && none.some((line) => /start\.a1\.js: JavaScript or build data/.test(line)), none.join('\n'));
		assertOnly(problems({ 'version.json': '{}' }), /version\.json: JavaScript or build data/);
		assertOnly(problems({ ...files, 'extra.js': '1' }, { javascript: 'sveltekit' }), /extra\.js/);
		const foreign = { ...files, ...home(start.replace('./_app/immutable/entry/app.b2.js', 'https://evil.example/entry/app.js')) };
		assert.match(problems(foreign, { javascript: 'sveltekit' }).join('\n'), /index\.html: a script that is not in "scripts"/);
	});
});

describe('addresses', () => {
	test('a page may not move its links or its visitor elsewhere', () => {
		assertOnly(problems(home('<base href="/">')), /<base> moves every link/);
		assertOnly(problems(home('<meta http-equiv="Refresh" content="0; url=/docs">')), /http-equiv="refresh"/);
	});

	test('what is not an address fails', () => {
		assertOnly(problems(home('<a href="https://">x</a>')), /href="https:\/\/"> is not an address/);
	});

	test('a link needs an approved address, compared as a browser reads it', () => {
		for (const href of ['https://app.example.com.evil.example/', 'https://app.example.com@evil.example/', 'http://app.example.com/', '//evil.example/x', '/\\evil.example', 'https://github.com/acme/../evil', 'https://github.com/acme-evil', 'https&#58;//evil.example/']) {
			assertOnly(problems(home(`<a href="${href}">x</a>`)), /is not in "urls"/);
		}
		assert.deepEqual(problems(home('<a href="https://github.com/acme/repo#readme">x</a>')), []);
	});

	test('nothing is loaded from another site, not even from an approved address', () => {
		assertOnly(problems(home('<img src="https://app.example.com/a.png" alt="">')), /loads from another site/);
		assertOnly(problems(home('<img src="/pic.webp" srcset="/pic.webp 1x, https://app.example.com/a.png 2x" alt="">')), /loads from another site/);
		assertOnly(problems(home('<link rel="preconnect" href="https://app.example.com">')), /loads from another site/);
		assertOnly(problems(home('<iframe src="data:text/html,x"></iframe>')), /loads from another site/);
		assertOnly(problems(home('<p style="background:url(https://app.example.com/a.png)">x</p>')), /the style loads/);
		assertOnly(problems({ '_app/a.css': '@import "https://fonts.example.org/a.css";' }), /a\.css: the style loads/);
		assert.deepEqual(problems(home('<img src="data:image/png;base64,AA" alt="">')), []);
	});

	test('an address written as text counts too, in pages and in other files', () => {
		assertOnly(problems(home('<p>See https://evil.example/x.</p>')), /index\.html: https:\/\/evil\.example\/x is not in "urls"/);
		assertOnly(problems({ 'llms.txt': '# Example\nhttps://evil.example' }), /llms\.txt: https:\/\/evil\.example is not/);
		assertOnly(problems({ _redirects: '/old https://evil.example 301' }), /_redirects: https:\/\/evil\.example is not/);
	});

	test('a RegExp must match the whole address', () => {
		const urls = [...SETTINGS.urls, /https:\/\/docs\.example\.org\/(a|b)/];
		assert.deepEqual(problems(home('<a href="https://docs.example.org/a">x</a>'), { urls }), []);
		assertOnly(problems(home('<a href="https://docs.example.org/a/c">x</a>'), { urls }), /is not in "urls"/);
	});

	test('a tag that cannot be read is a problem, not a gap', () => {
		assert.match(problems(home('<a title=it\'s href="https://evil.example">x')).join('\n'), /a tag this check cannot read: <a title=it's/);
		for (const odd of [
			'<svg><title><script>1</script></title></svg>',
			'<svg><style><script>1</script></style></svg>',
			'<svg><title><img src=x: onerror="1"></title></svg>',
			'<textarea><!-- </textarea>',
			'<svg><![CDATA[<b>]]></svg>',
			'<? <b ?>',
			'</ <b>',
			'<iframe src="/docs"><!-- </iframe>',
			'<noscript><!-- </noscript><script>1</script>-->',
			'<xmp><!--</xmp><script>1</script>-->',
			'<noembed></noembed>',
			'<noframes></noframes>',
			'<a "><script>1</script>">x</a>',
			'<b title=x"><script>1</script>">x</b>',
			'<p </p>',
			'<style>a {}',
			'<style>a {}</style x="</style>">',
			'<plaintext>',
			'<!-- never closed'
		]) {
			assert.match(problems(home(odd)).join('\n'), /index\.html: a tag this check cannot read/, odd);
		}
	});

	test('a comment ends where a browser ends it', () => {
		for (const comment of ['<!--><script>1</script>-->', '<!---><script>1</script>-->', '<!-- x --!><script>1</script><!-- -->']) {
			assertOnly(problems(home(comment)), /a script that is not in "scripts"/);
		}
		assert.deepEqual(problems(home('<!--[--><!--]--><!----><!-- <script> --></><b a=1 b c=\'>\' / d="<i>">x</b>')), []);
	});

	test('a text element ends at its own end tag only', () => {
		assertOnly(problems(home('<svg><title>a</titles></title><img src="/gone.png"></svg>')), /cannot read/, /nothing is built at \/gone\.png/);
		assertOnly(problems(home('<title>a</TITLE ><img src="/gone.png">')), /nothing is built/);
		assert.deepEqual(problems(home('<noscript><a href="/docs">Docs</a></noscript><iframe src="/docs" title="Docs"></iframe>')), []);
		assertOnly(problems(home('<noscript><a href="/gone">x</a></noscript>')), /nothing is built/);
	});

	test('a script whose end a browser puts elsewhere is refused, listed or not', () => {
		const body = '<!--<script>';
		const inline = `sha256-${createHash('sha256').update(body).digest('base64')}`;
		assertOnly(problems(home(`<script>${body}</script>`), { scripts: [...SETTINGS.scripts, { inline, pages: ['index.html'] }] }), /cannot read/);
	});

	test('an old attribute that loads a picture counts', () => {
		assertOnly(problems(home('<table background="//evil.example/a.png"></table>')), /loads from another site/);
	});

	test('an animation may not write a link', () => {
		assertOnly(problems(home('<svg><a><set attributeName="href" to="javascript:alert(1)"/></a></svg>')), /<set> changes an address/);
		assert.deepEqual(problems(home('<svg><animate attributeName="opacity" to="1"/></svg>')), []);
	});

	const style = (css) => problems({ '_app/a.css': css });

	test('every way a style loads a file counts', () => {
		for (const css of [
			'body{background:image-set("https://evil.example/a.png" 1x)}',
			'body{background:-webkit-image-set( \'//evil.example/a.png\' 1x)}',
			'body{background:url("https://evil.example/it\'s.png")}',
			'a::before{content:"/*"} b{background:url(https://evil.example/a.png)} a::after{content:"*/"}',
			'body{background:u\\72l(https://evil.example/a.png)}',
			'body{background:url("https\\3a //evil.example/a.png")}',
			'body{background:url( https\\:\\/\\/evil.example/a.png )}',
			'@IMPORT /* x */ "//evil.example/a.css" screen;',
			'body{background:src("//evil.example/a.png")}',
			'body{background:image-set((1) "//evil.example/a.png" 1x)}'
		]) {
			assert.match(style(css).join('\n'), /a\.css: the style loads .*evil\.example/, css);
		}
		assertOnly(problems(home('<svg><rect fill="url(//evil.example/a.svg#x)"/></svg>')), /the style loads/);
		assertOnly(problems(home('<style>b{background:image-set("//evil.example/a.png" 1x)}</style>')), /the style loads/);
	});

	test('a style that cannot be read is a problem', () => {
		for (const css of ['a{background:url(a b)}', 'a{background:url(/pic.webp', 'a{content:"x\n"}', 'a{background:image-set(var(--x) 1x)}', 'a{background:url(var(--x))}']) {
			assert.match(style(css).join('\n'), /a\.css: a style this check cannot read/, css);
		}
	});

	test('a style names only approved addresses and files that are built', () => {
		assertOnly(style('a{--x:"https://evil.example/a"}'), /a\.css: https:\/\/evil\.example\/a is not in "urls"/);
		assertOnly(style('a{background:url(/gone.webp)}'), /the style's \/gone\.webp: nothing is built/);
		assert.deepEqual(
			style('/* https://evil.example "it\'s */ @import "a.css"; @media (width>=40rem){.sm\\:a\\[\\"x\\"\\],.\\32xl{color:var(--c);background:image-set("../pic.webp" type("image/webp") 1x),url(\'data:image/svg+xml,%3Csvg/%3E\');mask:url(#m);content:"\\"("}}'),
			[]
		);
	});

	test('a picture or text file holds no script', () => {
		assertOnly(problems({ 'notes.txt': '<script>1</script>' }), /notes\.txt: holds a <script>/);
		const svg = (inner, attrs = '') => problems({ 'mark.svg': `<?xml version="1.0"?>\n<svg xmlns="http://www.w3.org/2000/svg"${attrs}>${inner}</svg>` });
		assertOnly(svg('', ' onload="alert(1)"'), /mark\.svg: a script in <svg onload>/);
		assertOnly(svg('<a href="javascript:alert(1)"/>'), /mark\.svg: a script in <a href>/);
		assertOnly(svg('<x:script href="/x"/>'), /mark\.svg: holds a <script>/);
		assertOnly(svg('<a><animate attributeName="xlink:href" values="javascript:1"/></a>'), /mark\.svg: <animate> changes an address/);
		assertOnly(svg('<title><b>x</b></title>'), /mark\.svg: a tag this check cannot read/);
		assert.deepEqual(svg('<title>Mark</title><style><![CDATA[a > b {} /* <b> */]]></style><!-- <![CDATA[ --><path d="M0"/>'), []);
	});
});

describe('links', () => {
	test('a link to a page or section that is not built fails', () => {
		assertOnly(problems(home('<a href="/gone">x</a>')), /href="\/gone": nothing is built at \/gone/);
		assertOnly(problems(home('<a href="/docs#gone">x</a>')), /docs\.html has no id="gone"/);
		assertOnly(problems(home('<a href="#gone">x</a>')), /index\.html has no id="gone"/);
		assertOnly(problems(home(`<a href="${ORIGIN}/gone">x</a>`)), /nothing is built/);
		assertOnly(problems(home('<img src="/gone.png" alt="">')), /nothing is built at \/gone\.png/);
		assertOnly(problems({ 'llms.txt': `# Example\n${ORIGIN}/gone` }), /llms\.txt: .*nothing is built/);
		assertOnly(problems({ _redirects: '/old /gone 301' }), /_redirects: \/old to \/gone: nothing is built/);
	});

	test('paths resolve as Cloudflare Pages serves them', () => {
		assert.deepEqual(problems(home('<a href="/player/">a</a><a href="/player">b</a><a href="/docs/">c</a><a href="/signin/x/y">d</a><a href="#top">e</a><a href="docs?x=1#start">f</a>')), []);
	});

	test('the 404 page answers at any depth, so its addresses start with /', () => {
		assertOnly(problems(replaced('404.html', 'href="/"', 'href="./"')), /404\.html: href="\.\/" must start with \//);
	});

	test('a comment is no link', () => {
		assert.deepEqual(problems(home('<!-- <a href="/gone"> -->')), []);
	});
});

describe('link previews', () => {
	for (const [name, from, to, want] of [
		['title', '<title>A page</title>', '', /needs one <title>, has 0/],
		['description', '<meta name="description" content="About it"/>', '', /needs one description, has 0/],
		['empty og:title', 'og:title" content="A page"', 'og:title" content=" "', /needs one og:title, has an empty one/],
		['canonical', `rel="canonical" href="${ORIGIN}/docs"`, `rel="canonical" href="${ORIGIN}/"`, /needs one canonical link, to https:\/\/example\.com\/docs/],
		['og:url', `og:url" content="${ORIGIN}/docs"`, `og:url" content="${ORIGIN}/"`, /og:url is https:\/\/example\.com\/, not/],
		['card', 'summary_large_image', 'summary', /twitter:card is not/],
		['twitter image', `twitter:image" content="${ORIGIN}/og.png"`, `twitter:image" content="${ORIGIN}/pic.webp"`, /twitter:image is not the og:image/],
		['relative picture', new RegExp(`content="${ORIGIN}/og.png"`, 'g'), 'content="/og.png"', /og:image must be a whole address/]
	]) {
		test(`a page without its ${name} fails`, () => {
			assertOnly(problems({ 'docs.html': GOOD['docs.html'].replace(from, to) }), want);
		});
	}

	test('the picture is a 1200x630 PNG', () => {
		assertOnly(problems({ 'og.png': png(1200, 600) }), /docs\.html: og:image og\.png is not a 1200x630 PNG/, /index\.html/);
		assertOnly(problems({ 'og.png': 'not a picture' }), /docs\.html/, /index\.html/);
	});
});

describe('crawler files', () => {
	test('each must be there, llms.txt unless the settings say the site has none', () => {
		for (const file of ['404.html', 'robots.txt', 'sitemap.xml', 'llms.txt']) assert.ok(problems({ [file]: null }).includes(`${file} is missing`), file);
		assert.deepEqual(problems({ 'llms.txt': null }, { llms: false }), []);
	});

	test('robots.txt names the sitemap and does not close the site', () => {
		assertOnly(problems({ 'robots.txt': 'User-agent: *\nAllow: /\n' }), /does not name https:\/\/example\.com\/sitemap\.xml/);
		assertOnly(problems({ 'robots.txt': `User-agent: a\nUser-agent: *\nDisallow: / # all\nSitemap: ${ORIGIN}/sitemap.xml` }), /closes the whole site/);
		assert.deepEqual(problems({ 'robots.txt': `User-agent: a\nDisallow: /\n\nUser-agent: *\nDisallow:\nSitemap: ${ORIGIN}/sitemap.xml` }), []);
	});

	test('sitemap.xml lists every page once, and nothing else', () => {
		const loc = (path) => `<url><loc>${ORIGIN}${path}</loc></url>`;
		assertOnly(problems({ 'sitemap.xml': loc('/') }), /lists https:\/\/example\.com\/docs 0 times/);
		assertOnly(problems({ 'sitemap.xml': loc('/') + loc('/docs') + loc('/docs') }), /docs 2 times/);
		assertOnly(problems({ 'sitemap.xml': loc('/') + loc('/docs') + loc('/player/') }), /player\/ is not a page/);
	});

	test('llms.txt starts with the name', () => {
		assertOnly(problems({ 'llms.txt': 'Example' }), /llms\.txt must start with/);
	});
});

describe('settings', () => {
	test('wrong settings stop the check', () => {
		const dir = build();
		for (const [settings, want] of [
			[undefined, /no default export/],
			[{}, /"origin"/],
			[{ origin: 'https://example.com/' }, /"origin"/],
			[{ origin: 'http://example.com' }, /"origin"/],
			[{ ...SETTINGS, url: [] }, /unknown "url"/],
			[{ ...SETTINGS, urls: 'https://a.example' }, /"scripts" and "urls" must be lists/],
			[{ ...SETTINGS, scripts: [{ tag: COUNT, page: ['docs.html'] }] }, /unknown "page" in a script/],
			[{ ...SETTINGS, goatcounter: 'https://example.goatcounter.com/count' }, /"goatcounter"/],
			[{ ...SETTINGS, goatcounter: 'a"b' }, /"goatcounter"/],
			[{ ...SETTINGS, goatcounter: '' }, /"goatcounter"/],
			[{ ...SETTINGS, javascript: 'yes' }, /"javascript"/],
			[{ ...SETTINGS, llms: 'no' }, /"llms"/],
			[{ ...SETTINGS, urls: ['example.org'] }, /whole addresses/],
			[{ ...SETTINGS, scripts: [{}] }, /either "tag" or "inline"/],
			[{ ...SETTINGS, scripts: [{ tag: '<script src="/a.js">' }] }, /not one whole/],
			[{ ...SETTINGS, scripts: [{ inline: 'theme()' }] }, /sha256/],
			[{ ...SETTINGS, scripts: [{ tag: COUNT, pages: [] }] }, /"pages"/]
		]) {
			assert.throws(() => checkSite(dir, settings), want);
		}
	});

	test('a folder with no built site is refused', () => {
		assert.throws(() => checkSite(join(tmp, 'nowhere'), SETTINGS), /no built site/);
	});
});

describe('prune', () => {
	const extra = { '_app/immutable/x.js': '1', '_app/version.json': '{}', 'docs/__data.json': '{}', 'search.js': '1', 'index.json': '{}' };
	const settings = { ...SETTINGS, scripts: [{ tag: '<script src="/search.js"></script>' }] };

	test('deletes browser code and empty folders, and keeps listed scripts and everything else', () => {
		const dir = build(extra);
		assert.deepEqual(pruneSite(dir, settings), ['_app/immutable/x.js', '_app/version.json', 'docs/__data.json']);
		assert.equal(existsSync(join(dir, 'docs')), false);
		assert.deepEqual(readdirSync(dir, { recursive: true }).sort(), [...Object.keys(GOOD), '_app', 'player', 'search.js', 'index.json'].sort());
	});

	test('refuses a site that runs SvelteKit, and a project folder', () => {
		const dir = build(extra);
		assert.throws(() => pruneSite(dir, { ...settings, javascript: 'sveltekit' }), /would delete the JavaScript/);
		writeFileSync(join(dir, 'package.json'), '{}');
		assert.throws(() => pruneSite(dir, settings), /not a build folder/);
		assert.ok(existsSync(join(dir, '_app/immutable/x.js')));
	});
});

describe('count', () => {
	const settings = { ...SETTINGS, goatcounter: 'example-site' };
	const TAG =
		'<script data-goatcounter="https://example-site.goatcounter.com/count" async src="https://gc.zgo.at/count.v5.js" crossorigin="anonymous" integrity="sha384-atnOLvQb9t+jTSipvd75X2yginT4PjVbqDdlJAmxMm+wYElFmeR6EmLP5bYeoRVQ"></script>';

	test('puts the script on every page and the 404 page, once, and the check then passes', () => {
		const dir = build();
		assert.deepEqual(countSite(dir, settings), ['404.html', 'docs.html', 'index.html']);
		assert.equal(readFileSync(join(dir, 'index.html'), 'utf8'), GOOD['index.html'].replace('</head>', `${TAG}</head>`));
		assert.equal(readFileSync(join(dir, 'player/index.html'), 'utf8'), GOOD['player/index.html']);
		countSite(dir, settings);
		assert.equal(readFileSync(join(dir, 'index.html'), 'utf8').split(TAG).length, 2);
		assert.deepEqual(checkSite(dir, settings).problems, []);
	});

	test('the check fails while a page lacks the script or counts for another code', () => {
		assertOnly(problems({}, { goatcounter: 'example-site' }), /404\.html: has .* 0 times/, /docs\.html: has .* 0 times/, /index\.html: has .* 0 times/);
		const dir = build();
		countSite(dir, { ...settings, goatcounter: 'other' });
		assert.ok(checkSite(dir, settings).problems.some((problem) => /index\.html: a script that is not in "scripts"/.test(problem)));
	});

	test('a page SvelteKit starts must load each page it links to', () => {
		const start = '<script>{ __sveltekit_1 = {}; Promise.all([import("/_app/immutable/entry/start.js"), import("/_app/immutable/entry/app.js")]) }</script>';
		const bundle = { '_app/immutable/entry/start.js': '1', '_app/immutable/entry/app.js': '1' };
		const check = (body) => {
			const dir = build({ ...bundle, 'index.html': GOOD['index.html'].replace('<body>', body).replace('</body>', `${start}</body>`) });
			countSite(dir, { ...settings, javascript: 'sveltekit' });
			return checkSite(dir, { ...settings, javascript: 'sveltekit' }).problems;
		};
		assertOnly(check('<body>'), /index\.html: <body> needs data-sveltekit-reload/);
		assertOnly(check('<body data-sveltekit-reload="off">'), /needs data-sveltekit-reload/);
		assert.deepEqual(check('<body data-sveltekit-reload>'), []);
	});

	test('a content security policy must let the script load and count', () => {
		const check = (policy, headers) => {
			const meta = `<meta http-equiv="content-security-policy" content="${policy}"></head>`;
			const dir = build({ 'index.html': GOOD['index.html'].replace('</head>', policy ? meta : '</head>'), _headers: headers ?? null });
			countSite(dir, settings);
			return checkSite(dir, settings).problems;
		};
		const script = /script-src must allow https:\/\/gc\.zgo\.at$/;
		const connect = /connect-src must allow https:\/\/example-site\.goatcounter\.com$/;
		assertOnly(check("default-src 'self'"), script, connect);
		assertOnly(check("script-src 'self' 'sha256-abc='"), script);
		assertOnly(check("script-src 'self' https://gc.zgo.at; connect-src 'self'"), connect);
		assert.deepEqual(check("default-src 'none'; script-src https://gc.zgo.at; connect-src https://example-site.goatcounter.com/count"), []);
		assert.deepEqual(check("frame-ancestors 'none'"), []);
		assertOnly(check('', "/*\n  Content-Security-Policy: script-src 'self'\n"), /^_headers: .*script-src/);
		assert.deepEqual(check('', "/*\n  X-Frame-Options: DENY\n/player/\n  Content-Security-Policy: script-src 'self'\n"), []);
	});

	test('refuses settings with no code, and a page with no head', () => {
		assert.throws(() => countSite(build(), SETTINGS), /count needs "goatcounter"/);
		assert.throws(() => countSite(build({ '404.html': '<title>Gone</title>' }), settings), /404\.html has no <\/head>/);
	});
});

// --- the shared frame ---

const FRAME = {
	name: 'Example',
	links: [{ label: 'How it works', href: '/#how' }, { label: 'Docs', href: '/docs' }],
	languages: { 'zh-CN': { home: '/zh-cn', links: [{ label: '指南', href: '/zh-cn/guide' }] } },
	github: 'https://github.com/acme/app',
	signIn: 'https://app.example.com/signin',
	email: 'hi@example.com',
	source: 'https://github.com/acme/site',
	sections: ['value', 'how']
};

/** The marks the site package's components write. */
const header = ({ home: to = '/', links = FRAME.links } = {}) => `<header data-site-header><a href="${to}" aria-label="Example" data-site-brand>Example</a>
${links.map(({ label, href }) => `<a href="${href}" data-site-link="${label}">${label}</a>`).join('')}
<a href="${FRAME.github}" data-site-github="row">GitHub</a><a href="${FRAME.signIn}" data-site-sign-in>Sign in</a>
<details><summary>Menu</summary>${links.map(({ label, href }) => `<a href="${href}" data-site-menu-link="${label}">${label}</a>`).join('')}<a href="${FRAME.github}" data-site-github="menu">GitHub</a></details></header>`;
const FOOTER = `<footer data-site-footer><a href="/docs" data-site-footer-link="docs">Docs</a><a href="/llms.txt" data-site-footer-link="llms">llms</a>
<a href="${FRAME.source}" data-site-footer-link="source">Source</a><a href="mailto:hi@example.com" data-site-footer-link="email">hi@example.com</a>
<time datetime="2026-12-27" data-site-updated>27 Dec 2026</time></footer>`;
const VIDEO = '<div data-site-video><details><summary><img src="/pic.webp" alt=""></summary><iframe src="/player"></iframe></details></div>';
const OG = `<meta property="og:type" content="website"/><meta property="og:site_name" content="Example"/><meta property="og:image:type" content="image/png"/>
<meta property="og:image:width" content="1200"/><meta property="og:image:height" content="630"/><meta name="twitter:image:alt" content="The logo"/>`;
const wayBack = (href) => `<nav><a href="${href}" data-site-way-back>Back</a></nav>`;
const framed = (path, body, own) => page(path, `${header(own)}<main>${body}</main>${FOOTER}`, OG);

const PAGES = ['/', '/docs', '/docs/security', '/guides/worker', '/zh-cn', '/zh-cn/guide'];
const FRAMED = {
	'index.html': framed('/', `<h1>Hi</h1>${VIDEO}<section aria-labelledby="value"><h2 id="value">Value</h2></section><section id="how" aria-labelledby="how-title"><h2 id="how-title">How</h2></section>`),
	'docs.html': framed('/docs', '<h1 id="start">Docs</h1>'),
	'docs/security.html': framed('/docs/security', `${wayBack('/docs')}<h1>Security</h1>`),
	'guides/worker.html': framed('/guides/worker', `${wayBack('/docs')}<h1>Worker</h1>`),
	'zh-cn.html': framed('/zh-cn', '<h1>你好</h1>', { home: '/zh-cn', links: FRAME.languages['zh-CN'].links }).replace('lang="en"', 'lang="zh-CN"'),
	'zh-cn/guide.html': framed('/zh-cn/guide', `${wayBack('/zh-cn')}<h1>指南</h1>`, { home: '/zh-cn', links: FRAME.languages['zh-CN'].links }).replace('lang="en"', 'lang="zh-CN"'),
	'player.html': '<!doctype html><title>Player</title><meta name="robots" content="noindex"><style>video{width:100%}</style><video src="/film.mp4"></video>',
	'player/index.html': null,
	'sitemap.xml': `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${PAGES.map((path) => `<url><loc>${ORIGIN}${path}</loc></url>`).join('')}</urlset>`
};
const frameProblems = (changes = {}, frame = {}) => problems({ ...FRAMED, ...changes }, { frame: { ...FRAME, ...frame } });
const changed = (file, from, to) => {
	assert.ok(FRAMED[file].includes(from), `${file} has ${from}`);
	return { [file]: FRAMED[file].replace(from, to) };
};

describe('the shared frame', () => {
	test('a site with the frame passes, and without the setting nothing asks for it', () => {
		assert.deepEqual(frameProblems(), []);
		assert.deepEqual(problems({}), []);
	});

	test('a page beside the docs navigation needs no way back, and one it has must be right', () => {
		const nav = '<nav aria-label="Docs" data-site-docs-nav><a href="/docs">Overview</a></nav>';
		assert.deepEqual(frameProblems(changed('docs/security.html', wayBack('/docs'), nav)), []);
		assert.deepEqual(frameProblems(changed('guides/worker.html', wayBack('/docs'), nav)), []);
		assert.deepEqual(frameProblems(changed('docs/security.html', wayBack('/docs'), nav + wayBack('/docs'))), []);
		assertOnly(frameProblems(changed('docs/security.html', wayBack('/docs'), nav + wayBack('/'))), /needs one way back, to \/docs, has \/$/);
	});

	test('the 404 page may go without the frame, and what it has must be right', () => {
		const notFound = (body) => ({ '404.html': GOOD['404.html'].replace('</body>', `${body}</body>`) });
		assert.deepEqual(frameProblems(notFound(header())), []);
		assertOnly(frameProblems(notFound(header().replace('href="/" ', 'href="/docs" '))), /^404\.html: the header's brand/);
	});

	for (const [what, change, ...patterns] of [
		['no header', changed('docs.html', 'data-site-header', ''), /^docs\.html: needs the shared header once, has it 0 times/],
		['another brand', changed('docs.html', 'aria-label="Example"', 'aria-label="Other"'), /brand must be "Example" and lead to \/, is "Other"/],
		['links in another order', { 'docs.html': framed('/docs', '<h1 id="start">Docs</h1>', { links: [...FRAME.links].reverse() }) }, /the header links Docs \/docs, How it works/, /the header's Menu links/],
		['a link missing from Menu', changed('docs.html', 'data-site-menu-link="Docs"', ''), /the header's Menu links How it works \/#how, not/],
		['the wrong Sign in', changed('docs.html', `${FRAME.signIn}" data-site-sign-in`, 'https://app.example.com/other" data-site-sign-in'), /Sign in in the header must lead to/],
		['no GitHub in Menu', changed('docs.html', 'data-site-github="menu"', ''), /GitHub in the header's Menu must lead to/],
		['no footer', changed('docs.html', 'data-site-footer>', '>'), /needs the shared footer once/],
		['two footers', changed('docs.html', '</main>', `</main>${FOOTER}`), /needs the shared footer once, has it 2 times/],
		['no email', changed('docs.html', 'data-site-footer-link="email"', ''), /the footer's email link must lead to mailto:hi@example\.com, has none/],
		['no date', changed('docs.html', 'datetime="2026-12-27"', 'datetime="2026-13-40"'), /needs one Updated date, has 2026-13-40/],
		['a legal page the footer leaves out', { 'privacy.html': framed('/privacy', '<h1>Privacy</h1>'), 'sitemap.xml': FRAMED['sitemap.xml'].replace('</urlset>', `<url><loc>${ORIGIN}/privacy</loc></url></urlset>`) }, ...Array(7).fill(/the footer's privacy link must lead to \/privacy, has none/)],
		['another site name', changed('docs.html', 'og:site_name" content="Example"', 'og:site_name" content="Other"'), /needs one og:site_name, "Example", has Other/],
		['a different picture text for X', changed('docs.html', 'twitter:image:alt" content="The logo"', 'twitter:image:alt" content="Else"'), /twitter:image:alt is not the og:image:alt/],
		['no way back', changed('docs/security.html', wayBack('/docs'), ''), /^docs\/security\.html: needs one way back, to \/docs, has none/],
		['a way back past the parent', changed('docs/security.html', wayBack('/docs'), wayBack('/')), /needs one way back, to \/docs, has \//],
		['a way back to the page itself', changed('guides/worker.html', wayBack('/docs'), wayBack('/guides/worker')), /needs one way back, to the page it belongs to/],
		[
			'a way back past the nearest parent',
			{
				'docs/security/keys.html': framed('/docs/security/keys', `${wayBack('/docs')}<h1>Keys</h1>`),
				'sitemap.xml': FRAMED['sitemap.xml'].replace('</urlset>', `<url><loc>${ORIGIN}/docs/security/keys</loc></url></urlset>`)
			},
			/^docs\/security\/keys\.html: needs one way back, to \/docs\/security, has \/docs$/
		],
		['a way back under the title', changed('docs/security.html', `${wayBack('/docs')}<h1>Security</h1>`, `<h1>Security</h1>${wayBack('/docs')}`), /the way back must be above the title/],
		['a section the ranking table does not have', changed('index.html', '<section id="how"', '<section id="faq"></section><section id="how"'), /the sections are value, faq, how, not value, how/],
		['a video frame with no video', { 'player.html': FRAMED['player.html'].replace(/<video.*<\/video>/, '') }, /the video's frame must hold a page of this site with a <video>/]
	]) {
		test(`it names ${what}`, () => assertOnly(frameProblems(change), ...patterns));
	}

	test('a site with no sign-in, GitHub or public source says so by leaving them out', () => {
		const list = frameProblems({}, { signIn: undefined, github: undefined, source: undefined });
		assert.equal(list.length, PAGES.length * 4);
		for (const problem of list) assert.match(problem, /must not be there/);
	});

	describe('_headers that stop the video', () => {
		const hash = `sha256-${createHash('sha256').update('video{width:100%}').digest('base64')}`;
		const strict = "/*\n  X-Frame-Options: DENY\n  Content-Security-Policy: default-src 'none'; frame-ancestors 'none'\n";
		const player = `/player\n  ! X-Frame-Options\n  ! Content-Security-Policy\n  X-Frame-Options: SAMEORIGIN\n  Content-Security-Policy: default-src 'none'; media-src 'self'; style-src '${hash}'; frame-ancestors 'self'\n`;

		test('each thing in the way is named', () => {
			assertOnly(
				frameProblems({ _headers: strict }),
				/\/player needs X-Frame-Options: SAMEORIGIN/,
				/\/player needs frame-ancestors 'self'/,
				/the page's content security policy needs frame-src 'self'/,
				/\/player needs media-src 'self'/,
				/\/player needs style-src 'sha256-/
			);
		});

		test('a rule for the player and frame-src on the page let it play', () => {
			assert.deepEqual(frameProblems({ _headers: strict.replace("'none'; frame-anc", "'none'; frame-src 'self'; frame-anc") + player }), []);
		});

		test("'unsafe-inline' does not help beside another hash", () => {
			const open = strict.replace("'none'; frame-anc", "'none'; frame-src 'self'; frame-anc");
			const styles = (value) => ({ _headers: open + player.replace(`'${hash}'`, value) });
			assert.deepEqual(frameProblems(styles("'unsafe-inline'")), []);
			assertOnly(frameProblems(styles("'unsafe-inline' 'sha256-other'")), /_headers: .* \/player needs style-src 'sha256-/);
		});

		test('a policy in the page itself or in the player is read too', () => {
			const meta = (policy) => `<meta http-equiv="Content-Security-Policy" content="${policy}">`;
			const home = (policy) => changed('index.html', '<head>', `<head>${meta(policy)}`);
			const film = (policy) => changed('player.html', '<style>', `${meta(policy)}<style>`);
			assertOnly(frameProblems(home("frame-src 'none'")), /^index\.html: the video can't play: the page's content security policy needs frame-src 'self'/);
			assertOnly(frameProblems(film("default-src 'none'")), /the video can't play: \/player needs media-src 'self'/, /the video can't play: \/player needs style-src 'sha256-/);
			assert.deepEqual(frameProblems({ ...home("default-src 'self'"), ...film(`default-src 'none'; media-src 'self'; style-src '${hash}'`) }), []);
			// Only a header can hold frame-ancestors; browsers skip it here.
			assert.deepEqual(frameProblems(film("frame-ancestors 'none'")), []);
		});

		test("the video's own script must be let through, or it counts nothing", () => {
			const tag = '<script src="/count.js" defer=""></script>';
			const open = strict.replace("'none'; frame-anc", "'none'; frame-src 'self'; frame-anc");
			const check = (policy, pages = ['player.html'], where = 'player.html') =>
				problems({ ...FRAMED, 'count.js': '1', ...changed(where, '<title>', `${tag}<title>`), _headers: open + player.replace("media-src 'self'", `media-src 'self'${policy}`) }, { frame: FRAME, scripts: [...SETTINGS.scripts, { tag, pages }] });
			assertOnly(check(''), /^index\.html: _headers: the video on index\.html can't be counted: \/player needs script-src 'self'$/);
			for (const allowed of ["'self'", `${ORIGIN}/count.js`]) assert.deepEqual(check(`; script-src ${allowed}`), []);
			assertOnly(check("; script-src 'self'", ['player.html'], 'docs.html'), /docs\.html: a script that is not in "scripts"/, /player\.html: has .* 0 times/);
		});

		test('a rule for a preview host does not count', () => {
			assert.deepEqual(frameProblems({ _headers: 'https://:project.pages.dev/*\n  X-Frame-Options: DENY\n' }), []);
		});
	});

	for (const [what, frame, pattern] of [
		['an unknown key', { ...FRAME, colour: 'red' }, /unknown "colour" in "frame"/],
		['no name', { ...FRAME, name: '' }, /needs "name"/],
		['no links', { ...FRAME, links: [] }, /needs "links"/],
		['an address for an email', { ...FRAME, email: 'mailto:hi@example.com' }, /needs "email"/],
		['a path for Sign in', { ...FRAME, signIn: '/signin' }, /"signIn" in "frame" must be a whole address/],
		['a language without links', { ...FRAME, languages: { fr: { home: '/fr' } } }, /needs "home" and "links" for fr/],
		['no sections', { ...FRAME, sections: [] }, /"sections" in "frame" must list ids/],
		['no object', null, /"frame" must be an object/]
	]) {
		test(`settings with ${what} are refused`, () => assert.throws(() => problems({}, { frame }), pattern));
	}
});

// --- the visitors' chat ---

const CHAT = 'https://ask.example.com/ask';
const chatButton = (src = `${CHAT}?lang=en`) => `<div data-site-chat><button type="button" popovertarget="chat">Ask</button><a href="${src}">Ask</a>
<div id="chat" popover="auto"><button type="button" popovertarget="chat" popovertargetaction="hide">Close</button>
<iframe src="${src}" title="Ask about Example" loading="lazy" sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-popups-to-escape-sandbox" allow="" referrerpolicy="strict-origin"></iframe></div></div>`;
const chatProblems = (body, files = {}, chat = CHAT) => problems({ ...home(body), ...files }, { chat });

describe("the visitors' chat", () => {
	test('a page with the button passes, and one without it needs none', () => {
		assert.deepEqual(chatProblems(chatButton()), []);
		assert.deepEqual(chatProblems(chatButton(CHAT)), []);
		assert.deepEqual(chatProblems(chatButton('https://ask.example.com/en'), {}, 'https://ask.example.com'), []);
		assert.deepEqual(chatProblems(chatButton().replace('allow=""', 'allow="microphone"')), []);
		assert.deepEqual(chatProblems(''), []);
	});

	test('without the setting the button fails, and says what to set', () => {
		const list = problems(home(chatButton(CHAT)));
		assert.ok(list.some((line) => /^index\.html: has the chat button: put the address of the page it opens in "chat"$/.test(line)), list.join('\n'));
		assert.ok(list.some((line) => /<iframe src="https:\/\/ask\.example\.com\/ask"> loads from another site/.test(line)), list.join('\n'));
	});

	test('no other frame, picture or script may load from there', () => {
		assertOnly(chatProblems(`<iframe src="${CHAT}"></iframe>`), /loads from another site/);
		assertOnly(chatProblems(`<iframe src="${CHAT}"></iframe>${chatButton()}`), /loads from another site/);
		assertOnly(chatProblems(`${chatButton()}<iframe src="${CHAT}"></iframe>`), /loads from another site/);
		assertOnly(chatProblems(`${chatButton()}<img src="${CHAT}/a.png" alt="">`), /<img src=.* loads from another site/);
	});

	test('the frame may hold no other address', () => {
		for (const other of ['https://ask.example.com.evil.net/ask', 'https://ask.example.com/asking', 'http://ask.example.com/ask']) {
			const list = chatProblems(chatButton(other));
			assert.ok(list.some((line) => line.includes(`the chat's frame must hold ${CHAT}, has ${other}`)), list.join('\n'));
			assert.ok(list.some((line) => line.includes('loads from another site')), list.join('\n'));
		}
	});

	for (const [what, from, to, pattern] of [
		['a button for another panel', 'popovertarget="chat">Ask', 'popovertarget="other">Ask', /no button opens the chat's panel/],
		['no Close', 'popovertargetaction="hide"', '', /panel has no Close button/],
		['a link that leads elsewhere', `<a href="${CHAT}?lang=en"`, '<a href="/docs"', /needs a plain link to https:\/\/ask\.example\.com\/ask\?lang=en/],
		['a frame that loads with the page', 'loading="lazy"', '', /needs loading="lazy"/],
		['a frame with no title', 'title="Ask about Example"', 'title=" "', /needs a title/],
		['no sandbox', /sandbox="[^"]*"/, '', /needs the sandbox that SiteChat writes, has none/],
		['a sandbox that lets the chat move the tab', 'allow-forms', 'allow-top-navigation', /needs the sandbox that SiteChat writes, has allow-top-navigation/],
		['a button that only closes the panel', 'popovertarget="chat">Ask', 'popovertarget="chat" popovertargetaction="hide">Ask', /no button opens the chat's panel/],
		['a sandbox that says it in capitals', 'allow-forms', 'ALLOW-TOP-NAVIGATION', /needs the sandbox that SiteChat writes, has allow-top-navigation/],
		['a frame that may use the camera', 'allow=""', 'allow="camera"', /needs an empty allow, or "microphone" alone, has camera/],
		['a frame that may use the microphone and more', 'allow=""', 'allow="microphone; camera"', /needs an empty allow, or "microphone" alone, has microphone; camera/],
		['a frame that lets any page use the microphone', 'allow=""', 'allow="microphone *"', /needs an empty allow, or "microphone" alone/],
		['a frame that may fill the screen', 'allow=""', 'allow="" allowfullscreen', /may not fill the screen/],
		['a frame that says nothing of the referrer', ' referrerpolicy="strict-origin"', '', /needs referrerpolicy="strict-origin"/],
		['a frame that tells the chat the page', '"strict-origin"', '"unsafe-url"', /needs referrerpolicy="strict-origin"/]
	]) {
		test(`it names ${what}`, () => {
			const body = chatButton().replace(from, to);
			assert.notEqual(body, chatButton());
			assertOnly(chatProblems(body), pattern);
		});
	}

	test('a panel with no id fails, since no button can open or close it', () => {
		const body = chatButton().replace(' id="chat"', '').replaceAll(' popovertarget="chat"', '');
		assertOnly(chatProblems(body), /no button opens the chat's panel/, /panel has no Close button/);
	});

	test('<base> may not send the page\'s addresses to the chat', () => {
		for (const base of [`${CHAT}/`, 'https://ask.example.com/ask/deeper/']) {
			const list = chatProblems(`<base href="${base}">`);
			assert.ok(list.some((line) => /<base> moves every link/.test(line)), list.join('\n'));
		}
	});

	test('two buttons on one page fail', () => {
		const list = chatProblems(chatButton() + chatButton());
		assert.ok(list.some((line) => /needs the chat button once, has it 2 times/.test(line)), list.join('\n'));
	});

	test('a content security policy must let the frame in, and the message has what to add', () => {
		const check = (policy) => chatProblems(chatButton(), { _headers: `/*\n  Content-Security-Policy: ${policy}\n` });
		const refused = /^index\.html: _headers: .*needs frame-src https:\/\/ask\.example\.com\/ask$/;
		for (const policy of ["default-src 'none'", "frame-src 'self'", "default-src *; child-src 'self'", `frame-src ${CHAT}/`, 'frame-src https://ask.example.com.evil.net']) assertOnly(check(policy), refused);
		for (const policy of [`default-src 'none'; frame-src ${CHAT}`, 'frame-src https://ask.example.com', 'child-src https:', "frame-ancestors 'none'"]) assert.deepEqual(check(policy), []);
		const inPage = (policy) => chatProblems(`<meta http-equiv="Content-Security-Policy" content="${policy}">${chatButton()}`);
		assertOnly(inPage("frame-src 'none'"), /^index\.html: the chat can't open: .*needs frame-src/);
		assert.deepEqual(inPage(`frame-src ${CHAT}`), []);
	});

	for (const chat of ['http://ask.example.com/ask', 'ask.example.com', `${CHAT}?lang=en`, `${CHAT}#top`, 'https://me@ask.example.com/ask', 'https://ask.example.com/a/../ask', null]) {
		test(`the setting ${chat} is refused`, () => assert.throws(() => problems({}, { chat }), /"chat" must be the chat page's whole address/));
	}
	test("the setting may not be the site's own origin", () => {
		assert.throws(() => problems({}, { chat: `${ORIGIN}/ask` }), /"chat" must be on another origin than the site/);
	});
});

// Installed as a site installs it: packed, unpacked into node_modules, started through its bin.
describe('the packed command', () => {
	const site = join(tmp, 'installed');
	mkdirSync(site);
	writeFileSync(join(site, 'package.json'), '{"private":true,"type":"module"}');
	const [{ filename }] = JSON.parse(execFileSync('npm', ['pack', '--json', '--pack-destination', site], { cwd: here, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }));
	execFileSync('npm', ['install', '--offline', '--no-audit', '--no-fund', `./${filename}`], { cwd: site, stdio: 'pipe' });
	const run = (...args) => spawnSync(join(site, 'node_modules/.bin/site-check'), args, { cwd: site, encoding: 'utf8' });
	const config = (settings) => writeFileSync(join(site, 'site-check.config.mjs'), `export default ${JSON.stringify(settings)};`);

	test('says what passed and exits 0; names each problem and exits 1', () => {
		config(SETTINGS);
		const good = run('--dir', build());
		assert.equal(good.status, 0, good.stderr);
		assert.match(good.stdout, /2 pages in .* pass/);
		const bad = run('--dir', build(home('<a href="/gone">x</a>')));
		assert.equal(bad.status, 1);
		assert.match(bad.stderr, /nothing is built at \/gone[\s\S]*1 problem\(s\)/);
	});

	test('prunes', () => {
		config(SETTINGS);
		const dir = build({ 'a.js': '1' });
		const { status, stdout } = run('prune', '--dir', dir);
		assert.equal(status, 0);
		assert.match(stdout, /deleted 1 files/);
		assert.equal(existsSync(join(dir, 'a.js')), false);
	});

	test('counts', () => {
		config({ ...SETTINGS, goatcounter: 'example-site' });
		const dir = build();
		assert.match(run('--dir', dir).stderr, /0 times, not once \(run "site-check count" after the build\)/);
		const { status, stdout } = run('count', '--dir', dir);
		assert.equal(status, 0);
		assert.match(stdout, /3 pages in .* count visits at example-site\.goatcounter\.com/);
		assert.equal(run('--dir', dir).status, 0);
	});

	test('exits 1 when it could not check: no build, no settings, an unknown word', () => {
		config(SETTINGS);
		assert.match(run().stderr, /no built site in build/);
		assert.equal(run().status, 1);
		assert.equal(run('--config', 'none.mjs').status, 1);
		assert.match(run('prone').stderr, /usage/);
		assert.equal(run('prone').status, 1);
	});
});
