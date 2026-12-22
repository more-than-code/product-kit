// The path-gates action: the classifier (lifted from skill-forge's path-gates tests, PR 196), the
// `except` globs, the coverage check and the decision against a real git history.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { changedFiles, classify, coverageProblems, decide, globToRegExp, jsonWithin, localChangedFiles } from './index.mjs';

const MAP = {
  groups: [
    { name: 'server', paths: ['server/**'], except: ['server/CHANGELOG.md'], skip: ['web'] },
    { name: 'web', paths: ['web/**'], skip: ['server'] },
    { name: 'changelogs', paths: ['server/CHANGELOG.md'], skip: [] },
    { name: 'docs', paths: ['docs/**', '*.md'], skip: ['server', 'web'] },
    {
      name: 'skills',
      paths: ['skills/**'],
      json: { 'registry.json': [['skills']], 'registry-lock.json': [['packages', 'skills/*']] },
      skip: ['server', 'web'],
    },
    { name: 'ci', paths: ['.github/**'], skip: [] },
  ],
};

const REGISTRY = { version: '1.0.0', skills: [{ name: 'a', version: '0.1.0' }], rules: [{ name: 'gates' }] };
const LOCK = { packages: { '': {}, 'skills/a': { integrity: 'x' }, 'rule:gates': { integrity: 'y' } } };

function fixture(changes) {
  const base = { 'registry.json': REGISTRY, 'registry-lock.json': LOCK };
  const head = { ...base, ...changes };
  return (file, side) => (side === 'base' ? base : head)[file];
}

const run = (files, changes = {}) => classify(MAP, files, fixture(changes));

test('globs: * stays in one segment, ** crosses segments', () => {
  assert.ok(globToRegExp('server/**').test('server/a/b/c.go'));
  assert.ok(globToRegExp('**/x.md').test('x.md'));
  assert.ok(globToRegExp('**/x.md').test('a/b/x.md'));
  assert.ok(!globToRegExp('*.md').test('docs/a.md'));
  assert.ok(!globToRegExp('a.json').test('aXjson'));
});

test('a change inside one group skips what that group may skip', () => {
  assert.deepEqual(run(['server/a.go', 'server/b/c.go']).skip, ['web']);
  assert.deepEqual(run(['web/src/x.ts']).skip, ['server']);
  assert.deepEqual(run(['docs/a.md', 'README.md']).skip, ['server', 'web']);
});

test('a mixed change skips only what every file may skip', () => {
  assert.deepEqual(run(['server/a.go', 'web/x.ts']).skip, []);
  assert.deepEqual(run(['server/a.go', 'docs/a.md']).skip, ['web']);
});

test('an except glob takes the file out of the group', () => {
  const result = run(['server/CHANGELOG.md']);
  assert.deepEqual(result.groupsOf['server/CHANGELOG.md'], ['changelogs']);
  assert.deepEqual(result.skip, []);
});

test('a file in no group, a workflow file or an empty diff runs every check', () => {
  assert.deepEqual(run(['server/a.go', 'Makefile']).skip, []);
  assert.deepEqual(run(['.github/workflows/ci.yml']).skip, []);
  assert.deepEqual(run(['docs/a.md', '.github/path-gates.json']).skip, []);
  assert.deepEqual(run([]).skip, []);
});

test('a JSON file is in its group only when every difference is under an allowed key', () => {
  const skills = { ...REGISTRY, skills: [{ name: 'a', version: '0.2.0' }] };
  const lock = { packages: { ...LOCK.packages, 'skills/a': { integrity: 'z' } } };
  assert.deepEqual(run(['skills/a/SKILL.md', 'registry.json', 'registry-lock.json'], { 'registry.json': skills, 'registry-lock.json': lock }).skip, ['server', 'web']);
  assert.deepEqual(run(['registry.json'], { 'registry.json': { ...REGISTRY, version: '1.0.1' } }).skip, []);
  const rule = { packages: { ...LOCK.packages, 'rule:gates': { integrity: 'w' } } };
  assert.deepEqual(run(['registry-lock.json'], { 'registry-lock.json': rule }).skip, []);
  assert.deepEqual(run(['registry.json'], { 'registry.json': 'not an object' }).skip, []);
});

test('jsonWithin: a prefix key matches, a shorter difference does not', () => {
  assert.ok(jsonWithin({ p: { 'skills/a': 1 } }, { p: { 'skills/a': 2 } }, [['p', 'skills/*']]));
  assert.ok(!jsonWithin({ p: 1 }, { p: 2 }, [['p', 'skills/*']]));
  assert.ok(jsonWithin({}, { skills: [] }, [['skills']]));
});

