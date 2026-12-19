<div align="center">

<h1>carrel-plugins</h1>

<p><strong>Carrel 外掛的 SDK、協定與登記處。</strong></p>

[![CI](https://img.shields.io/github/actions/workflow/status/zyx-tw/carrel-plugins/check.yml?branch=main&style=flat-square&label=CI)](https://github.com/zyx-tw/carrel-plugins/actions)
[![License](https://img.shields.io/github/license/zyx-tw/carrel-plugins?style=flat-square)](LICENSE)

[English](README.md) | **繁體中文** | [简体中文](README.zh-CN.md)

</div>

```
> "Install the notes plugin on Carrel."
  ⚡ plugin_create { plugin: "notes", confirm: "notes" }
✓ {"plugin": {"name": "notes", "version": "0.1.0", "state": "installing"}}
```

Carrel 外掛不改 Carrel 本身，就能幫它加工具。這個 repo 放外掛作者需要的全部東西：協定、Go SDK、外掛必須通過的測試。不需要任何 Carrel 站點。

## 功能

- **任何語言都能寫**：[`spec/`](spec/README.md) 定義協定與 manifest。
- **用 Go 快速開始**：[`sdk/`](sdk/README.md) 接好 socket、檢查你的 `Describe`、把執行紀錄存到磁碟。
- **說一句話就裝好**：[`registry/registry.json`](registry/registry.json) 列出站點能用 `plugin_create` 裝的外掛。
- **不用站點就能測**：`plugintest` 在 `go test` 裡跑協定規則，`carrel-plugin-check` 檢查打包好的封存檔。

## 快速開始

```sh
go get github.com/zyx-tw/carrel-plugins/sdk@latest
go run github.com/zyx-tw/carrel-plugins/sdk/cmd/carrel-plugin-check@latest -archive myplugin.tar.gz
```

檢查會印出外掛的名稱、版本、工具，以及空的 `problems` 清單。

## 用法

1. 實作 `pluginpb.PluginServer`：`Describe`、`Probe` 與各個操作。
   [`examples/notes`](examples/notes) 用 2 個檔案寫完一個外掛。
2. 用 `serve.Listener` 與 `serve.Serve` 提供服務。
3. 用 `plugintest.Describe`、`plugintest.SameKey`、`plugintest.Restart` 測試。
4. 編出 1 個名為 `plugin` 的 Linux amd64 程式，單獨打包成 `.tar.gz`。
5. 發布：開 pull request，在 `registry/registry.json` 加 1 筆。

## 運作方式

```mermaid
flowchart LR
  A[Member or agent] --> B[Carrel control plane] --> C[Agent on the node] --> D[Plugin on a unix socket] --> E[Proxmox VE API]
```

Carrel 把外掛的每個操作列成工具，檢查誰能呼叫，並計算配額。機器所在節點的 agent 把呼叫轉給外掛。外掛只拿到它宣告權限的 Proxmox VE token。

