# product-kit Repository Instructions

This repository holds the shared shell of a family of web products; see `README.md` for the scope.
These rules apply only when working inside it.

## Public repository: write for any product

Everything here is public: files, commits, branch names, pull requests and their comments, release notes.

- Do not name a product that uses the kit, its repositories, or the people who decide. Write "a product".
  Examples and tests use Example, Northwind and `example.com`.
- Never write how a product is built inside: file paths, commits, versions in use, settings, limits, hosts,
  database roles, or what it lacks. This holds for a pull request's text too.
- Evidence that code is shared, each product's adoption steps, survey notes and design decisions go to the
  maintainers' private notes repository, never here.
- A weakness in the kit or in a product is reported as [SECURITY.md](SECURITY.md) says, never in a pull
  request, an issue or a commit message.
- A service the kit has a client for may be named where a reader needs it (`server/feedback` files reports in
  Defect Drainer, `server/skillstore` reads the Skill Forge registry), as may a reserved name in code.

## Scope

- Shell only: UI frame and components, sign-in and sessions, roles, MCP and API plumbing. No
  product domain logic, database schema, API response shapes, colours or brand copy.
- Extract only code that is identical or near-identical in at least two products. Record the
  evidence (product files and commits) in the private notes; the PR says only that it was checked.
- Never edit a product repository from here. The PR body says under "How to adopt" what any product
  has to change; steps for one product go to the private notes. Each product changes its own repository.

## Layout

Packages are named by platform (a `mobile/` package may join later).

- `server/`: one Go module, `github.com/more-than-code/product-kit/server`. One package per
  concern (`server/token`, `server/oauth`, ...). Standard library first; a new dependency must
  already be a dependency of a product that will use the package. Keep the `go` directive at or
  below the lowest product's (`1.25.0` today).
- `web/`: `@more-than-code/product-kit-web`, Svelte 5 runes, TypeScript. Svelte, SvelteKit,
  Tailwind, bits-ui and the other UI libraries are peer dependencies pinned to the products'
  versions; raise a pin only together with the products. Components use the shadcn token names,
  never literal colours.
- `site/`: `@more-than-code/product-kit-site`, the frame of the landing page sites (header, footer, way
  back, docs navigation, head tags, video, Updated date). Svelte 5 with plain scoped CSS: no Tailwind, no literal
  colours (`--site-*` values), no inline styles, and it must work with no JavaScript.
- `site-check/`: `@more-than-code/product-kit-site-check`, the check the landing page sites run on
  their built pages. Plain Node (`.mjs` and a hand-written `index.d.ts`), no dependencies, no build. The
  sites' framework and wording stay in the sites. Its `frame` setting reads the `data-site-*` marks that
  `site/`'s components write: a change to a mark changes both.

## Gates

Run the gates of every package a change touches, in this order:

- `server/`: `gofmt -l .` prints nothing, `go vet ./...`, `go test -race -count=1 ./...`.
- `web/`: `pnpm install --frozen-lockfile`, `pnpm check` (svelte-check `--fail-on-warnings`),
  `pnpm test` (Vitest, jsdom), `pnpm build`. Tests live in `web/src/tests/`, outside the packaged
  `src/lib`.
- `site/`: the same four commands as `web/`. Tests live in `site/src/tests/`; one of them runs `site-check` on
  pages made of the components.
- `site-check/`: `node --test site-check/site-check.test.mjs` (it packs and installs the package too).
- `actions/path-gates/`: `node --test actions/path-gates/path-gates.test.mjs`.