test('coverage: a sound map has no problems', () => {
  const tracked = ['server/a.go', 'server/CHANGELOG.md', 'web/x.ts', 'docs/a.md', 'README.md', 'skills/a/SKILL.md', 'registry.json', 'registry-lock.json', '.github/workflows/ci.yml'];
  assert.deepEqual(coverageProblems(MAP, tracked), []);
});

test('coverage: a tracked file in no group fails', () => {
  const tracked = ['server/a.go', 'server/CHANGELOG.md', 'web/x.ts', 'docs/a.md', 'README.md', 'skills/a/SKILL.md', 'registry.json', 'registry-lock.json', '.github/x.yml', 'Makefile'];
  assert.deepEqual(coverageProblems(MAP, tracked), ['Makefile is in no group']);
});

test('coverage: a stale glob, a stale json rule and a malformed group fail', () => {
  const map = {
    groups: [
      { name: 'a', paths: ['a/**', 'gone/**'], except: ['a/never.md'], json: { 'x.json': [['k']] }, skip: [] },
      { name: 'a', paths: ['a/**'] },
    ],
  };
  assert.deepEqual(coverageProblems(map, ['a/b.go']), [
    'group a: paths glob gone/** matches no tracked file',
    'group a: except glob a/never.md matches no tracked file',
    'group a: json rule for x.json, which is not tracked',
    'group a is named twice',
    'group a has no skip list (use [] to skip nothing)',
  ]);
  assert.deepEqual(coverageProblems({}, ['a']), ['the map has no groups', 'a is in no group']);
});

test('coverage: a file in groups with different skips fails, the same skips pass', () => {
  const map = {
    groups: [
      { name: 'docs', paths: ['**/*.md'], skip: ['server', 'web'] },
      { name: 'server', paths: ['server/**'], skip: ['web'] },
      { name: 'notes', paths: ['notes/**'], skip: ['web', 'server'] },
    ],
  };
  assert.deepEqual(coverageProblems(map, ['server/a.go', 'server/README.md', 'notes/a.md']), [
    'server/README.md is in groups with different skips: docs, server',
  ]);
});

test('coverage: with a checks list, a skip naming another check fails', () => {
  const map = { checks: ['server', 'web'], groups: [{ name: 'a', paths: ['**'], skip: ['server', 'wbe'] }] };
  assert.deepEqual(coverageProblems(map, ['x']), ['group a skips wbe, which is not in checks']);
  assert.deepEqual(coverageProblems({ checks: [], groups: map.groups }, ['x']), ['checks, when present, lists every check']);
  assert.deepEqual(coverageProblems({ checks: ['server', 'wbe'], groups: map.groups }, ['x']), []);
});

// A throwaway repository: main holds the map, the branch changes files on top of it.
function repo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'path-gates-'));
  const git = (...args) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', ...args], { cwd: dir, encoding: 'utf8' });
  const write = (file, text) => {
    fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
    fs.writeFileSync(path.join(dir, file), text);
  };
  git('init', '-q', '-b', 'main');
  write('.github/path-gates.json', JSON.stringify(MAP));
  write('server/a.go', 'package a\n'.repeat(20));
  write('web/x.ts', 'export const x = 1;\n'.repeat(20));
  write('docs/a.md', '# a\n');
  git('add', '.');
  git('commit', '-q', '-m', 'base');
  git('checkout', '-q', '-b', 'change');
  return { dir, git, write };
}

test('decide: a server change skips web and runs server', () => {
  const { dir, git, write } = repo();
  write('server/b.go', 'package a\n');
  git('add', '.');
  git('commit', '-q', '-m', 'server');
  assert.deepEqual(decide({ cwd: dir, check: 'web', base: 'main', mapPath: '.github/path-gates.json' }), { run: false, skip: ['web'] });
  assert.deepEqual(decide({ cwd: dir, check: 'server', base: 'main', mapPath: '.github/path-gates.json' }), { run: true, skip: ['web'] });
});

test('decide: the map comes from the base, so a change cannot loosen its own gate', () => {
  const { dir, git, write } = repo();
  write('.github/path-gates.json', JSON.stringify({ groups: [{ name: 'all', paths: ['**'], skip: ['server', 'web'] }] }));
  write('server/b.go', 'package a\n');
  git('add', '.');
  git('commit', '-q', '-m', 'loosen');
  assert.equal(decide({ cwd: dir, check: 'server', base: 'main', mapPath: '.github/path-gates.json' }).run, true);
});

