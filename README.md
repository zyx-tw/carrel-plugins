<div align="center">

<h1>carrel-plugins</h1>

<p><strong>The SDK, the protocol and the registry for Carrel plugins.</strong></p>

[![CI](https://img.shields.io/github/actions/workflow/status/zyx-tw/carrel-plugins/check.yml?branch=main&style=flat-square&label=CI)](https://github.com/zyx-tw/carrel-plugins/actions)
[![License](https://img.shields.io/github/license/zyx-tw/carrel-plugins?style=flat-square)](LICENSE)

**English** | [繁體中文](README.zh-TW.md) | [简体中文](README.zh-CN.md)

</div>

```
> "Install the notes plugin on Carrel."
  ⚡ plugin_create { plugin: "notes", confirm: "notes" }
✓ {"plugin": {"name": "notes", "version": "0.1.0", "state": "installing"}}
```

A Carrel plugin adds tools to Carrel without changing Carrel. This repository holds what a plugin
author needs, apart from any Carrel site: the protocol, a Go SDK and the tests a plugin must pass.

## Features

- **Write a plugin in any language**: [`spec/`](spec/README.md) defines the protocol and the manifest.
- **Start fast in Go**: [`sdk/`](sdk/README.md) serves the socket, checks your `Describe` and keeps
  runs on disk.
- **Test with no site**: `plugintest` runs the protocol's rules from `go test`, and
  `carrel-plugin-check` checks a built archive.
- **Install by asking**: [`registry/registry.json`](registry/registry.json) lists the plugins a
  site can install with `plugin_create`.

## Quick start

```sh
go get github.com/zyx-tw/carrel-plugins/sdk@latest
go run github.com/zyx-tw/carrel-plugins/sdk/cmd/carrel-plugin-check@latest -archive myplugin.tar.gz
```

The check prints the plugin's name, version and tools, and an empty `problems` list.

## Usage

1. Implement `pluginpb.PluginServer`: `Describe`, `Probe` and the operations.
   [`examples/notes`](examples/notes) is a whole plugin in 2 files.
   [`examples/hello`](examples/hello) owns a VM and runs a step inside it (revision 5).
2. Serve it with `serve.Listener` and `serve.Serve`.
3. Test it with `plugintest.Describe`, `plugintest.SameKey` and `plugintest.Restart`.
4. Build one Linux amd64 program named `plugin`, and pack it alone in a `.tar.gz`.
5. Publish it: add an entry to `registry/registry.json` in a pull request.

## How it works

```mermaid
flowchart LR
  A[Member or agent] --> B[Carrel control plane] --> C[Agent on the node] --> D[Plugin on a unix socket] --> E[Proxmox VE API]
```

Carrel lists each operation of a plugin as a tool, checks who may call it and counts its quota. The
agent on the machine's node relays the call to the plugin, which holds only the Proxmox VE token
with the privileges it declared.

## For AI agents

Facts for coding agents and LLM tools. The rules for changing the code are in [AGENTS.md](AGENTS.md).

- **Summary**: The Carrel plugin protocol, its Go SDK and its test tools.
- **Type**: library
- **Interfaces**: Go module `github.com/zyx-tw/carrel-plugins/sdk`, CLI `carrel-plugin-check`
- **Install**: `go get github.com/zyx-tw/carrel-plugins/sdk@latest`
- **Run**: `go run github.com/zyx-tw/carrel-plugins/sdk/cmd/carrel-plugin-check@latest -archive plugin.tar.gz`
- **Verify**: `cd sdk && go test ./...`
- **Config**: none
- **Secrets**: none
- **Limits**: Plugins run on Linux amd64 nodes only.

## Development

```sh
git clone https://github.com/zyx-tw/carrel-plugins && cd carrel-plugins/sdk
go test -race ./...
```

CI runs gofmt, go vet, the tests with the race detector, and checks the generated code against the proto.

## License

[MIT](LICENSE)
