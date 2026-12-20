# more-than-code/product-kit/actions/path-gates release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move. Pin the
action by the tagged commit's full SHA, with the tag in a comment.

## v0.2.0 — 2026-12-20

- The coverage check now also fails when a tracked file is in two or more groups whose `skip` lists differ. Before, the file silently skipped what every one of those groups allowed. Name the one group it belongs to with `except`. This rule comes from Deploybot's own classifier (Product Kit ny91).
- New optional top-level `checks`: list every check name, and the coverage check fails on a `skip` that names anything else (a typo there never skips anything).
- New local mode: outside GitHub Actions, `node index.mjs [base] [map]` (base `origin/dev` by default) prints each changed file's groups and the checks the branch may skip, counting committed, staged, unstaged and untracked changes.
- Breaking: a map with overlapping groups may now fail the coverage check where v0.1.1 passed. The maps of product-kit, DD, SKF Cloud, Briefed and Deploybot as of 2026-12-20 all pass. To move, repin; if coverage fails, add the file to `except` in all but one of its groups.

## v0.1.1 — 2026-12-19

- Fix: GitHub can now download the action for `uses:`. v0.1.0's commit tracked a broken `.claude/skills` symlink, so every workflow pinning it failed at "Set up job". The link is no longer tracked, and CI fails on any tracked symlink that is broken or leaves the repository (Product Kit wci3). The action's code is unchanged.
- Not breaking: repin to the v0.1.1 commit.

## v0.1.0 — 2026-12-19

- New action `path-gates`: the first step of a required CI job decides from the changed paths and the repository's path map (`.github/path-gates.json`) whether the job's checks run (output `run`, and `skip`, every check the change lets skip). The map lists groups: `paths` globs, `except` globs the group leaves out, `json` key-path rules for a registry or lock file, and `skip`, the checks the group may skip. A check is skipped only when every changed file is in a group that may skip it; a file in no group, an empty diff, a missing base or map, or any error runs every check. The map is read from the base, so a change cannot loosen its own gate. `coverage: 'true'` is the map's test: it fails when a tracked file is in no group or a glob matches no tracked file. Runs on the runner's own Node (`node24`), so self-hosted runners need no Node on `PATH`. Lifted from skill-forge's classifier (PR 196), with `except`, the map from the base and the coverage mode added (Product Kit l5aa).
- Not breaking: a new package.
