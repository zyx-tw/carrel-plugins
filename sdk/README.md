# Carrel plugin SDK for Go

The Go module `github.com/zyx-tw/carrel-plugins/sdk` implements the
[Carrel plugin protocol](../spec/README.md). A plugin built with it runs on every Carrel site whose
agents accept its revision.

```sh
go get github.com/zyx-tw/carrel-plugins/sdk@latest
```

## Packages

| Package | Gives you |
| --- | --- |
| `pluginpb` | The protocol's messages and the gRPC service, generated from `spec/v1/plugin.proto` |
| `serve` | The socket that systemd passes, or a socket path for a test run, and the server on it |
| `contract` | The revision, the limits and `Check`, which lists every rule a `Describe` breaks |
| `durable` | Files that a power loss leaves whole |
| `pluginstate` | A plugin's runs in `$STATE_DIRECTORY`, one durable file for each idempotency key |
| `plugintest` | Helpers for a plugin's own Go tests: `Describe`, `UnknownKey`, `SameKey`, `Restart` |
| `cmd/carrel-plugin-check` | A program that unpacks an archive, starts the plugin and checks it as the registry does |

## Versions and compatibility

The SDK uses SemVer, tagged `sdk/vX.Y.Z`. Before 1.0.0, a minor version may change the Go API; a
patch version never does. The wire protocol never changes inside a protocol version, whatever the
SDK version.

| SDK | Protocol | Revision a plugin reports | Carrel |
| --- | --- | --- | --- |
| 0.1.x | `carrel.plugin.v1` | 2 | v0.65.0 and later |
| 0.2.x | `carrel.plugin.v1` | 2 | v0.65.0 and later |
| 0.3.x | `carrel.plugin.v1` | 3 | v0.86.0 and later |
| 0.4.x | `carrel.plugin.v1` | 4 | v0.86.0 and later |
| 0.5.x | `carrel.plugin.v1` | 5 | v0.87.0 and later |
| 0.6.x | `carrel.plugin.v1` | 6 | v0.87.0 and later |
| 0.7.x | `carrel.plugin.v1` | 7 | v0.88.0 and later |
| 0.8.x | `carrel.plugin.v1` | 8 | v0.95.0 and later |

Carrel's agents accept revisions 1 to the current one. When a new revision comes, the
SDK that speaks it gets a new minor version, and the table above gets a row.

## Start here

- [Write your first plugin](https://carrel.zyx.tw/docs/plugins/write-a-plugin): from an empty
  directory to a tool on a test site.
- [The protocol](../spec/README.md): every rule, for any language.
