<div align="center">

<h1>carrel-plugins</h1>

<p><strong>Carrel 插件的 SDK、协议与注册表。</strong></p>

[![CI](https://img.shields.io/github/actions/workflow/status/zyx-tw/carrel-plugins/check.yml?branch=main&style=flat-square&label=CI)](https://github.com/zyx-tw/carrel-plugins/actions)
[![License](https://img.shields.io/github/license/zyx-tw/carrel-plugins?style=flat-square)](LICENSE)

[English](README.md) | [繁体中文](README.zh-TW.md) | **简体中文**

</div>

```
> "Install the notes plugin on Carrel."
  ⚡ plugin_create { plugin: "notes", confirm: "notes" }
✓ {"plugin": {"name": "notes", "version": "0.1.0", "state": "installing"}}
```

Carrel 插件不改 Carrel 本身，就能帮它加工具。这个 repo 放插件作者需要的全部东西：协议、Go SDK、插件必须通过的测试。不需要任何 Carrel 站点。

## 功能

- **任何语言都能写**：[`spec/`](spec/README.md) 定义协议与 manifest。
- **用 Go 快速开始**：[`sdk/`](sdk/README.md) 接好 socket、检查你的 `Describe`、把运行记录存到磁盘。
- **说一句话就装好**：[`registry/registry.json`](registry/registry.json) 列出站点能用 `plugin_create` 装的插件。
- **不用站点就能测**：`plugintest` 在 `go test` 里跑协议规则，`carrel-plugin-check` 检查打包好的归档文件。

## 快速开始

```sh
go get github.com/zyx-tw/carrel-plugins/sdk@latest
go run github.com/zyx-tw/carrel-plugins/sdk/cmd/carrel-plugin-check@latest -archive myplugin.tar.gz
```

检查会打印出插件的名称、版本、工具，以及空的 `problems` 清单。

## 用法

1. 实现 `pluginpb.PluginServer`：`Describe`、`Probe` 与各个操作。
   [`examples/notes`](examples/notes) 用 2 个文件写完一个插件。
2. 用 `serve.Listener` 与 `serve.Serve` 提供服务。
3. 用 `plugintest.Describe`、`plugintest.SameKey`、`plugintest.Restart` 测试。
4. 编译出 1 个名为 `plugin` 的 Linux amd64 程序，单独打包成 `.tar.gz`。
5. 发布：开 pull request，在 `registry/registry.json` 加 1 笔。

## 运作方式

```mermaid
flowchart LR
  A[Member or agent] --> B[Carrel control plane] --> C[Agent on the node] --> D[Plugin on a unix socket] --> E[Proxmox VE API]
```

Carrel 把插件的每个操作列成工具，检查谁能调用，并计算配额。机器所在节点的 agent 把调用转给插件。插件只拿到它声明权限的 Proxmox VE token。

