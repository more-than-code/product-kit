// Shared XSS corpus for the Markdown view's tests (Product Kit qceh).
export const XSS = [
	"<script>alert(1)</script>",
	"<img src=x onerror=alert(1)>",
	'<a href="javascript:alert(1)">x</a>',
	"[x](javascript:alert(1))",
	"[x](JaVaScRiPt:alert(1))",
	"[x](java\tscript:alert(1))",
	"[x](java\u0000script:alert(1))",
	"[x](  javascript:alert(1))",
	"[x](&#106;avascript:alert(1))",
	"[x](vbscript:msgbox(1))",
	"[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)",
	"![x](javascript:alert(1))",
	"![x](data:image/svg+xml,<svg onload=alert(1)>)",
	'[x](https://ok.example "a\\" onmouseover=\\"alert(1))',
	"[[inner](https://a.example)](https://b.example)",
	"[![shot](https://img.example/a.png)](https://page.example)",
	"| a | b |\n|---|---|\n| <script>alert(1)</script> | <img src=x onerror=alert(1)> |",
	"# <img src=x onerror=alert(1)> title",
	"<svg><script>alert(1)</script></svg>",
	"<iframe src=https://evil.example></iframe>",
	"<style>body{display:none}</style>",
	"<form action=https://evil.example><input name=p></form>",
	"<details open ontoggle=alert(1)>",
	"`<script>alert(1)</script>`",
	"```\n<script>alert(1)</script>\n```",
	"<https://ok.example/\" onmouseover=\"alert(1)>",
	"<javascript:alert(1)>",
	"[x]: javascript:alert(1)\n\n[link][x]",
];

/** True when the HTML would run nothing: no active tag, no handler, no script address. */
export function inertProblems(html: string): string[] {
	const problems: string[] = [];
	if (/<(script|iframe|object|embed|svg|math|style|form|input|textarea|select|base|meta|link)\b/i.test(html)) problems.push("active tag");
	for (const tag of html.match(/<[a-z][^>]*>/gi) ?? []) {
		if (/\son[a-z]+\s*=/i.test(tag)) problems.push(`handler in ${tag}`);
		const raw = /\s(?:href|src)="([^"]*)"/i.exec(tag)?.[1];
		if (raw === undefined) continue;
		// The address as the browser reads it: entities decoded, tabs and newlines dropped.
		const url = raw
			.replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(Number(n)))
			.replace(/&quot;/g, '"')
			.replace(/&#39;/g, "'")
			.replace(/&lt;/g, "<")
			.replace(/&gt;/g, ">")
			.replace(/&amp;/g, "&")
			.replace(/[\t\n\r]/g, "");
		const scheme = /^\s*([a-z][a-z0-9+.-]*):/i.exec(url)?.[1]?.toLowerCase();
		if (scheme && !["http", "https", "mailto", "tel"].includes(scheme)) problems.push(`address in ${tag}`);
	}
	return problems;
}
