# AGENTS.md

Rules for anyone changing this repository, people and coding agents alike. What it holds and how to
use it lives in `README.md`; the protocol lives in `spec/README.md`.

## Layout

| Path | What | Versioned as |
| --- | --- | --- |
| `spec/` | The protocol: `v1/plugin.proto` and its rules in prose | Protocol `vN` and a revision |
| `sdk/` | The Go module `github.com/zyx-tw/carrel-plugins/sdk` | SemVer, tags `sdk/vX.Y.Z` |

## Checks

CI (`.github/workflows/check.yml`) runs these on every pull request. Run them before you push:

```sh
cd sdk
test -z "$(gofmt -l .)"
go vet ./...
go test -race -count=1 ./...
sh pluginpb/gen.sh && git diff --exit-code -- pluginpb
```

The `alint` check runs the house rules on the diff.

## Changing the protocol

1. A change to `spec/v1/plugin.proto` must keep every field's number and meaning. Add fields; never
   reuse or retype one.
2. An addition raises the revision: update the revision table in `spec/README.md`, `Revision` and
   `Revisions` in `sdk/contract`, and the table in `sdk/README.md`.
3. Regenerate with `sdk/pluginpb/gen.sh` in the same pull request.
4. A change of meaning is a new protocol version: a new `spec/v2/` and a new package.

The rules in `sdk/contract` mirror what Carrel accepts. Carrel's tests compare the two, so change
both together.

## Pull requests

1. One issue, one branch, one pull request. The branch is `<type>/<slug>`.
2. The title is a Conventional Commit (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`),
   because Release Please cuts versions from titles.
3. The body has a Verification section: what you ran and what you saw.
4. Squash merge once every check passes. Delete the branch.

## Writing

Everything here is public and in English. No site's host names, addresses or incidents.
