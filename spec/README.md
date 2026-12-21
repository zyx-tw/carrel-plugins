# Carrel plugin protocol v1

This is the specification of the protocol between Carrel and a plugin, and of the manifest that
declares a plugin in a registry. A plugin written to it in any language runs on any Carrel site
that speaks the same revision.

| | |
| --- | --- |
| Protocol | `carrel.plugin.v1`, defined in [`v1/plugin.proto`](v1/plugin.proto) |
| Revision | 8 (revisions 1 to 7 are still accepted) |
| Manifest | One entry of `registry.json`, defined in [`../registry/registry.schema.json`](../registry/registry.schema.json) |
| Go SDK | [`../sdk`](../sdk) implements this revision |

The words must, must not and may are rules. Carrel refuses what breaks a rule, and says why.

## Versions

The protocol has 2 numbers.

1. The version is the `v1` in the proto package. A new version is a new package and a new file:
   `carrel.plugin.v2` in `v2/plugin.proto`. A field never changes its meaning inside a version.
2. The revision counts additions inside a version: a new call, a new field, a new value. A plugin
   names its revision in `DescribeResponse.contract`.

An agent accepts revisions 1 to the current one. Carrel never asks a plugin for a call that its
revision does not have. A field a revision adds to `Describe` needs no newer `contract`: an agent
that does not know the field drops it, so a plugin may set it and still declare an older revision.

| Revision | Adds | First Carrel |
| --- | --- | --- |
| 1 | `Describe`, `Probe`, `StartOperation`, `GetOperation`, `Cancel` | v0.15.0 |
| 2 | `ReportUsage`, monthly quota periods, dimension titles | v0.65.0 |
| 3 | Schedules on object kinds, per-site quota dimensions | v0.86.0 |
| 4 | Site-wide plugins, tenant object kinds | v0.86.0 |
| 5 | Machines an object owns, the guest channel, requests | v0.87.0 |
| 6 | Charges by a parameter, schedules on tenant kinds, `StartRequest.tenant`, requests of site-wide plugins, database machines and connections | v0.87.0 |
| 7 | `park` on an object kind, in place of `gone` and the reserved name `freeze` | v0.88.0 |
| 8 | Data disks of an owned machine, on the shared storage too; connections that only open a port | v0.95.0 |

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
| `member` | Members may call it on their own machines. The schema must require a top-level `machine`, unless the plugin is `site_wide`. Without it, only admins may |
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

A plugin that parks machines (see below) has no tools: Carrel runs its operations under its own
tools `machine_freeze` and `machine_thaw`.

`params.machine` holds the machine's VMID, never its name. `StartRequest.machine` holds the facts:
`vmid`, `allocation_id`, `kind`, `node`, `cpu`, `memory_mb`, `disk_gb`, `power_state` and
`configuration`. A later machine can have the same VMID, but never the same `allocation_id`.

## Objects and quota

An object is something that stays, such as a snapshot. Carrel keeps a record of each one and counts
it against the tenant's quota.

| A plugin declares | With |
| --- | --- |
| A quota dimension | `name` (`a-z`, `0-9`, `_`), `default_limit`, `unit`, `title`, optionally `measured` or a `period`, and `per_site` |
| A kind of object | Its `charges`: an `amount` of a dimension, or that amount times the machine's `cpu`, `memory_mb` or `disk_gb`, or (revision 6) times an integer parameter of the call named in `param` |
| What an object blocks | `holds`: `freeze`, `migrate`, `backfill`, `delete` or `resize` of its machine |
| Whether it takes node storage | `disk` |
| An operation Carrel runs by itself | `schedule`: the `operation` and its `interval_hours` |
| Whether an object belongs to the tenant, not a machine | `tenant` |
| Whether an object is a machine taken out of the cluster | `park` (revision 7) |

An operation names its `object_kind`, its `object_effect` (`create`, `delete`, `use` or `list`) and
in `object_param` the required string parameter that names the object.

- A plugin must not declare a dimension Carrel counts itself: `vcpu`, `memory_mb`, `disk_gb`,
  `machines`, `ips`, `public_ports`, `domains`, `networks`, `frozen_gb`, `images_gb`, `services` or
  `service_gb`.
- A plugin must refuse a `create`, `delete` or `use` that has no `reservation`.
- A dry run has a reservation too, but no record. A plugin must not treat it as an object.
- Carrel drops a record only with proof that there is no object: the first start was refused, a
  delete answered `not_found`, or the error details say `{"made_nothing": true}`.

A dimension with `per_site` counts each site on its own, as `vcpu`, `memory_mb` and `disk_gb` do:
an object counts on the site of its machine, and an admin may give a tenant a limit for one site.
Without it, a dimension counts once per tenant, over every site.

A kind with a `schedule` makes Carrel start the named operation on each ready object of the kind,
once every `interval_hours` (1 to 720) on each machine, with the machine and the object's name as
the only parameters. So the operation must be a member operation with `object_effect` `use`, no
`confirm`, and no other required parameter. A run is an ordinary operation: Carrel skips a machine
for now while it changes, while a run of the operation is queued or running on it, and while its
node does not report the plugin. A plugin declares at most one kind with a schedule.