test('decide: no base, an unknown base, no map on the base or an empty diff runs every check', () => {
  const { dir, git, write } = repo();
  write('docs/b.md', '# b\n');
  git('add', '.');
  git('commit', '-q', '-m', 'docs');
  const at = (base, mapPath = '.github/path-gates.json') => decide({ cwd: dir, check: 'server', base, mapPath });
  assert.equal(at('main').run, false);
  assert.equal(at('').run, true);
  assert.equal(at('origin/nope').run, true);
  assert.equal(at('main', '.github/other.json').run, true);
  assert.equal(at('HEAD').run, true);
  assert.equal(at('--output=x').run, true);
  assert.equal(at('main', '../path-gates.json').run, true);
  assert.equal(fs.existsSync(path.join(dir, 'x')), false);
});

test('a moved file is listed under its old and new path, so leaving a group still runs every check', () => {
  const { dir, git } = repo();
  git('mv', 'server/a.go', 'docs/a.go');
  git('commit', '-q', '-m', 'move');
  const files = changedFiles('main', dir);
  assert.deepEqual(files.sort(), ['docs/a.go', 'server/a.go']);
  assert.equal(decide({ cwd: dir, check: 'server', base: 'main', mapPath: '.github/path-gates.json' }).run, true);
});

test('local: committed, unstaged and untracked changes all count', () => {
  const { dir, git, write } = repo();
  write('server/b.go', 'package a\n');
  git('add', '.');
  git('commit', '-q', '-m', 'committed');
  write('web/x.ts', 'export const x = 2;\n');
  write('docs/new.md', '# new\n');
  assert.deepEqual(localChangedFiles('main', dir).sort(), ['docs/new.md', 'server/b.go', 'web/x.ts']);
});

test('local: running index.mjs outside Actions prints the groups and the skips', () => {
  const { dir, write } = repo();
  write('docs/new.md', '# new\n');
  const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'index.mjs');
  const env = { ...process.env };
  delete env.GITHUB_ACTIONS;
  const out = execFileSync(process.execPath, [script, 'main'], { cwd: dir, env, encoding: 'utf8' });
  assert.match(out, /^docs\/new\.md: docs$/m);
  assert.match(out, /^skip: server web$/m);
});

test('local: the map comes from the base, as in CI', () => {
  const { dir, write } = repo();
  write('.github/path-gates.json', JSON.stringify({ groups: [{ name: 'all', paths: ['**'], skip: ['server', 'web'] }] }));
  write('server/b.go', 'package a\n');
  const { out } = cli(dir, 'main');
  assert.match(out, /^skip: nothing$/m);
});

test('coverage: with commands, every check has one', () => {
  const groups = [{ name: 'a', paths: ['**'], skip: ['web'] }];
  assert.deepEqual(coverageProblems({ groups, commands: { web: 'true', server: ['true', 'true'] } }, ['x']), []);
  assert.deepEqual(coverageProblems({ checks: ['web', 'server'], groups, commands: { web: ' ', other: [] } }, ['x']), [
    'check server has no command',
    'check web has an empty command',
    'commands names other, which is not in checks',
    'check other has an empty command',
  ]);
  assert.deepEqual(coverageProblems({ groups, commands: { server: 'true' } }, ['x']), ['check web has no command']);
  assert.deepEqual(coverageProblems({ groups, commands: [] }, ['x']), ['commands, when present, gives each check its command']);
});

// Runs index.mjs as a person does, outside GitHub Actions unless env says so.
function cli(dir, ...args) {
  const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'index.mjs');
  const env = { ...process.env };
  delete env.GITHUB_ACTIONS;
  const { status, stdout, stderr } = spawnSync(process.execPath, [script, ...args], { cwd: dir, env, encoding: 'utf8' });
  return { status, out: stdout + stderr };
}

