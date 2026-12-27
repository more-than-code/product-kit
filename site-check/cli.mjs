#!/usr/bin/env node
// site-check [prune | count] [--dir build] [--config site-check.config.mjs]
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';
import { checkSite, countSite, pruneSite } from './index.mjs';

const USAGE = 'usage: site-check [prune | count] [--dir build] [--config site-check.config.mjs]';

try {
	const { values, positionals } = parseArgs({
		allowPositionals: true,
		options: {
			dir: { type: 'string', default: 'build' },
			config: { type: 'string', default: 'site-check.config.mjs' }
		}
	});
	if (positionals.length > 1 || !['prune', 'count', undefined].includes(positionals[0])) throw new Error(USAGE);
	const { default: settings } = await import(pathToFileURL(resolve(values.config)).href);
	if (positionals[0] === 'prune') {
		const deleted = pruneSite(values.dir, settings);
		console.log(`site-check prune: deleted ${deleted.length} files of browser code from ${values.dir}`);
	} else if (positionals[0] === 'count') {
		const pages = countSite(values.dir, settings);
		console.log(`site-check count: ${pages.length} pages in ${values.dir} count visits at ${settings.goatcounter}.goatcounter.com`);
	} else {
		const { problems, pages } = checkSite(values.dir, settings);
		for (const problem of problems) console.error(problem);
		if (problems.length > 0) {
			console.error(`site-check: ${problems.length} problem(s) in ${values.dir}`);
			process.exitCode = 1;
		} else {
			console.log(`site-check: ${pages.length} pages in ${values.dir} pass (scripts, addresses, links, previews, ${settings.frame === undefined ? '' : 'frame, '}crawler files)`);
		}
	}
} catch (error) {
	console.error(`site-check: ${error.message}`);
	process.exitCode = 1;
}
