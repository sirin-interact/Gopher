<h1 align="center">
  <img src=".github/assets/banner.webp" alt="Gopher" width="100%">
</h1>

<p align="center">
  <strong>A Go server core for Minecraft: Java Edition</strong>
</p>

<p align="center">
  <a href="https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml"><img src="https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI on main"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/sirin-interact/Gopher?logo=go&amp;logoColor=white&amp;color=007d9c" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-376591" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#try-the-cli">Quick start</a> ·
  <a href="#build-and-test">Build &amp; test</a> ·
  <a href="https://github.com/sirin-interact/Gopher/commits/main/">Recent changes</a>
</p>

> [!IMPORTANT]
> **Early development.** The CLI currently supports only `gopher version`.
> It can't start a server or load plugins yet.

## Try the CLI

Install [Go 1.26.1 or later](https://go.dev/dl/) and run the following command from the repository root.

```sh
go run ./cmd/gopher version
```

The CLI prints `gopher dev` and appends a short commit hash when available.

## Build and test

```sh
go build ./cmd/gopher
go test ./...
go vet ./...
```

The executable is named `gopher` (`gopher.exe` on Windows).
The [CI workflow](.github/workflows/ci.yml) builds the CLI for Linux (amd64, arm64), Windows (amd64), and macOS (arm64).

---

<p align="center">
  <a href=".github/assets/gopher.png"><img src=".github/assets/server-icon.png" width="64" height="64" alt="A cyan gopher peeking out of a steel bucket"></a><br>
  <a href=".github/assets/gopher.png">Project icon (512×512)</a> ·
  <a href=".github/assets/server-icon.png">Server icon (64×64)</a>
</p>

<p align="center">
  <sub>Licensed under the <a href="LICENSE">MIT License</a>. Gopher is not affiliated with Mojang, Microsoft, or PaperMC.</sub>
</p>