// repo() with a map that has commands: each check writes its name to a file outside the repository.
function gatesRepo(commands = {}) {
  const r = repo();
  const ran = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'path-gates-ran-')), 'ran');
  fs.writeFileSync(ran, '');
  const mark = (name) => `echo ${name} >> ${ran}`;
  const map = {
    checks: ['server', 'web', 'always'],
    groups: [
      { name: 'server', paths: ['server/**'], skip: ['web'] },
      { name: 'web', paths: ['web/**'], skip: ['server'] },
      { name: 'docs', paths: ['docs/**'], skip: ['server', 'web'] },
      { name: 'ci', paths: ['.github/**'], skip: [] },
    ],
    commands: { server: mark('server'), web: mark('web'), always: mark('always'), ...commands },
  };
  const commit = (message) => { r.git('add', '.'); r.git('commit', '-q', '-m', message); };
  r.git('checkout', '-q', 'main');
  r.write('.github/path-gates.json', JSON.stringify(map));
  commit('map with commands');
  r.git('checkout', '-q', '-B', 'change');
  return { ...r, map, commit, ran: () => fs.readFileSync(ran, 'utf8').split('\n').filter(Boolean) };
}

test('run: runs only the selected checks, and the ones no group skips', () => {
  const { dir, write, commit, ran } = gatesRepo();
  write('server/b.go', 'package a\n');
  commit('server');
  const { status, out } = cli(dir, 'run', 'main');
  assert.equal(status, 0, out);
  assert.deepEqual(ran(), ['server', 'always']);
  assert.match(out, /^\| server \| pass, \d+ s \|$/m);
  assert.match(out, /^\| web \| skipped by the path map \|$/m);
});

test('run: works from a subfolder and inside GitHub Actions too', () => {
  const { dir, write, commit, ran } = gatesRepo();
  write('docs/b.md', '# b\n');
  commit('docs');
  assert.equal(cli(path.join(dir, 'docs'), 'run', 'main').status, 0);
  const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'index.mjs');
  execFileSync(process.execPath, [script, 'run', 'main'], { cwd: dir, env: { ...process.env, GITHUB_ACTIONS: 'true' } });
  assert.deepEqual(ran(), ['always', 'always']);
});

// index.mjs under a path that goes through a symlink, as a temp folder's does on macOS (/var).
function linkedScripts() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'path-gates-link-'));
  const real = path.dirname(fileURLToPath(import.meta.url));
  fs.symlinkSync(real, path.join(dir, 'folder'));
  fs.symlinkSync(path.join(real, 'index.mjs'), path.join(dir, 'file.mjs'));
  return [path.join(dir, 'folder', 'index.mjs'), path.join(dir, 'file.mjs')];
}

test('symlink: every mode works when the path to index.mjs goes through one', () => {
  const { dir, write, commit, ran } = gatesRepo({ server: 'exit 3' });
  write('server/b.go', 'package a\n');
  commit('server');
  for (const script of linkedScripts()) {
    const node = (env, ...args) => {
      const { status, stdout } = spawnSync(process.execPath, [script, ...args], { cwd: dir, env: { ...process.env, GITHUB_ACTIONS: '', GITHUB_OUTPUT: '', ...env }, encoding: 'utf8' });
      return { status, stdout };
    };
    const gates = node({}, 'run', 'main');
    assert.equal(gates.status, 1);
    assert.match(gates.stdout, /^\| server \| FAIL \(exit 3\)/m);
    assert.match(node({}, 'main').stdout, /^skip: web$/m);
    const action = { GITHUB_ACTIONS: 'true', GITHUB_WORKSPACE: dir };
    assert.match(node({ ...action, INPUT_CHECK: 'web', INPUT_BASE: 'main' }).stdout, /^web: skip$/m);
    assert.match(node({ ...action, INPUT_COVERAGE: 'true' }).stdout, /every tracked file is in a group/);
  }
  assert.deepEqual(ran(), []);
});

test('start: fails when it cannot tell how it was started, and importing it runs nothing', () => {
  const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'index.mjs');
  const node = (args, input) => spawnSync(process.execPath, args, { input, encoding: 'utf8' });
  for (const args of [['--input-type=module', '-', 'run'], ['--input-type=module']]) {
    const { status, stderr } = node(args, fs.readFileSync(script, 'utf8'));
    assert.equal(status, 1);
    assert.match(stderr, /^path-gates: cannot tell how this file was started, so nothing ran/m);
  }
  const imported = node(['--input-type=module', '-e', `await import(${JSON.stringify(script)})`]);
  assert.deepEqual([imported.status, imported.stdout, imported.stderr], [0, '', '']);
});

