// The path-gates action: the classifier (lifted from skill-forge's path-gates tests, PR 196), the
// `except` globs, the coverage check and the decision against a real git history.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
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

test('the action runs index.mjs on the runner\'s own Node', () => {
  const action = fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), 'action.yml'), 'utf8');
  assert.match(action, /^\s+using: node24$/m);
  assert.match(action, /^\s+main: index\.mjs$/m);
});
