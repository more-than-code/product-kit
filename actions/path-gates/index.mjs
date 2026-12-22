// path-gates: picks the checks a required CI job runs from the changed paths (Skill Forge skill
// `ci-gates`, core rule `gates`). Lifted from skill-forge's .github/scripts/path-gates.mjs
// (more-than-code/skill-forge PR 196, Apache-2.0), with `except` globs per group, the map read from
// the base commit, a GitHub Action interface and a coverage mode.
//
// The map (.github/path-gates.json by default) lists groups. Each group names the files it covers
// (`paths`, minus `except`; `json` for a JSON file whose differences lie under listed key paths) and
// the checks it may skip (`skip`). A check is skipped only when every changed file is in a group that
// may skip it. A file in no group, an empty diff, a missing base or map, or any error runs every check.
//
// `node index.mjs run [base]` runs the selected checks on a machine, before a merge into dev, from the
// map's `commands`. This file stays self-contained (Node only): products fetch it alone, at their pin.
import { execFileSync, spawnSync } from 'node:child_process';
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

// A check's commands as a list: one string is one command.
const commandList = (value) => (Array.isArray(value) ? value : [value]);

// Every check the map names: `checks` when present, else the checks with a command.
const checkNames = (map) => (Array.isArray(map.checks) ? map.checks : Object.keys(map.commands || {}));