test('run: a failure anywhere in a command stops the run and fails it', () => {
  for (const failing of [['false && true', 'echo later'], 'false | cat', 'false; true', ['exit 3']]) {
    const { dir, write, commit, ran } = gatesRepo({ server: failing });
    write('server/b.go', 'package a\n');
    commit('server');
    const { status, out } = cli(dir, 'run', 'main');
    assert.equal(status, 1, out);
    assert.match(out, /^\| server \| FAIL \(exit \d\), \d+ s \|$/m);
    assert.match(out, /^\| always \| not run \|$/m);
    assert.deepEqual(ran(), []);
  }
});

test('run: a branch that changes, adds or removes a command runs nothing until it is accepted', () => {
  const { write, commit, map, dir, ran } = gatesRepo({ server: 'false' });
  const { web, ...rest } = map.commands;
  const skips = (skip) => skip.filter((name) => name !== 'web');
  write('.github/path-gates.json', JSON.stringify({
    checks: ['server', 'always', 'extra'],
    groups: map.groups.map((group) => ({ ...group, skip: skips(group.skip) })),
    commands: { ...rest, server: 'true', extra: 'true' },
  }));
  write('server/b.go', 'package a\n');
  commit('loosen');
  const refused = cli(dir, 'run', 'main');
  assert.equal(refused.status, 1, refused.out);
  for (const name of ['server', 'web', 'extra']) assert.match(refused.out, new RegExp(`^review: the command of ${name} is not the one on main$`, 'm'));
  assert.doesNotMatch(refused.out, /command of always/);
  assert.match(refused.out, /nothing ran/);
  assert.deepEqual(ran(), []);
  for (const args of [['--accept-commands', 'main'], ['main', '--accept-commands']]) {
    const { status, out } = cli(dir, 'run', ...args);
    assert.equal(status, 0, out);
    assert.match(out, /^\| server \| pass, \d+ s \(branch command, accepted\) \|$/m);
    assert.match(out, /^\| extra \| pass, \d+ s \(branch command, accepted\) \|$/m);
    assert.match(out, /^\| always \| pass, \d+ s \|$/m);
    assert.match(out, /^\| web \| removed by this branch, accepted \|$/m);
  }
  assert.deepEqual(ran(), ['always', 'always']);
});

test('run: a base without commands yet needs the acceptance too', () => {
  const { dir, git, write } = repo();
  const groups = [{ name: 'all', paths: ['**'], skip: [] }];
  write('.github/path-gates.json', JSON.stringify({ groups, commands: { all: 'true' } }));
  git('commit', '-q', '-am', 'first commands');
  assert.equal(cli(dir, 'run', 'main').status, 1);
  assert.equal(cli(dir, 'run', '--accept-commands', 'main').status, 0);
});

test('run: the checks are picked with the base\'s map, so looser skips do not count', () => {
  const { dir, write, commit, map, ran } = gatesRepo();
  write('.github/path-gates.json', JSON.stringify({ ...map, groups: map.groups.map((group) => ({ ...group, skip: ['server', 'web'] })) }));
  write('server/b.go', 'package a\n');
  commit('loosen');
  assert.equal(cli(dir, 'run', 'main').status, 0);
  assert.deepEqual(ran(), ['server', 'web', 'always']);
});

test('run: refuses a branch without the base merged in, a bad map, no commands and an unknown base', () => {
  const { dir, git, write, commit, map, ran } = gatesRepo();
  write('server/b.go', 'package a\n');
  commit('server');
  git('checkout', '-q', 'main');
  write('web/y.ts', 'export const y = 1;\n');
  commit('main moves');
  git('checkout', '-q', 'change');
  const refused = (pattern, ...args) => {
    const { status, out } = cli(dir, 'run', ...args);
    assert.equal(status, 1, out);
    assert.match(out, pattern);
  };
  refused(/main is not merged into this branch/, 'main');
  git('merge', '-q', '--no-edit', 'main');
  refused(/^path-gates: /m, 'origin/nope');
  refused(/not plain/, '--output=x');
  write('Makefile', 'all:\n');
  commit('no group');
  refused(/path map: Makefile is in no group/, 'main');
  git('rm', '-q', 'Makefile');
  write('.github/path-gates.json', JSON.stringify({ ...map, commands: undefined }));
  refused(/has no commands/, 'main');
  assert.deepEqual(ran(), []);
});

test('the action runs index.mjs on the runner\'s own Node', () => {
  const action = fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), 'action.yml'), 'utf8');
  assert.match(action, /^\s+using: node24$/m);
  assert.match(action, /^\s+main: index\.mjs$/m);
});
