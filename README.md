<div align="center">

# 🔌 lsunix

### *Who is talking to whom over unix sockets?*

![Version](https://img.shields.io/badge/version-1.0.0-blue)
![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey)
![License](https://img.shields.io/badge/license-MIT-green)
![Go](https://img.shields.io/badge/built%20with-Go-00ADD8)
[![Download](https://img.shields.io/badge/%E2%AC%87%EF%B8%8F%20Download-latest%20release-brightgreen)](https://github.com/007Style/lsunix/releases/latest)

**Your computer is gossiping behind your back. Let's listen in. 🕵️**

</div>

---

## ✨ What is lsunix?

Unix-domain sockets are the private phone lines of your computer: Docker, databases, SSH agents, display servers and half your desktop apps talk through them. Tools like `lsof` show you one end of each call. `lsunix` shows you **both ends** — which process is serving at which path, and which process is connected on the other side.

- **Servers at a glance** (`-l`): every listening socket with the process and path serving it
- **Who is talking to whom** (`-c`): each connection with the process on the *other end*
- Filter by process, path or pid; peers are still resolved when you filter
- Honest about gaps: connections to processes you cannot see are marked, not guessed
- One native binary per platform, no dependencies
- Identical-looking sockets are collapsed with a count (`×`) instead of repeating

---

## 🖥️ Platform support

| Platform | Support | Notes |
|---|---|---|
| macOS | ✅ Full | Via lsof -U; peers are matched by kernel socket address |
| Linux | ✅ Full | Via ss -xap; peers are matched by inode. Needs iproute2 |
| Windows | ❌ n/a | Windows exposes no peer information for AF_UNIX sockets, so the tool says so and exits 2 |

> Honest status: each build is cross-compiled for all six targets (macOS / Linux / Windows × amd64 / arm64), but it is **only run live on the platform marked as tested** in the release notes. Platforms marked Partial/n/a say so at runtime instead of failing mysteriously.

## 🎭 When you would reach for it

| Situation | What happens |
|---|---|
| 🐳 "Who is connected to the Docker socket?" | `lsunix -c -n docker` lists every client and the daemon it is talking to. |
| 🔑 "Which process is my SSH agent serving?" | `lsunix -l -n agent` shows the path and owner. |
| 🧟 A stale `.sock` file blocks your server from starting. | `lsunix -n myapp.sock` tells you who really holds it. |

---

## ⚡ Install

**Download** a prebuilt binary from the [latest release](https://github.com/007Style/lsunix/releases/latest) — no runtime required:

| Platform | File |
|---|---|
| macOS (Apple Silicon) | `lsunix-1.0.0-darwin-arm64.tar.gz` |
| macOS (Intel) | `lsunix-1.0.0-darwin-amd64.tar.gz` |
| Linux (x86-64) | `lsunix-1.0.0-linux-amd64.tar.gz` |
| Linux (ARM64) | `lsunix-1.0.0-linux-arm64.tar.gz` |
| Windows (x86-64) | `lsunix-1.0.0-windows-amd64.zip` |
| Windows (ARM64) | `lsunix-1.0.0-windows-arm64.zip` |

```sh
# macOS / Linux example
tar -xzf lsunix-1.0.0-darwin-arm64.tar.gz
sudo mv lsunix-1.0.0-darwin-arm64/lsunix /usr/local/bin/
```

**Or build from source** (Go 1.21+):

```sh
git clone https://github.com/007Style/lsunix.git
cd lsunix && go build -o lsunix .
```

Verify downloads against `SHA256SUMS.txt` in the release.

---

## 🛠️ Usage

```
lsunix [-l] [-c] [-n TEXT] [-p PID] [-s]
```

| Flag | Description |
|---|---|
| `-l` | Only listening sockets (servers) |
| `-c` | Only connected sockets, with the process on the other end |
| `-n TEXT` | Process or path contains TEXT (case-insensitive) |
| `-p PID` | Only this process; its peers are still resolved |
| `-s` | Hide anonymous sockets whose peer cannot be resolved |
| `-V / -h` | Version / help |

---

## 📋 Examples

**What is serving on unix sockets?**

```sh
lsunix -l -s
```
```
  PID  PROCESS  STATE      PATH                               TALKING TO  ×\n22128  Box      listening  /Users/daneyand/.Box_EngineServer  -           2
```

**Which of my Microsoft apps are connected to each other?**

```sh
lsunix -c -n microsoft
```
```
  PID  PROCESS          STATE      PATH         TALKING TO
  846  Microsoft Excel  connected  (anonymous)  Microsoft Excel (846)
```

**Run as root to resolve more peers**

```sh
sudo lsunix -c
```

---

## 🔍 How it works

```
lsunix
  │
  ├─ macOS/BSD  lsof -U -F pcfnd      socket address + peer address per descriptor
  └─ Linux      ss -xapH              local inode + peer inode + owning process
        │
        ▼
  index every socket by address → look up each peer address
        │
        ▼
  table: PID PROCESS STATE PATH TALKING TO
```
A connection's `TALKING TO` column is filled when the peer's address matches a socket we can see.

---

## ⚠️ Limits (read these)

- Without root you only see your own processes, so some peers show `(not visible)`. That is a visibility limit, not an error.
- Anonymous socket pairs (created by `socketpair`) have no path; they are matched by address only.
- **Windows is not supported:** the OS gives no way to see the other end.
- **Live-tested on macOS** (real peer resolution on Microsoft Excel's own sockets). The Linux `ss` parser is tested on fixtures only.

---

## 🧪 Testing

```sh
go vet ./...
go test ./...      # parser tests run on fixtures — no special OS needed
go build -o lsunix .
./lsunix -h
```

---

## 📁 Project structure

```
lsunix/
├── main.go          ← the tool
├── common.go        ← shared helpers (tables, colour, exec)
├── main_test.go     ← parser tests
├── build.sh         ← cross-compile + package for 6 targets
├── LICENSE          ← MIT
└── README.md        ← you are here
```

---

## 🎉 Fun fact

A unix socket is a file that is not a file. The `.sock` you see on disk is just a name — the conversation happens inside the kernel and never touches your disk or network. That is why Docker feels instant, and also why deleting the `.sock` file leaves a server running but unreachable.

---

## 🔗 See also

| Tool | What it does |
|---|---|
| [`lsfd`](https://github.com/007Style/lsfd) | List open files and file descriptors per process |
| [`lsports`](https://github.com/007Style/lsports) | List all open TCP and UDP ports with owning process |
| [`lslimit`](https://github.com/007Style/lslimit) | Per-process file-descriptor and process limits vs. actual usage |
| [`lsdns`](https://github.com/007Style/lsdns) | See which processes are doing DNS lookups |

---

## 📄 License

MIT © 2026 Daneyand. See [LICENSE](LICENSE).

---

<div align="center">

> *From the minds of IBM Bob & Daneyand*

</div>
