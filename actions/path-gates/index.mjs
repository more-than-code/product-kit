// path-gates: picks the checks a required CI job runs from the changed paths (Skill Forge skill
// `ci-gates`, core rule `gates`). Lifted from skill-forge's .github/scripts/path-gates.mjs
// (more-than-code/skill-forge PR 196, Apache-2.0), with `except` globs per group, the map read from
// the base commit, a GitHub Action interface and a coverage mode.
//
// The map (.github/path-gates.json by default) lists groups. Each group names the files it covers
// (`paths`, minus `except`; `json` for a JSON file whose differences lie under listed key paths) and
// the checks it may skip (`skip`). A check is skipped only when every changed file is in a group that
// may skip it. A file in no group, an empty diff, a missing base or map, or any error runs every check.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export function globToRegExp(glob) {
  let source = '';
  for (let i = 0; i < glob.length; i += 1) {
    const c = glob[i];
    if (c === '*' && glob[i + 1] === '*') {
      i += 1;
      if (glob[i + 1] === '/') { i += 1; source += '(?:.*/)?'; } else source += '.*';
    } else if (c === '*') source += '[^/]*';
    else if (c === '?') source += '[^/]';
    else source += c.replace(/[.+^${}()|[\]\\]/g, '\\$&');
  }
  return new RegExp(`^${source}$`);
}

const matchesAny = (globs, file) => (globs || []).some((glob) => globToRegExp(glob).test(file));

const isObject = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);

// Key paths (arrays of keys) where two JSON values differ, down to the first non-object.
export function jsonDiffPaths(before, after, prefix = []) {
  if (JSON.stringify(before) === JSON.stringify(after)) return [];
  if (!isObject(before) || !isObject(after)) return [prefix];
  const keys = new Set([...Object.keys(before), ...Object.keys(after)]);
  return [...keys].flatMap((key) => jsonDiffPaths(before[key], after[key], [...prefix, key]));
}

const keyMatches = (pattern, key) => (pattern.endsWith('*') ? key.startsWith(pattern.slice(0, -1)) : key === pattern);

// True when every difference lies under one of the allowed key paths.
export function jsonWithin(before, after, allowed) {
  return jsonDiffPaths(before, after).every((diff) =>
    allowed.some((keys) => keys.length <= diff.length && keys.every((pattern, i) => keyMatches(pattern, diff[i]))));
}

// True when the group's paths cover the file: a `paths` glob matches it and no `except` glob does.
export function covers(group, file) {
  return matchesAny(group.paths, file) && !matchesAny(group.except, file);
}

// files: changed paths; readJson(file, side) returns the parsed file at 'base' or 'head' (undefined if absent).
export function classify(map, files, readJson) {
  const groups = map.groups || [];
  const groupsOf = {};
  for (const file of files) {
    groupsOf[file] = groups.filter((group) => {
      if (covers(group, file)) return true;
      const allowed = group.json?.[file];
      if (!allowed) return false;
      try {
        return jsonWithin(readJson(file, 'base') ?? {}, readJson(file, 'head') ?? {}, allowed);
      } catch {
        return false;
      }
    }).map((group) => group.name);
  }
  const everyFileIn = files.length > 0 && files.every((file) => groupsOf[file].length > 0);
  const skip = everyFileIn
    ? [...new Set(groups.flatMap((group) => group.skip || []))].filter((check) =>
      files.every((file) => groups.some((group) => groupsOf[file].includes(group.name) && (group.skip || []).includes(check)))).sort()
    : [];
  return { groupsOf, skip };
}

