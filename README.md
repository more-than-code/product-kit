# product-kit

The shared shell of the more-than-code products: Deploybot, Defect Drainer and Skill Forge Cloud.
It holds what every product's console and API need and none of them should write three times:
the UI frame and components, sign-in and sessions, roles, and MCP and API plumbing.

## Scope: shell, not logic

In product-kit:

- UI primitives and shell components (buttons, tables, sheets, header, theme switch).
- Go plumbing: bearer tokens, OAuth for MCP clients, MCP server wiring, session cookies, role names.

Not in product-kit:

- Anything that knows about a product's domain (deploys, defects, skills), its database schema or
  its API's response shapes.
- A product's colours, brand or copy. Components use the shadcn token names (`bg-primary`,
  `text-muted-foreground`, ...); each product defines their values in its own `app.css`.

Code moves here only when it is identical or near-identical in at least two products.
[docs/ANALYSIS.md](docs/ANALYSIS.md) records what is shared today and what to extract first.

## Layout

```
go/     Go module github.com/more-than-code/product-kit/go
ui/     Svelte 5 / SvelteKit package @more-than-code/product-kit-ui
docs/   analysis and design notes
```

Each package is versioned on its own.

## Packages

| Package | What it holds | Since |
|---|---|---|
| `go/token` | Bearer tokens: `New(prefix)`, `NewHashed`, `Hash` (raw SHA-256) and `HashHex` (hex), constant-time `Equal`, `WellFormed(t, prefixes...)`, `HasPrefix` | `go/v0.1.0` |

## Versions and tags

Each package has its own semver tags, prefixed with its folder:

- `go/v0.1.0`, `go/v0.2.0`, ... for the Go module. Go requires this prefix for a module in a
  subfolder, so `go get github.com/more-than-code/product-kit/go@v0.1.0` resolves the
  `go/v0.1.0` tag.
- `ui/v0.1.0`, ... for the UI package.

Below 1.0 a minor bump may break callers; each tag's release notes say how to move. Tags are cut
from `main` by the `tag` workflow (Actions tab, or
`gh workflow run tag.yml --ref main -f package=go -f version=0.1.0`). It tags the head of `main`,
or the full SHA given as `commit`, after checking that the commit is on `main`, the tag is new,
`ui/package.json` has that version (for `ui`) and the package's CI job passed on that commit.

## How products use it

Go, in the product's `go.mod`:

```
go get github.com/more-than-code/product-kit/go@v0.1.0
```

```go
import "github.com/more-than-code/product-kit/go/token"

plain, hash := token.NewHashed("dd_ing_") // show plain once, store hash
if !token.WellFormed(presented, "dd_ing_") { /* 401 before any lookup */ }
ok := token.Equal(token.Hash(presented), stored)
```

`Hash` returns raw bytes and `HashHex` lower-case hex; use the form the product already stores,
so adopting the package changes no stored value.

The module's `go` directive stays at or below the lowest product's, so adopting it never forces
a Go upgrade.

UI, installed from git at a tag (no package registry needed):

```
pnpm add "github:more-than-code/product-kit#ui/v0.1.0&path:/ui"
```

```ts
import { cn } from '@more-than-code/product-kit-ui';
import { Button } from '@more-than-code/product-kit-ui/button';
import * as Table from '@more-than-code/product-kit-ui/table';
```

Each primitive has its own entry point (`/alert`, `/badge`, `/button`, `/card`, `/input`,
`/label`, `/sheet`, `/table`, `/tooltip`) with the same exports as the shadcn-svelte copy it
replaces, so adopting one is an import change. Primitives only one product uses stay in that
product, added with `shadcn-svelte add` as before.

The UI package lists Svelte and SvelteKit (and, as components arrive, Tailwind, bits-ui and the
other UI libraries) as peer dependencies at the versions the products pin, so a product keeps one
copy of each. pnpm builds the package from git on install with its `prepare` script; pnpm 10 runs
a dependency's build only when the product allows it (`allowBuilds` in `pnpm-workspace.yaml`).
Tailwind must also scan the package's components; add this to the product's `app.css`:

```css
@source "../node_modules/@more-than-code/product-kit-ui";
```

Each product moves to a shared piece in its own repository, in its own PR, after the tag exists.

## Contributing

Pull requests go into `dev`. See [AGENTS.md](AGENTS.md) for the gates and the change workflow,
and [CONTRIBUTING.md](CONTRIBUTING.md) for the licence and DCO sign-off.

## License

Apache License 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE). The packages are public and
permissively licensed so that every product can use them, including the AGPL-licensed Deploybot.
