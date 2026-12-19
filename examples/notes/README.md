# notes

The example plugin of the Carrel plugin SDK. A member keeps one short note on each of their machines:

| Tool | What it does |
| --- | --- |
| `notes_set` | Keep a note of up to 200 characters on your machine, replacing the one before |
| `notes_get` | Read the note on your machine |

It needs no Proxmox VE token and no network. It keeps its runs and notes in one file of `$STATE_DIRECTORY`.

| File | What it has |
| --- | --- |
| `notes.go` | `Describe`, `Probe`, the 2 operations, and the state file |
| `main.go` | The program: it serves on the socket systemd passes, or on `-socket` |
| `notes_test.go` | The protocol's rules from `plugintest`, and the plugin's own cases |

Build and check it:

```sh
go test -race ./...
CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=0.1.0" -o plugin .
tar -czf notes.tar.gz plugin
cd ../../sdk && go run ./cmd/carrel-plugin-check -archive ../examples/notes/notes.tar.gz -name notes -version 0.1.0
```

[Write a plugin](https://carrel.zyx.tw/docs/plugins/write-a-plugin) walks through it.