// Problems with the optional `commands`: every check has at least one, so `run` never leaves a check
// out in silence.
function commandProblems(map, groups) {
  if (!isObject(map.commands)) return ['commands, when present, gives each check its command'];
  const problems = [];
  const names = new Set([...checkNames(map), ...groups.flatMap((group) => group.skip || [])]);
  for (const name of names) {
    if (!Object.hasOwn(map.commands, name)) problems.push(`check ${name} has no command`);
  }
  for (const [name, value] of Object.entries(map.commands)) {
    if (!names.has(name)) problems.push(`commands names ${name}, which is not in checks`);
    const list = commandList(value);
    if (list.length === 0 || list.some((command) => typeof command !== 'string' || command.trim() === '')) problems.push(`check ${name} has an empty command`);
  }
  return problems;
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
  if (map?.commands !== undefined) problems.push(...commandProblems(map, groups));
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
// changed lists the changed paths since a commit: what is committed (CI), or the working tree too.
export function decide({ cwd, check, base, mapPath, log = () => {}, changed = changedFiles }) {
  try {
    if (!base) throw new Error('no base to diff against');
    // Both reach git as arguments: refuse anything git could read as an option.
    if (!SAFE_REF.test(base)) throw new Error('the base is not a plain ref');
    if (!SAFE_PATH.test(mapPath)) throw new Error('the map path is not a plain relative path');
    // The map comes from the base, so a change cannot loosen its own gate; a new map takes effect
    // once it has merged.
    const map = JSON.parse(git(['show', `${base}:${mapPath}`], cwd));
    const mergeBase = git(['merge-base', base, 'HEAD'], cwd).trim();
    const files = changed(mergeBase, cwd);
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
    return { run: true, skip: [], error: true };
  }
}

function setOutput(name, value) {
  const file = process.env.GITHUB_OUTPUT;
  if (file) fs.appendFileSync(file, `${name}=${value}\n`);
}

const repoRoot = () => git(['rev-parse', '--show-toplevel'], process.cwd()).trim();

const readMap = (cwd, mapPath) => JSON.parse(fs.readFileSync(path.join(cwd, mapPath), 'utf8'));

const trackedFiles = (cwd) => git(['ls-files', '-z'], cwd).split('\0').filter(Boolean);

// Outside GitHub Actions: `node index.mjs [base] [map]` prints each changed file's groups and the
// checks this branch may skip, the working tree and untracked files included (base: origin/dev). The
// map comes from the base, as in CI.
function local(argv) {
  const base = argv[0] || 'origin/dev';
  const mapPath = argv[1] || '.github/path-gates.json';
  try {
    const cwd = repoRoot();
    const { skip, error } = decide({ cwd, base, mapPath, changed: localChangedFiles, log: (line) => console.log(line) });
    if (error) {
      process.exitCode = 1;
      return;
    }
    const map = readMap(cwd, mapPath);
    const all = map.checks || map.commands ? checkNames(map) : [...new Set((map.groups || []).flatMap((group) => group.skip || []))];
    console.log(`run: ${all.filter((name) => !skip.includes(name)).join(' ') || '(every check)'}`);
    console.log(`skip: ${skip.join(' ') || 'nothing'}`);
  } catch (error) {
    console.log(`path-gates: ${String(error.message).split('\n')[0]}; run every check`);
    process.exitCode = 1;
  }
}

// `node index.mjs run [--accept-commands] [base] [map]`: the gates before a merge into dev. Refuses a branch without the
// latest base merged in, checks the map's coverage, picks the checks as CI does (map from the base)
// and runs each selected check's commands from the repository root, stopping at the first failure.
// The commands come from the branch, so they can change together with the code they run. A branch must
// not loosen its own gate that way: a command that differs from the base's (changed, added or removed)
// stops the run before anything runs, unless whoever runs it has read the difference and passes
// --accept-commands; the table then says so. Returns the exit code.
export function runGates({ cwd, base, mapPath, acceptCommands = false, log = console.log }) {
  let map;
  let baseCommands;
  try {
    if (!SAFE_REF.test(base) || !SAFE_PATH.test(mapPath)) throw new Error('the base or map path is not plain');
    git(['rev-parse', '--verify', '--quiet', `${base}^{commit}`], cwd);
    map = readMap(cwd, mapPath);
    if (!isObject(map.commands)) throw new Error(`${mapPath} has no commands`);
    const problems = coverageProblems(map, trackedFiles(cwd));
    for (const problem of problems) log(`path map: ${problem}`);
    if (problems.length > 0) return 1;
  } catch (error) {
    log(`path-gates: ${String(error.message).split('\n')[0]}`);
    return 1;
  }
  try {
    git(['merge-base', '--is-ancestor', base, 'HEAD'], cwd);
  } catch {
    log(`path-gates: ${base} is not merged into this branch: merge it first, then run the gates`);
    return 1;
  }
  try {
    baseCommands = JSON.parse(git(['show', `${base}:${mapPath}`], cwd)).commands;
  } catch {
    baseCommands = undefined;
  }
  const { skip } = decide({ cwd, base, mapPath, changed: localChangedFiles, log });
  const names = [...new Set([...Object.keys(baseCommands || {}), ...Object.keys(map.commands)])];
  const show = (value) => (value === undefined ? '(none)' : commandList(value).join('\n    '));
  const differing = names.filter((name) => JSON.stringify(baseCommands?.[name]) !== JSON.stringify(map.commands[name]));
  for (const name of differing) {
    log(`review: the command of ${name} is not the one on ${base}\n  ${base}:\n    ${show(baseCommands?.[name])}\n  this branch:\n    ${show(map.commands[name])}`);
  }
  if (differing.length > 0 && !acceptCommands) {
    log('path-gates: nothing ran. Read the differences above; to run this branch\'s commands, add --accept-commands');
    return 1;
  }
  const results = differing.filter((name) => !Object.hasOwn(map.commands, name)).map((name) => [name, 'removed by this branch, accepted']);
  let failed = false;
  for (const name of checkNames(map)) {
    if (skip.includes(name)) {
      results.push([name, 'skipped by the path map']);
      continue;
    }
    if (failed) {
      results.push([name, 'not run']);
      continue;
    }
    const start = Date.now();
    let result = 'pass';
    // Each command is its own bash: in one script, `a && b` failing at a would not stop `set -e`.
    for (const command of commandList(map.commands[name])) {
      log(`== ${name}: ${command}`);
      const { status, signal, error } = spawnSync('bash', ['-eo', 'pipefail', '-c', command], { cwd, stdio: 'inherit' });
      if (status !== 0) {
        result = `FAIL (${error ? error.message : signal || `exit ${status}`})`;
        failed = true;
        break;
      }
    }
    results.push([name, `${result}, ${Math.round((Date.now() - start) / 1000)} s${differing.includes(name) ? ' (branch command, accepted)' : ''}`]);
  }
  log(`\n| Check | Result |\n|---|---|\n${results.map(([name, result]) => `| ${name} | ${result} |`).join('\n')}`);
  return failed ? 1 : 0;
}

function main() {
  const argv = process.argv.slice(2);
  if (argv[0] === 'run') {
    const [base = 'origin/dev', mapPath = '.github/path-gates.json'] = argv.slice(1).filter((arg) => arg !== '--accept-commands');
    try {
      process.exitCode = runGates({ cwd: repoRoot(), base, mapPath, acceptCommands: argv.includes('--accept-commands') });
    } catch (error) {
      console.log(`path-gates: ${String(error.message).split('\n')[0]}`);
      process.exitCode = 1;
    }
    return;
  }
  if (!process.env.GITHUB_ACTIONS) {
    local(argv);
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

// True when Node was started with this file, false when another module imports it. Both paths are
// resolved: Node resolves symlinks in import.meta.url but not in argv[1] (macOS's temp folder is behind
// one). Throws when a path does not resolve, as when the code comes from stdin.
function startedDirectly() {
  const self = fs.realpathSync(fileURLToPath(import.meta.url));
  return process.argv[1] !== undefined && fs.realpathSync(process.argv[1]) === self;
}

// Never exit 0 in silence: whoever runs a gate reads that as a pass.
let direct = false;
try {
  direct = startedDirectly();
} catch (error) {
  console.error(`path-gates: cannot tell how this file was started, so nothing ran (${error.message}). Save it to a file and run that file with node`);
  process.exitCode = 1;
}
if (direct) main();
