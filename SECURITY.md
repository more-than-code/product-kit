# Reporting a security hole

Please report it privately, not in an issue, a pull request or a discussion: products run this code, and
a public report tells everybody before they can update.

[Report a vulnerability](https://github.com/more-than-code/product-kit/security/advisories/new) on GitHub. Only
you and the maintainers can read it. You need a GitHub account.

Say which package and version it is in (`server/vX.Y.Z`, `web/vX.Y.Z`, ...), what an attacker can do, and
the steps or a small program that shows it. Leave out real people's data, and test only on systems that are
yours.

## What happens then

The maintainers answer in the report, fix the hole, and publish the fix as a new release with an advisory.
You are named in it if you like.

## Which versions get fixes

The newest release of each package. Below 1.0 there are no fixes for older releases: move to the newest one.

## A hole in a product that uses the kit

Report it to that product. If you can't tell whether the kit or the product is at fault, report it here.