A charge with `param` (revision 6) costs its `amount` times the value of that integer parameter, such
as the size a member asks for. It has no `per`. The create charges the value it was called with. A
`use` operation that passes the parameter again charges the difference, and Carrel refuses it when
the difference is over the limit.

With revision 2, `ReportUsage` replaces the first charge with what the object really used. Carrel
asks every 5 minutes until the answer says `final`. `fields` holds at most 8 short facts for the
owner. They must never hold a secret.

A kind with `tenant` holds objects that belong to the caller's tenant, not to a machine, such as a
member's storage in an outside system. Its operations need not take `machine`. With one, the object
counts on the machine's site; without one, on a site Carrel picks. Only a `site_wide` plugin may
declare such a kind, and the kind declares no `holds`, no `disk`, no `park` and no charge `per` a
machine fact. Its operations may not be `stopped` or `rewinds`. Revision 6 lets it have a `schedule`:
Carrel runs the operation once every `interval_hours` on each object, with the object's name as its
only parameter.

## Parked machines

A kind with `park` (revision 7) holds machines taken out of the cluster: the plugin keeps a copy of a
stopped machine, such as a backup, and removes the machine from its node. Carrel does the rest. It
checks the request and the quota, keeps the machine's row in the object's record with its name and
internal address, and makes it a machine again on the way back. `park` names 4 operations of the
plugin:

| Field | The operation |
| --- | --- |
| `park` | Copies a stopped machine and removes it from its node. Its `object_kind` is the kind, its `object_effect` `create` |
| `restore` | Brings the machine back from its copy, on the node Carrel sends it to. Its `object_kind` is the kind, its `object_effect` `delete` |
| `discard` | Removes the copy of a parked machine, or a copy a restore could not remove |
| `sweep` | Removes the copies that no record names, from the lists Carrel sends |

