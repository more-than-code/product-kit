# product-kit Repository Instructions

This repository holds the shared shell of the more-than-code products (Deploybot, Defect Drainer,
Skill Forge Cloud); see `README.md` for scope and `docs/ANALYSIS.md` for what is shared. These
rules apply only when working inside it.

## Scope

- Shell only: UI frame and components, sign-in and sessions, roles, MCP and API plumbing. No
  product domain logic, database schema, API response shapes, colours or brand copy.
- Extract only code that is identical or near-identical in at least two products. Record the
  evidence (product files and commits) in the PR and update `docs/ANALYSIS.md`.
- Never edit a product repository from here. Draft each product's adoption change in the PR body
  under "Adoption"; each product changes its own repository.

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

## Gates

Run the gates of every package a change touches, in this order:

- `server/`: `gofmt -l .` prints nothing, `go vet ./...`, `go test -race -count=1 ./...`.
- `web/`: `pnpm install --frozen-lockfile`, `pnpm check` (svelte-check `--fail-on-warnings`),
  `pnpm test` (Vitest, jsdom), `pnpm build`. Tests live in `web/src/tests/`, outside the packaged
  `src/lib`.
- `actions/path-gates/`: `node --test actions/path-gates/path-gates.test.mjs`.

CI picks each job's checks from the changed paths with the path map `.github/path-gates.json`
(`actions/path-gates`; skill `ci-gates`): a server-only change skips `web` and `server/llm`, a
web-only change skips both server jobs, a `server/llm` change skips `server` and `web`, and docs,
release scripts and agent setup skip all three. The changelogs and anything in the `ci` group
(`.github/`, `actions/`, `.gitignore`) run everything. A new tracked file must join a group: the
`actions/path-gates` job fails otherwise.

CI (`.github/workflows/ci.yml`) runs on release PRs only: PRs into `main`, pushes to `main` and
runs started by hand (`workflow_dispatch`), on GitHub-hosted runners (this repository is public, so
never the shared self-hosted runner). PRs into `dev` and pushes to `dev` run no CI, and no check is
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

Pick the gates with the action itself, on the committed merge with `origin/dev`:

```bash
git fetch origin dev
GITHUB_ACTIONS=true INPUT_BASE=origin/dev node actions/path-gates/index.mjs
```

It reads the map from `origin/dev`, as release CI reads it from its base, prints each changed file's
groups and ends with `skippable: ...`. Run the block below for each of `server`, `server/llm` and
`web` that is not listed there; `skippable: nothing`, a file in no group or an error means all
three. The `actions/path-gates` block runs for every PR. List what ran and what the map skipped in
the PR's gate table.

The gates, from the repository root, each must pass (exit 0, no skipped test):

```bash
# server (needs a throwaway Postgres 16; server/pgdb's tests must not skip)
export KIT_TEST_DATABASE_URL='postgres://<user>:<password>@127.0.0.1:5432/<scratch db>?sslmode=disable'
(set -o pipefail; cd server && test -z "$(gofmt -l .)" && go vet ./... \
  && go test -race -count=1 -v ./... | tee /tmp/kit-server.log && ! grep -q -- '--- SKIP' /tmp/kit-server.log)
(cd scripts/uistream-conformance && pnpm install --frozen-lockfile --ignore-scripts && node check.mjs)

# server/llm
(set -o pipefail; cd server/llm && test -z "$(gofmt -l .)" && go vet ./... \
  && go test -race -count=1 -v ./... | tee /tmp/kit-llm.log && ! grep -q -- '--- SKIP' /tmp/kit-llm.log)

# web
(cd web && pnpm install --frozen-lockfile && pnpm check && pnpm test && pnpm build \
  && rm -rf /tmp/kit-pack && pnpm pack --pack-destination /tmp/kit-pack \
  && ../scripts/check-web-tarball.sh /tmp/kit-pack/more-than-code-product-kit-web-*.tgz)

# actions/path-gates and the path map
git ls-files -s | awk '$1 == "120000"'   # lists tracked symlinks: each must resolve inside the repo
GITHUB_ACTIONS=true INPUT_COVERAGE=true node actions/path-gates/index.mjs
node --test actions/path-gates/path-gates.test.mjs
```

Keep this list and `ci.yml`'s steps the same: a change to one changes the other in the same PR.

## Change workflow

- Pull requests go into `dev`. `main` moves only by a fast-forward from `dev`, and tags are cut
  from `main`.
- Work items: Defect Drainer project "Product Kit" (prj_1ce084d9e2f47608). Every fix or feature starts from an item there.
- One package per PR where possible. A change to an exported Go identifier or a UI component's
  props is a public contract change for every product: say in the PR whether it is breaking,
  and below 1.0 bump the minor version for a breaking change.
- Release notes: every PR that changes a package adds a `- ` line to that package's
  `CHANGELOG.md` (`web/`, `server/`, `server/llm/`, `actions/path-gates/`) under the version it claims
  (`## vX.Y.Z — YYYY-MM-DD`), or under `## Unreleased` until a version is claimed; a breaking change
  starts with `Breaking:` and says how to move. The release turns `Unreleased` into the version.
- Release: tag `server/vX.Y.Z`, `server/llm/vX.Y.Z`, `web/vX.Y.Z` or `actions/path-gates/vX.Y.Z` on `main` with the `tag`
  workflow (`.github/workflows/tag.yml`; agent sessions cannot push tags). It refuses a version
  with no changelog entry and makes the entry the tag's GitHub release text; `notes.yml` rewrites
  an existing release's text. `web/package.json` `version` matches its tag. For `web`
  the workflow also attaches the packed `.tgz` that products install;
  `scripts/check-web-tarball.sh` (run in CI too) keeps the tarball free of install scripts.
- Docs with code: a new package or a changed usage updates `README.md` (how products use it) and
  `docs/ANALYSIS.md` (what moved) in the same PR.
- Commits are signed off (DCO, `git commit -s`); see `CONTRIBUTING.md`.
- No secrets, personal data or private host names in tracked files, PRs or logs.
