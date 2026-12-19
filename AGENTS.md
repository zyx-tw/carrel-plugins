# AGENTS.md

Rules for anyone changing this repository, people and coding agents alike. What it holds and how to
use it lives in `README.md`; the protocol lives in `spec/README.md`.

## Layout

| Path | What | Versioned as |
| --- | --- | --- |
| `spec/` | The protocol: `v1/plugin.proto` and its rules in prose | Protocol `vN` and a revision |
| `sdk/` | The Go module `github.com/zyx-tw/carrel-plugins/sdk` | SemVer, tags `sdk/vX.Y.Z` |
| `examples/notes/` | The example plugin, its own module on the released SDK | Not released |
| `registry/` | `registry.json`, the plugins a site can install, and its schema and check | Each entry by its plugin's version |

## Checks

CI (`.github/workflows/check.yml`) runs these on every pull request. Run them before you push:

```sh
cd sdk
test -z "$(gofmt -l .)"
go vet ./...
go test -race -count=1 ./...
sh pluginpb/gen.sh && git diff --exit-code -- pluginpb
```

For the registry:

```sh
cd registry && uv run --with jsonschema --with pytest pytest -q && cd ..
uv run --with jsonschema registry/check.py --base origin/main
```

The `alint` check runs the house rules on the diff.

## Changing the registry

1. One entry per plugin, at its newest version. An older version stays in each site's `site.json`.
2. A version, once listed, never changes its `sha256`. Its `url` may move to a mirror with the same
   bytes. Fix a bad archive with a new version.
3. A new plugin, or new `pve` privileges, needs a maintainer's review of what it asks for. The check
   refuses `VM.PowerMgmt`, `Sys.Modify`, `Permissions.Modify`, `User.Modify` and `Realm.Allocate`.
4. Remove an entry to stop new installs. Sites that have it keep it until an admin removes it.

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
