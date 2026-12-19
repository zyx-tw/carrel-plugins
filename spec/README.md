# Carrel plugin protocol v1

This is the specification of the protocol between Carrel and a plugin, and of the manifest that
declares a plugin in a registry. A plugin written to it in any language runs on any Carrel site
that speaks the same revision.

| | |
| --- | --- |
| Protocol | `carrel.plugin.v1`, defined in [`v1/plugin.proto`](v1/plugin.proto) |
| Revision | 2 (revision 1 is still accepted) |
| Manifest | `registry-item` v1, defined in [`../registry/schema/registry-item.json`](../registry/schema/registry-item.json) |
| Go SDK | [`../sdk`](../sdk) implements this revision |

The words must, must not and may are rules. Carrel refuses what breaks a rule, and says why.

## Versions

The protocol has 2 numbers.

1. The version is the `v1` in the proto package. A new version is a new package and a new file:
   `carrel.plugin.v2` in `v2/plugin.proto`. A field never changes its meaning inside a version.
2. The revision counts additions inside a version: a new call, a new field, a new value. A plugin
   names its revision in `DescribeResponse.contract`.

An agent accepts the current revision and the one before it. Carrel never asks a plugin for a call
that its revision does not have.

| Revision | Adds | First Carrel |
| --- | --- | --- |
| 1 | `Describe`, `Probe`, `StartOperation`, `GetOperation`, `Cancel` | v0.15.0 |
| 2 | `ReportUsage`, monthly quota periods, dimension titles | v0.65.0 |

## Lifecycle

A plugin is one program. On a node, it lives like this:

1. An admin installs it. Carrel downloads the archive, checks its SHA-256 and writes the systemd
   units ([How a plugin runs](#how-a-plugin-runs)).
2. systemd starts the program at the first connection to its socket.
3. The agent on the node calls `Describe` and `Probe`, and reports the answers to the control
   plane every 30 seconds.
4. The control plane lists each operation that follows the rules as a tool named
   `<plugin>_<operation>`.
5. A call to a tool becomes `StartOperation` on the machine's node, then `GetOperation` until the
   operation is done.
6. An upgrade starts the new program beside the old one, asks it `Describe` and `Probe`, and only
   then removes the old one. A new program that does not answer leaves the old one in place.
7. A removal stops the program and deletes its units. Its state directory stays, so an install of
   the same plugin finds its runs again.

## Calls

Every call has 5 seconds. Longer work answers `running`, and Carrel asks again.

| Call | The plugin must |
| --- | --- |
| `Describe` | Answer its name, version, revision, operations, quota dimensions and object kinds. Use no network and no files |
| `Probe` | Say whether this node can run it. When it cannot, name what is missing and how to fix it in `reason` |
| `StartOperation` | Start the operation of the key once. Answer the same operation for the same key, before any other check |
| `GetOperation` | Answer the operation of the key. Answer `NOT_FOUND` only for a key it never had |
| `Cancel` | Stop an operation that is not done. Answer a done one as it is |
| `ReportUsage` | Say what each object uses now. Revision 2 only. Leave out an object it does not know |

A read and a dry run have one call only: the first answer must be `done`.

## Operations

An operation is one entry of `DescribeResponse.operations`. Carrel turns it into a tool on its
web pages, its API, its MCP server and its command line, with the same name on each.

| Field | Rule |
| --- | --- |
| `name` | 1 to 32 of `a-z`, `0-9` and `-`, starting with a letter. Unique in the plugin |
| `params_schema` | A JSON Schema with `"type": "object"`, at most 8 KiB. It must not declare `tenant`, `idempotency_key`, `dry_run`, `detail` or `wait_seconds`, and must not use `$ref` outside itself |
| `member` | Members may call it on their own machines. The schema must require a top-level `machine`. Without it, only admins may |
| `read_only` | It changes nothing |
| `dry_run` | The plugin answers a dry run. Without it, Carrel answers a dry run by itself |
| `destructive`, `idempotent` | Hints for agents, as in MCP tool annotations |
| `toolset` | A toolset of Carrel's own to list the tool under too, such as `machines` |
| `stopped` | The machine must be off. Carrel shuts it down first and starts it after. The plugin must refuse a start whose `machine` does not say `"power_state": "stopped"` |
| `rewinds` | The disk may go back to an older state. Needs `stopped` |
| `confirm` | The call must repeat the object's name in a required string `confirm` |
| `output_list`, `output_columns` | The list in the result that reads as a table, and its columns (at most 12) |

A plugin declares at most 16 operations. When an operation has the name of one of Carrel's own
tools, Carrel's own wins.

The name `freeze` is taken: Carrel drives that plugin through its own tools `machine_freeze` and
`machine_thaw`, so none of its operations is a tool.

`params.machine` holds the machine's VMID, never its name. `StartRequest.machine` holds the facts:
`vmid`, `allocation_id`, `kind`, `node`, `cpu`, `memory_mb`, `disk_gb`, `power_state` and
`configuration`. A later machine can have the same VMID, but never the same `allocation_id`.

## Objects and quota

An object is something that stays, such as a snapshot. Carrel keeps a record of each one and counts
it against the tenant's quota.

| A plugin declares | With |
| --- | --- |
| A quota dimension | `name` (`a-z`, `0-9`, `_`), `default_limit`, `unit`, `title`, optionally `measured` or a `period` |
| A kind of object | Its `charges`: an `amount` of a dimension, or that amount times the machine's `cpu`, `memory_mb` or `disk_gb` |
| What an object blocks | `holds`: `freeze`, `migrate`, `backfill`, `delete` or `resize` of its machine |
| Whether it takes node storage | `disk` |

An operation names its `object_kind`, its `object_effect` (`create`, `delete`, `use` or `list`) and
in `object_param` the required string parameter that names the object.

- A plugin must not declare a dimension Carrel counts itself: `vcpu`, `memory_mb`, `disk_gb`,
  `machines`, `ips`, `public_ports`, `domains`, `networks`, `frozen_gb`, `images_gb`, `services` or
  `service_gb`.
- A plugin must refuse a `create`, `delete` or `use` that has no `reservation`.
- A dry run has a reservation too, but no record. A plugin must not treat it as an object.
- Carrel drops a record only with proof that there is no object: the first start was refused, a
  delete answered `not_found`, or the error details say `{"made_nothing": true}`.

With revision 2, `ReportUsage` replaces the first charge with what the object really used. Carrel
asks every 5 minutes until the answer says `final`. `fields` holds at most 8 short facts for the
owner. They must never hold a secret.

## Keys and state

Carrel sends the same idempotency key again after a restart of its own, and when an answer got
lost. A plugin must:

1. Look for the key before any other check, and answer with that run when it knows it.
2. Refuse a key it knows for another operation.
3. Write the run to `$STATE_DIRECTORY` before it changes anything: a new file, synced, then
   renamed. The SDK's `durable` package does this.
4. Keep the outcome of a run that is done.

`$STATE_DIRECTORY` is the only place a plugin may write. It survives restarts, upgrades and
removals.

## Errors

| The plugin answers | Carrel does |
| --- | --- |
| `INVALID_ARGUMENT` or `FAILED_PRECONDITION` at the start | Takes it as proof that nothing ran, and shows the message to the caller. Say the cause and what to do |
| `UNAVAILABLE` | Asks again with the same key, for 10 minutes |
| `failed` with `error_code` `invalid`, `conflict`, `not_found`, `quota_exceeded`, `capacity_exhausted` or `unsupported` | Gives the caller that code and the text |
| `failed` with another code, or none | Gives the caller `plugin_failed` |
| `error_details`, a JSON object | Adds its keys to the error, such as `{"recovery": "revise_request"}` |

A result must not set Carrel's own keys, such as `ok`, `error`, `operation` or `machine`. Carrel
drops them.

## How a plugin runs

Carrel writes the systemd units. The plugin cannot change them.

| What | Value |
| --- | --- |
| Program | The one file `plugin` at the top of the archive, a Linux amd64 executable |
| Socket | `/run/carrel/plugins/<name>.sock`, passed as file descriptor 3 (`LISTEN_FDS=1`) |
| User | A new user for each start, who can write only `$STATE_DIRECTORY` |
| Settings | `/etc/carrel/plugins/<name>.env`, readable by root only, when the plugin has settings |
| Network | None, the local Proxmox VE API only, or all, as the manifest says |
| Limits | 256 tasks, 512 MB of memory and one CPU, unless the site raises them |
| After a crash | systemd starts it again after 5 seconds |

For a test run without a node, a plugin should also listen on a socket path given as `-socket`.

## Work on a guest

- Use the Proxmox VE API, never `qm` or `pct`. An API task goes on when the plugin stops.
- Save the task's ID before you wait on it. After a restart, read the task by it.
- When the answer to a request got lost, look for a task of the same type from the same seconds.
  Send the request again only when there is none after 30 seconds.
- Change a guest's configuration with the `digest` of your read, so you never overwrite another
  change.
- Never ask for `VM.PowerMgmt`: power stays with Carrel.

## The manifest

A registry describes each plugin with a manifest: what it is, where to download it and what it
needs. An admin sees the manifest before an install, and Carrel installs exactly what it declares.
[`registry-item.json`](../registry/schema/registry-item.json) is the schema.

| Field | Meaning |
| --- | --- |
| `name`, `type` | The plugin's name, as `Describe` reports it, and `"plugin"` |
| `description`, `author`, `license`, `source` | What it does, who made it, its license and its source code |
| `versions` | Every published version, newest first |

Each version declares:

| Field | Meaning |
| --- | --- |
| `version`, `contract` | What `Describe` reports for `version` and `contract` |
| `carrel` | The Carrel versions it runs on, such as `>=0.73.0` |
| `archive` | `url` (https) and `sha256` of the archive |
| `tools` | The tools it adds, as `Describe` names them |
| `network` | `none`, `pve` (the local Proxmox VE API only) or `all` |
| `pve` | The Proxmox VE privileges it needs, each a `path` and its `privs` |
| `settings` | What the admin provides at install: a storage, a URL, a secret |
| `yanked` | Set with a reason when the version must not be installed any more |

Carrel makes the plugin's Proxmox VE token with exactly the `pve` privileges, on every node. A path
may name a setting, such as `/storage/{backup_storage}`. Carrel refuses a manifest that asks for
`VM.PowerMgmt`, any `Sys.Modify`, `Permissions.Modify`, `User.Modify` or `Realm.Allocate`, or any
privilege on `/`.

A published version never changes its `sha256`. Its `url` may move to a mirror with the same bytes.