CI picks each job's checks from the changed paths with the path map `.github/path-gates.json`
(`actions/path-gates`): a change in one of `server/`, `server/llm/`, `web/`,
`site/` and `site-check/` skips the other jobs (`site-check/` runs `site`'s too), and docs, release scripts and agent setup skip all five. The changelogs and anything in the `ci` group
(`.github/`, `actions/`, `.gitignore`) run everything. A new tracked file must join a group: the
`actions/path-gates` job fails otherwise.

CI (`.github/workflows/ci.yml`) runs on release PRs only: PRs into `main`, pushes to `main` and
runs started by hand (`workflow_dispatch`), on GitHub-hosted runners only (this repository is
public). PRs into `dev` and pushes to `dev` run no CI, and no check is
required on `dev`. Report pass, fail and skip counts; a skipped test is not a pass.

## Merging into dev

The gates a change needs run before it reaches `dev`, on a machine, not in CI. The path map release
CI reads (`.github/path-gates.json`) picks them:

1. The author merges the latest `origin/dev` into the branch and runs the gates its changed paths
   select there, before opening the PR.
2. An independent review thread, never the author, merges the PR: it merges the PR's head into the
   latest `origin/dev` on its own machine, runs the gates the PR's changed paths select there, and
   merges only if all of them pass. If `dev` moves before the merge, it merges the new `dev` in and
   tests again. It never rebases or force-pushes a pushed branch.
3. The release PR (`dev` into `main`) runs CI once, with the path gates on the combined diff. A red
   release run means a merge into `dev` skipped step 2: fix it on `dev` first, then release.

Both run them with the action's own file, from anywhere in the repository, on the committed merge
with `origin/dev`:

```bash
export KIT_TEST_DATABASE_URL='postgres://<user>:<password>@127.0.0.1:5432/<scratch db>?sslmode=disable'
git fetch origin dev && git merge origin/dev
node actions/path-gates/index.mjs run
```

It refuses a branch that lacks the latest `origin/dev`, checks the map's coverage, picks the checks
with the map from `origin/dev` as release CI does, runs each one's `commands` from the map, stops at
the first failure and ends with a table for the PR's gate table. Exit 0 means every selected check
passed. A PR that changes a command in the map stops it before anything runs: read the difference it
prints, then add `--accept-commands`, and say so in the PR. `server` needs a throwaway Postgres 16 (a skipped test fails it); `actions/path-gates` is in
no group's `skip`, so it runs for every PR.

Keep the map's `commands` and `ci.yml`'s steps the same: a change to one changes the other in the same
PR.

## Change workflow

- Pull requests go into `dev`. `main` moves only by a fast-forward from `dev`, and tags are cut
  from `main`.
- Maintainers track work in a private tracker. Every fix or feature of theirs starts from an item there;
  its id stays out of this repository, and the item links the PR instead.
- One package per PR where possible. A change to an exported Go identifier or a UI component's
  props is a public contract change for every product: say in the PR whether it is breaking,
  and below 1.0 bump the minor version for a breaking change.
- Release notes: every PR that changes a package adds a `- ` line to that package's
  `CHANGELOG.md` (`web/`, `site/`, `server/`, `server/llm/`, `site-check/`, `actions/path-gates/`) under the version it claims
  (`## vX.Y.Z — YYYY-MM-DD`), or under `## Unreleased` until a version is claimed; a breaking change
  starts with `Breaking:` and says how to move. The release turns `Unreleased` into the version.
- Release: tag `server/vX.Y.Z`, `server/llm/vX.Y.Z`, `web/vX.Y.Z`, `site/vX.Y.Z`, `site-check/vX.Y.Z` or `actions/path-gates/vX.Y.Z` on `main` with the `tag`
  workflow (`.github/workflows/tag.yml`; agent sessions cannot push tags). It refuses a version
  with no changelog entry and makes the entry the tag's GitHub release text; `notes.yml` rewrites
  an existing release's text. The `version` in `web/package.json`, `site/package.json` and
  `site-check/package.json` matches its tag. For these the workflow also attaches the packed `.tgz` that products install;
  `scripts/check-web-tarball.sh` (run in CI too) keeps the tarball free of install scripts.
- Docs with code: a new package or a changed usage updates `README.md` (how products use it) in the
  same PR; what moved from where goes to the private notes.
- Commits are signed off (DCO, `git commit -s`); see `CONTRIBUTING.md`.
- No secrets, personal data, private host names or product details in tracked files, PRs or logs.