// Problems with a map against the tracked files: a file in no group, a glob that matches nothing,
// a JSON rule for a file that is not tracked, or a malformed group. Empty when the map is sound.
export function coverageProblems(map, tracked) {
  const problems = [];
  const groups = Array.isArray(map?.groups) ? map.groups : [];
  if (groups.length === 0) problems.push('the map has no groups');
  const names = new Set();
  for (const group of groups) {
    if (typeof group.name !== 'string' || group.name === '') problems.push('a group has no name');
    else if (names.has(group.name)) problems.push(`group ${group.name} is named twice`);
    names.add(group.name);
    if (!Array.isArray(group.skip)) problems.push(`group ${group.name} has no skip list (use [] to skip nothing)`);
    for (const key of ['paths', 'except']) {
      for (const glob of group[key] || []) {
        if (!tracked.some((file) => globToRegExp(glob).test(file))) problems.push(`group ${group.name}: ${key} glob ${glob} matches no tracked file`);
      }
    }
    for (const file of Object.keys(group.json || {})) {
      if (!tracked.includes(file)) problems.push(`group ${group.name}: json rule for ${file}, which is not tracked`);
    }
  }
  // An optional list of every check: a skip naming anything else is a typo that would never skip.
  if (map?.checks !== undefined) {
    if (!Array.isArray(map.checks) || map.checks.length === 0) problems.push('checks, when present, lists every check');
    else {
      for (const group of groups) {
        for (const check of group.skip || []) {
          if (!map.checks.includes(check)) problems.push(`group ${group.name} skips ${check}, which is not in checks`);
        }
      }
    }
  }
  const skipKey = (group) => JSON.stringify([...(group.skip || [])].sort());
  for (const file of tracked) {
    const inGroups = groups.filter((group) => covers(group, file) || Object.hasOwn(group.json || {}, file));
    if (inGroups.length === 0) problems.push(`${file} is in no group`);
    // A file in groups with different skips would skip what each allows together: say which one it
    // belongs to with `except`.
    else if (new Set(inGroups.map(skipKey)).size > 1) problems.push(`${file} is in groups with different skips: ${inGroups.map((group) => group.name).join(', ')}`);
  }
  return problems;
}

const SAFE_REF = /^[A-Za-z0-9_][A-Za-z0-9._/~^-]*$/;
const SAFE_PATH = /^(?!.*\.\.)[A-Za-z0-9_.][A-Za-z0-9._/-]*$/;

function git(args, cwd) {
  return execFileSync('git', args, { cwd, encoding: 'utf8', maxBuffer: 1 << 28, stdio: ['ignore', 'pipe', 'pipe'] });
}

// Changed paths in a local checkout: committed since the merge base with base, staged, unstaged
// and untracked, so a branch can be checked before it is pushed.
export function localChangedFiles(base, cwd) {
  const mergeBase = git(['merge-base', base, 'HEAD'], cwd).trim();
  const diff = git(['diff', '--name-only', '--no-renames', '--no-ext-diff', mergeBase], cwd);
  const untracked = git(['ls-files', '--others', '--exclude-standard'], cwd);
  return [...new Set(`${diff}\n${untracked}`.split('\n').filter(Boolean))];
}

// Changed paths between base and HEAD. --no-renames lists a moved file under both its old and new
// path, so moving a file out of a group still counts the path it left.
export function changedFiles(base, cwd) {
  return git(['diff', '--name-only', '--no-renames', '--no-ext-diff', `${base}...HEAD`], cwd).split('\n').filter(Boolean);
}

// The decision for one check. Never throws: any error runs the check. log receives one line at a time.
export function decide({ cwd, check, base, mapPath, log = () => {} }) {
  try {
    if (!base) throw new Error('no base to diff against');
    // Both reach git as arguments: refuse anything git could read as an option.
    if (!SAFE_REF.test(base)) throw new Error('the base is not a plain ref');
    if (!SAFE_PATH.test(mapPath)) throw new Error('the map path is not a plain relative path');
    // The map comes from the base, so a change cannot loosen its own gate; a new map takes effect
    // once it has merged.
    const map = JSON.parse(git(['show', `${base}:${mapPath}`], cwd));
    const mergeBase = git(['merge-base', base, 'HEAD'], cwd).trim();
    const files = changedFiles(mergeBase, cwd);
    const readJson = (file, side) => {
      try {
        return JSON.parse(side === 'base' ? git(['show', `${mergeBase}:${file}`], cwd) : fs.readFileSync(path.join(cwd, file), 'utf8'));
      } catch (error) {
        const text = String(error.stderr || error.message);
        if (side === 'base' ? /does not exist|exists on disk/.test(text) : error.code === 'ENOENT') return undefined;
        throw error;
      }
    };
    const { groupsOf, skip } = classify(map, files, readJson);
    for (const file of files) log(`${file}: ${groupsOf[file].join(', ') || '(no group: run every check)'}`);
    if (files.length === 0) log('empty diff: run every check');
    log(`skippable: ${skip.join(', ') || 'nothing'}`);
    return { run: !check || !skip.includes(check), skip };
  } catch (error) {
    log(`path-gates: ${String(error.message).split('\n')[0]}; running every check`);
    return { run: true, skip: [] };
  }
}

