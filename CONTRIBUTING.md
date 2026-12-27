# Contributing to product-kit

Fixes and ideas are welcome. Open a pull request into `dev`; see [AGENTS.md](./AGENTS.md) for the
scope, the change workflow and the checks to run (`server/`: `gofmt`, `go vet`, `go test`;
`web/`: `pnpm check`, `pnpm test`, `pnpm build`).

A security hole does not belong in a pull request or an issue: see [SECURITY.md](./SECURITY.md).

## License of contributions

product-kit is licensed under the [Apache License 2.0](./LICENSE). By contributing, you agree that
your contribution is licensed under Apache 2.0 as well (section 5 of the license), with no
additional terms.

If your contribution includes material you did not write, say so in the pull request, keep its
original license and copyright notices, and add it to [NOTICE](./NOTICE).

## Sign off your commits (DCO)

Every commit must be signed off under the
[Developer Certificate of Origin 1.1](https://developercertificate.org/): by signing off, you
certify that you wrote the change or otherwise have the right to submit it under the project's
license.

Sign off with `git commit -s`, which adds a line like this to the commit message:

```
Signed-off-by: Your Name <you@example.com>
```

Use your real name and an email address you can be reached at. To sign off commits you already
made on your branch, run `git rebase --signoff dev` before you open the pull request.
