# more-than-code/product-kit/actions/path-gates release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move. Pin the
action by the tagged commit's full SHA, with the tag in a comment.

## v0.1.0 — 2026-12-19

- New action `path-gates`: the first step of a required CI job decides from the changed paths and the repository's path map (`.github/path-gates.json`) whether the job's checks run (output `run`, and `skip`, every check the change lets skip). The map lists groups: `paths` globs, `except` globs the group leaves out, `json` key-path rules for a registry or lock file, and `skip`, the checks the group may skip. A check is skipped only when every changed file is in a group that may skip it; a file in no group, an empty diff, a missing base or map, or any error runs every check. The map is read from the base, so a change cannot loosen its own gate. `coverage: 'true'` is the map's test: it fails when a tracked file is in no group or a glob matches no tracked file. Runs on the runner's own Node (`node24`), so self-hosted runners need no Node on `PATH`. Lifted from skill-forge's classifier (PR 196), with `except`, the map from the base and the coverage mode added (Product Kit l5aa).
- Not breaking: a new package.