function setOutput(name, value) {
  const file = process.env.GITHUB_OUTPUT;
  if (file) fs.appendFileSync(file, `${name}=${value}\n`);
}

// Outside GitHub Actions: `node index.mjs [base] [map]` prints each changed file's groups and the
// checks this branch may skip, the working tree and untracked files included (base: origin/dev).
function local(argv) {
  const cwd = git(['rev-parse', '--show-toplevel'], process.cwd()).trim();
  const base = argv[0] || 'origin/dev';
  const mapPath = argv[1] || '.github/path-gates.json';
  try {
    if (!SAFE_REF.test(base) || !SAFE_PATH.test(mapPath)) throw new Error('base or map path is not plain');
    const map = JSON.parse(fs.readFileSync(path.join(cwd, mapPath), 'utf8'));
    const files = localChangedFiles(base, cwd);
    const readJson = (file, side) => {
      try {
        return JSON.parse(side === 'base' ? git(['show', `${git(['merge-base', base, 'HEAD'], cwd).trim()}:${file}`], cwd) : fs.readFileSync(path.join(cwd, file), 'utf8'));
      } catch {
        return undefined;
      }
    };
    const { groupsOf, skip } = classify(map, files, readJson);
    for (const file of files) console.log(`${file}: ${groupsOf[file].join(', ') || '(no group: run every check)'}`);
    if (files.length === 0) console.log('no changed files: run every check');
    const all = Array.isArray(map.checks) ? map.checks : [...new Set((map.groups || []).flatMap((group) => group.skip || []))];
    console.log(`run: ${all.filter((check) => !skip.includes(check)).join(' ') || '(every check)'}`);
    console.log(`skip: ${skip.join(' ') || 'nothing'}`);
  } catch (error) {
    console.log(`path-gates: ${String(error.message).split('\n')[0]}; run every check`);
    process.exitCode = 1;
  }
}

function main() {
  if (!process.env.GITHUB_ACTIONS) {
    local(process.argv.slice(2));
    return;
  }
  const input = (name) => (process.env[`INPUT_${name.toUpperCase()}`] || '').trim();
  const cwd = process.env.GITHUB_WORKSPACE || process.cwd();
  const mapPath = input('map') || '.github/path-gates.json';
  if (input('coverage') === 'true') {
    let problems;
    try {
      const map = JSON.parse(fs.readFileSync(path.join(cwd, mapPath), 'utf8'));
      problems = coverageProblems(map, git(['ls-files'], cwd).split('\n').filter(Boolean));
    } catch (error) {
      problems = [`cannot read ${mapPath}: ${error.message}`];
    }
    for (const problem of problems) console.log(`::error::${problem}`);
    if (problems.length > 0) process.exit(1);
    console.log(`${mapPath}: every tracked file is in a group, and every glob matches a tracked file`);
    return;
  }
  const check = input('check');
  let base = input('base');
  if (!base && process.env.GITHUB_BASE_REF) base = `origin/${process.env.GITHUB_BASE_REF}`;
  const { run, skip } = decide({ cwd, check, base, mapPath, log: (line) => console.log(line) });
  console.log(check ? `${check}: ${run ? 'run' : 'skip'}` : 'no check named: run');
  setOutput('run', String(run));
  setOutput('skip', JSON.stringify(skip));
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