Carrel runs them under its own tools `machine_freeze` and `machine_thaw` and its own upkeep, so no
operation of a plugin that parks is a tool, and the rules of tools and quota above do not apply to
it. One kind of a plugin may park. On a node, Carrel uses the first plugin that parks. The
[freeze plugin](https://github.com/zyx-tw/carrel/tree/main/plugins/freeze) is the one that ships
with Carrel.

## Site-wide state

By default each node runs its own copy of a plugin, with its own `$STATE_DIRECTORY`, and Carrel calls
the node of the machine an operation names. A plugin whose objects live outside the node, such as a
job on a cluster, declares `site_wide` instead. Carrel then sends every call of the plugin on a site,
operations and `ReportUsage`, to one node of the site, the plugin's home node. The plugin keeps one
state for the whole site there, and a machine that moves to another node keeps its objects.

While the home node does not report the plugin, a call waits and then fails with
`retry_infrastructure`. Carrel never sends it to another node, which would split the state.

## Machines and the guest channel

Revision 5 lets an object own machines and act inside them. The plugin never gets a token or a
network path to the control plane: it asks, and Carrel checks and does the work.

An object kind declares:

- `machines`, 1 to 8: how many machines one object may own.
- `guest`: the `steps` the plugin may run in them, each a fixed argv, and the `paths` it may write
  files under. Carrel writes both into the guest when it makes the machine. A path may not be `/`, hold
  `..`, or be inside `/etc/carrel`, `/usr/local/lib/carrel` or `/var/lib/carrel`.

### Requests

A plugin asks in its answer and reads how it went on the next `GetOperation`:

1. Carrel starts the run with `StartRequest.calls` set. A plugin that will ask must refuse a start
   without it: an older agent drops the field and would never answer.
2. The plugin puts each request in `Operation.requests`, with an `id` unique in the run. It sends it
   again in every answer until the answer is done.
3. Carrel sends `GetRequest.answers`: `running`, then `succeeded` with a result or `failed` with an
   error and an error code.

Only an operation that changes an object of a kind with `machines` may ask: not a read, a list or a
dry run. Its `guest` requests may go to a machine any object of the plugin owns. A run has at most 8
requests open at once and 32 in all.

Revision 6 lets a `site_wide` plugin ask from an operation that changes an object of any kind, and
send `guest` to a machine any object of the plugin owns in any tenant. So one host that an admin's
object owns can serve every tenant's objects. `StartRequest.tenant` names the caller's tenant as `t`
and its number, such as `t12`: a plugin may start the names it keeps for a tenant with it.

| Kind | Args | What Carrel does | Result |
| --- | --- | --- | --- |
| `machine_create` | `name`, and any of `image`, `size`, `cpu`, `memory_mb`, `disk_gb`, `swap_mb`, `packages`, (revision 6) `database` and (revision 8) `data_disks` | Runs `machine_create` as the caller, in the caller's tenant, with the same admission and quota. The VM is the object's own | `machine`: `vmid`, `allocation_id`, `name`, `ip`, `node`, `state` |
| `machine_delete` | `machine`, a VMID | Runs `machine_delete` on a machine this object owns | `{}` |
| `guest` | `machine`, a VMID; `step`; `input`; `files`, each `path`, `content` and `mode` | Writes the files, then runs the step in a machine an object of this plugin owns in the same tenant | `exit_code`, `output` (its last 4 KiB) and `report`: the JSON the step left at `$CARREL_PLUGIN_REPORT` (`/var/lib/carrel/plugin/report.json`), at most 16 KiB |
| `connection` (revision 6) | `client`: `{"machine": name}` or `{"app": name}` of the caller's tenant; `server`, the VMID of a database machine an object of this plugin owns (revision 8: any machine it owns, when `role` is left out); `port`; `role`; `revoke` | Lets the client connect to the server's port as the role, or with `revoke` takes that back. See below | `client`: `name`, `vmid`, `allocation_id`, `ip`; `server`: `name`, `ip`; `file` |

A step runs as root, without a shell, with `input` as JSON on its standard input. A file goes only
under a declared path. The guest reporter takes a step by its name from the file Carrel wrote at
creation, never from the wire. Only the run's time limit bounds a step that never answers, for
example on a machine that is shut down. A guest answer is what the member's machine says: never
charge or authorize on it.

### Connections

A `connection` lets a member's machine reach a database that the plugin keeps for the member, without
the plugin ever holding a secret. The role is 1 to 32 of `a-z`, `0-9` and `_`, and must start with
`StartRequest.tenant` and `_`, so no tenant can reach another's role. Carrel:

1. Opens the server's port to the caller's tenant.
2. Writes the rule on the server that lets the role in from the client's address with a certificate,
   as for any grant of a database machine.
3. Gives the client machine a certificate for the role, signed by the site's database CA, and the file
   `~/database-<server name>-<role>.env` with `DATABASE_URL`. The private key never leaves the client.
4. For an `app` client, gives the app that `DATABASE_URL` and restarts it once the file is there.

The plugin makes the role on the server itself, with a `guest` step. A connection belongs to the
operation's object: it goes when the object's record goes or the client machine is deleted, and the
port closes with the tenant's last connection to the server.

A connection without `role` (revision 8) only opens the server's port, over TCP, to the caller's
tenant. The server may be any machine an object of the plugin owns, and the client must be a machine.
Carrel signs no certificate, writes no file and binds no app. The answer names the client's address,
so the plugin can let that address in on the server with a `guest` step: a file server's exports, for
example.

A `data_disks` entry of `machine_create` (revision 8) is `size_gb`, an optional `serial` and an
optional `storage`. `storage: "shared"` puts the disk on the Proxmox storage that the site file names
as `content_storage.shared`; a site that names none refuses it. Only a machine an object owns may have
such a disk.

### Who cleans up

While its record exists, an object's machine cannot be deleted, frozen or renamed. When the record
goes, because a delete succeeded or the create proved it made nothing, Carrel deletes each machine
the object still owns. A failed delete keeps the record and its machines. An admin who forgets a record with
`plugin_record_delete` leaves its machines as ordinary machines of the tenant.

Machines are VMs. A CT has no guest channel.

## Keys and state

Carrel sends the same idempotency key again after a restart of its own, and when an answer got
lost. A plugin must:

1. Look for the key before any other check, and answer with that run when it knows it.
2. Refuse a key it knows for another operation.
3. Write the run to `$STATE_DIRECTORY` before it changes anything: a new file, synced, then
   renamed. The SDK's `pluginstate` package does this for runs, one file per key.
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
| Network | None, or all when the manifest sets `network` |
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

The registry describes each plugin in one entry of `registry.json`: what it is, where to download
its newest version and what it needs. An admin sees the entry before an install, and Carrel installs
exactly what it declares. [`registry.schema.json`](../registry/registry.schema.json) is the schema.

| Field | Meaning |
| --- | --- |
| `name` | The plugin's name, as `Describe` reports it |
| `description` | What it lets people do, in one sentence |
| `version` | The newest version, as `Describe` reports it |
| `url`, `sha256` | Where to download its archive (https), and the archive's SHA-256 |
| `network` | `true` when it needs the network, such as the Proxmox VE API |
| `env_file` | `true` when it reads `/etc/carrel/plugins/<name>.env`, which holds its token and settings |
| `pve` | The Proxmox VE privileges it needs, each a `path` and its `privs` |
| `settings` | The names of the values the admin gives at install, such as `backup_storage` |

Carrel makes the plugin's Proxmox VE token with exactly the `pve` privileges, on every node. A path
may name a setting, such as `/storage/{backup_storage}`, or `{node}`, the node the token is made on.
The schema refuses a privilege on `/` and the privileges no plugin may hold (its `not` list of
`privs`), and Carrel checks each entry against the same schema before an install.

A version, once published, never changes its `sha256`. Its `url` may move to a mirror with the same
bytes.
